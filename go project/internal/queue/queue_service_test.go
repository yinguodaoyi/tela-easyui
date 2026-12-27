package queue

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"telah3/internal/core"
	"telah3/internal/engine"
	"telah3/internal/engine/fake"
)

func newTestService(t *testing.T, factory BackendFactory, build SpecBuilder, opts ...func(*Options)) (*Service, string) {
	t.Helper()
	o := Options{
		Path:      filepath.Join(t.TempDir(), "telah3-queue.json"),
		Backend:   factory,
		BuildSpec: build,
		Now:       time.Now,
	}
	for _, apply := range opts {
		apply(&o)
	}
	s, err := New(o)
	if err != nil {
		t.Fatalf("new service: %v", err)
	}
	return s, o.Path
}

func buildSpecForDir(dir string) SpecBuilder {
	return func(task core.TaskRecord) (engine.JobSpec, error) {
		out := filepath.Join(dir, task.ID+".mp4")
		return engine.JobSpec{
			Plan: core.RenderPlan{OutPath: out, TempOutPath: out + ".tmp"},
			Request: engine.Request{
				Kind:   engine.TaskKindImage,
				Prompt: task.Prompt,
				Size:   task.Params.Size,
				Seed:   task.Params.Seed,
			},
		}, nil
	}
}

func addTask(t *testing.T, s *Service, id string) string {
	t.Helper()
	task := core.TaskRecord{
		ID:     id,
		Mode:   "image",
		Title:  "task " + id,
		Prompt: "prompt " + id,
		Params: core.TaskParams{Size: "640x384", Seed: 1},
	}
	got, err := s.Add(task)
	if err != nil {
		t.Fatalf("add %s: %v", id, err)
	}
	return got
}

func waitFor(t *testing.T, timeout time.Duration, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	ticker := time.NewTicker(5 * time.Millisecond)
	defer ticker.Stop()
	for {
		if cond() {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("condition not met before timeout")
		}
		<-ticker.C
	}
}

func TestQueueRunsSequentiallyAndGatesOneshot(t *testing.T) {
	out := t.TempDir()
	fb := fake.New()
	fb.SetDelay(120 * time.Millisecond)
	fb.SetServerInfo("127.0.0.1:18765", 4242)
	factoryCalls := 0
	factory := func(context.Context) (engine.Backend, error) {
		factoryCalls++
		return fb, nil
	}
	s, _ := newTestService(t, factory, buildSpecForDir(out))
	addTask(t, s, "t1")
	addTask(t, s, "t2")

	if !s.Status().OneshotAllowed {
		t.Fatal("oneshot should be allowed before queue start")
	}
	if err := s.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	waitFor(t, 3*time.Second, func() bool {
		st := s.Status()
		return st.State == core.QueueStateRunning && st.ActiveTaskID != "" && st.ServerRunning
	})
	running := s.Status()
	if running.OneshotAllowed || running.OneshotBlockedBy != "queue_running" {
		t.Fatalf("running status should block oneshot: %+v", running)
	}
	if !running.ServerRunning {
		t.Fatal("running status should report server running")
	}
	server := s.State().Server
	if server.Listen != "127.0.0.1:18765" || server.PID != 4242 {
		t.Fatalf("persisted server info=%+v", server)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := s.WaitIdle(ctx); err != nil {
		t.Fatalf("wait idle: %v", err)
	}
	q := s.State()
	if q.QueueState != core.QueueStateIdle {
		t.Fatalf("state=%s", q.QueueState)
	}
	if q.Server.Listen != "" || q.Server.PID != 0 {
		t.Fatalf("stale server info after finish: %+v", q.Server)
	}
	for _, id := range []string{"t1", "t2"} {
		task := q.TaskByID(id)
		if task == nil || task.Status != core.TaskStatusSucceeded {
			t.Fatalf("%s status=%+v", id, task)
		}
		if _, err := os.Stat(filepath.Join(out, id+".mp4")); err != nil {
			t.Fatalf("missing output for %s: %v", id, err)
		}
	}
	if stats := fb.Stats(); stats.MaxActive != 1 || stats.Submitted != 2 {
		t.Fatalf("unexpected fake stats: %+v", stats)
	}
	if factoryCalls != 1 {
		t.Fatalf("backend factory calls=%d", factoryCalls)
	}
	if !s.Status().OneshotAllowed {
		t.Fatal("oneshot should be allowed after queue finishes")
	}
}

func TestPauseStopsBackendAndReturnsActiveTaskToPending(t *testing.T) {
	out := t.TempDir()
	fb := fake.New()
	fb.SetDelay(3 * time.Second)
	factoryCalls := 0
	factory := func(context.Context) (engine.Backend, error) {
		factoryCalls++
		return fb, nil
	}
	s, path := newTestService(t, factory, buildSpecForDir(out))
	addTask(t, s, "t1")
	if err := s.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	waitFor(t, 3*time.Second, func() bool {
		st := s.Status()
		return st.State == core.QueueStateRunning && st.ActiveTaskID == "t1" && fb.Stats().Submitted == 1
	})

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := s.Pause(ctx, "user"); err != nil {
		t.Fatalf("pause: %v", err)
	}
	q := s.State()
	if q.QueueState != core.QueueStatePaused || q.PauseReason != "user" {
		t.Fatalf("state=%s reason=%s", q.QueueState, q.PauseReason)
	}
	task := q.TaskByID("t1")
	if task == nil || task.Status != core.TaskStatusPending || task.Runtime.AttemptCount != 1 {
		t.Fatalf("interrupted task=%+v", task)
	}
	if stats := fb.Stats(); stats.Closed < 1 {
		t.Fatalf("pause must stop backend: %+v", stats)
	}
	if factoryCalls != 1 {
		t.Fatalf("factory calls=%d", factoryCalls)
	}
	if !s.Status().OneshotAllowed {
		t.Fatal("oneshot should be allowed while paused")
	}

	// A restart of the app must keep paused state and not start the server.
	s2, err := New(Options{Path: path, Backend: factory, BuildSpec: buildSpecForDir(out)})
	if err != nil {
		t.Fatalf("restart: %v", err)
	}
	q2 := s2.State()
	if q2.QueueState != core.QueueStatePaused || q2.TaskByID("t1") == nil || q2.TaskByID("t1").Status != core.TaskStatusPending {
		t.Fatalf("restart state=%s task=%+v", q2.QueueState, q2.TaskByID("t1"))
	}
	if factoryCalls != 1 {
		t.Fatalf("restart must not start backend; factory calls=%d", factoryCalls)
	}
}

func TestFinishStopsBackendAndKeepsTasks(t *testing.T) {
	out := t.TempDir()
	fb := fake.New()
	fb.SetDelay(3 * time.Second)
	s, _ := newTestService(t, func(context.Context) (engine.Backend, error) { return fb, nil }, buildSpecForDir(out))
	addTask(t, s, "t1")
	if err := s.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	waitFor(t, 3*time.Second, func() bool { return fb.Stats().Submitted == 1 })
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := s.Finish(ctx); err != nil {
		t.Fatalf("finish: %v", err)
	}
	q := s.State()
	if q.QueueState != core.QueueStateIdle || len(q.Tasks) != 1 {
		t.Fatalf("state=%s tasks=%d", q.QueueState, len(q.Tasks))
	}
	if q.TaskByID("t1").Status != core.TaskStatusPending {
		t.Fatalf("task=%+v", q.TaskByID("t1"))
	}
	if fb.Stats().Closed < 1 {
		t.Fatal("finish must stop backend")
	}
}

func TestRecycleAfterNRecreatesBackendWhileRunning(t *testing.T) {
	out := t.TempDir()
	var mu sync.Mutex
	var instances []*fake.Backend
	factory := func(context.Context) (engine.Backend, error) {
		b := fake.New()
		b.SetDelay(200 * time.Millisecond)
		mu.Lock()
		instances = append(instances, b)
		mu.Unlock()
		return b, nil
	}
	logs := make(chan string, 32)
	s, _ := newTestService(t, factory, buildSpecForDir(out), func(o *Options) {
		o.OnLog = func(line string) {
			select {
			case logs <- line:
			default:
			}
		}
	})
	addTask(t, s, "t1")
	addTask(t, s, "t2")
	if err := s.UpdateSettings(core.QueueSettings{RecycleAfterN: 1}); err != nil {
		t.Fatal(err)
	}
	if err := s.Start(context.Background()); err != nil {
		t.Fatal(err)
	}

	found := false
	deadline := time.Now().Add(5 * time.Second)
	for !found && time.Now().Before(deadline) {
		select {
		case line := <-logs:
			if strings.Contains(line, "recycle") {
				found = true
			}
		case <-time.After(10 * time.Millisecond):
		}
	}
	if !found {
		t.Fatal("recycle log not observed")
	}
	if s.Status().State != core.QueueStateRunning {
		t.Fatalf("queue must keep running after recycle, state=%s", s.Status().State)
	}
	waitFor(t, 5*time.Second, func() bool {
		mu.Lock()
		n := len(instances)
		mu.Unlock()
		return n >= 2 && s.Status().State == core.QueueStateRunning
	})

	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := s.WaitIdle(ctx); err != nil {
		t.Fatalf("wait idle: %v", err)
	}
	q := s.State()
	for _, id := range []string{"t1", "t2"} {
		if task := q.TaskByID(id); task == nil || task.Status != core.TaskStatusSucceeded {
			t.Fatalf("%s status=%+v", id, task)
		}
	}
	mu.Lock()
	defer mu.Unlock()
	if len(instances) != 2 {
		t.Fatalf("backend instances=%d, want 2", len(instances))
	}
	for i, b := range instances {
		if stats := b.Stats(); stats.Closed != 1 {
			t.Fatalf("instance %d stats=%+v", i, stats)
		}
	}
}

func TestCancelActiveTaskContinuesQueueAndRetriesAtEnd(t *testing.T) {
	out := t.TempDir()
	fb := fake.New()
	fb.SetDelay(700 * time.Millisecond)
	s, _ := newTestService(t, func(context.Context) (engine.Backend, error) { return fb, nil }, buildSpecForDir(out))
	addTask(t, s, "t1")
	addTask(t, s, "t2")
	if err := s.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	waitFor(t, 3*time.Second, func() bool {
		st := s.Status()
		return st.ActiveTaskID == "t1" && st.ServerRunning && fb.Stats().Submitted == 1
	})
	if err := s.CancelTask("t1"); err != nil {
		t.Fatalf("cancel: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := s.WaitIdle(ctx); err != nil {
		t.Fatalf("wait idle: %v status=%+v queue=%+v fake=%+v", err, s.Status(), s.State(), fb.Stats())
	}
	q := s.State()
	// The canceled task returns to pending at the back of the queue, so the
	// following task runs next and the canceled one is retried afterwards.
	if task := q.TaskByID("t1"); task == nil || task.Status != core.TaskStatusSucceeded {
		t.Fatalf("retried task=%+v", task)
	}
	if q.Tasks[0].ID != "t2" || q.Tasks[1].ID != "t1" {
		t.Fatalf("unexpected order: %s, %s", q.Tasks[0].ID, q.Tasks[1].ID)
	}
	if task := q.TaskByID("t2"); task == nil || task.Status != core.TaskStatusSucceeded {
		t.Fatalf("next task=%+v", task)
	}
	if stats := fb.Stats(); stats.MaxActive != 1 || stats.Submitted != 3 {
		t.Fatalf("unexpected fake stats: %+v", stats)
	}
}

func TestRerunTaskUsesNextOutputVersion(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "tela-easyui_0001.mp4")
	if err := os.WriteFile(path, []byte("done"), 0o644); err != nil {
		t.Fatal(err)
	}
	s, _ := newTestService(t, nil, nil)
	id, err := s.Add(core.TaskRecord{
		ID:     "t1",
		Mode:   "image",
		Prompt: "same prompt",
		Params: core.TaskParams{Seed: -1, OutputPrefix: "tela-easyui"},
		Output: core.TaskOutput{
			Dir: dir, Prefix: "tela-easyui", BaseNum: 1, Version: 1,
			Ext: ".mp4", FileName: "tela-easyui_0001.mp4", Path: path,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	rerunID, err := s.RerunTask(id)
	if err != nil {
		t.Fatalf("rerun: %v", err)
	}
	q := s.State()
	rerun := q.TaskByID(rerunID)
	if rerun == nil {
		t.Fatal("missing rerun task")
	}
	if rerun.SourceTaskID != id || rerun.Status != core.TaskStatusPending {
		t.Fatalf("rerun=%+v", rerun)
	}
	if rerun.Output.FileName != "tela-easyui_0001_v002.mp4" {
		t.Fatalf("rerun output=%s", rerun.Output.FileName)
	}
	if rerun.Prompt != "same prompt" || rerun.Params.Seed != -1 {
		t.Fatalf("rerun did not preserve snapshot: %+v", rerun)
	}
}

func TestClearTasksKeepsOnlyActiveTask(t *testing.T) {
	out := t.TempDir()
	fb := fake.New()
	fb.SetDelay(3 * time.Second)
	s, path := newTestService(t, func(context.Context) (engine.Backend, error) { return fb, nil }, buildSpecForDir(out))
	addTask(t, s, "t1")
	addTask(t, s, "t2")
	addTask(t, s, "t3")
	if err := s.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	waitFor(t, 3*time.Second, func() bool {
		return s.Status().ActiveTaskID == "t1" && fb.Stats().Submitted == 1
	})
	if err := s.ClearTasks(); err != nil {
		t.Fatalf("clear: %v", err)
	}
	q := s.State()
	if len(q.Tasks) != 1 || q.Tasks[0].ID != "t1" {
		t.Fatalf("tasks after clear=%+v", q.Tasks)
	}
	// Clearing must be persisted so a restart does not restore removed tasks.
	s2, err := New(Options{Path: path, Backend: func(context.Context) (engine.Backend, error) { return fb, nil }, BuildSpec: buildSpecForDir(out)})
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	if q2 := s2.State(); len(q2.Tasks) != 1 || q2.Tasks[0].ID != "t1" {
		t.Fatalf("reloaded tasks=%+v", q2.Tasks)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = s.Pause(ctx, "user")
}

func TestFinalizerRunsBeforeSuccessAndUsesReturnedPath(t *testing.T) {
	out := t.TempDir()
	fb := fake.New()
	final := filepath.Join(out, "final.txt")
	calls := 0
	s, _ := newTestService(t, func(context.Context) (engine.Backend, error) { return fb, nil }, buildSpecForDir(out), func(o *Options) {
		o.Finalize = func(_ context.Context, spec engine.JobSpec, res engine.Result) (string, error) {
			calls++
			if strings.TrimSpace(res.TempPath) == "" {
				t.Errorf("finalizer should receive the temp render path")
			}
			if err := os.WriteFile(final, []byte("final"), 0o644); err != nil {
				return "", err
			}
			return final, nil
		}
	})
	addTask(t, s, "t1")
	if err := s.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := s.WaitIdle(ctx); err != nil {
		t.Fatalf("wait idle: %v", err)
	}
	if calls != 1 {
		t.Fatalf("finalizer calls=%d want 1", calls)
	}
	q := s.State()
	task := q.TaskByID("t1")
	if task == nil || task.Status != core.TaskStatusSucceeded {
		t.Fatalf("task=%+v", task)
	}
	if task.Output.Path != final {
		t.Fatalf("output path=%q want %q", task.Output.Path, final)
	}
	if b, err := os.ReadFile(final); err != nil || string(b) != "final" {
		t.Fatalf("final output=%q err=%v", string(b), err)
	}
}

func TestFinalizerFailureMarksTaskFailed(t *testing.T) {
	out := t.TempDir()
	fb := fake.New()
	s, _ := newTestService(t, func(context.Context) (engine.Backend, error) { return fb, nil }, buildSpecForDir(out), func(o *Options) {
		o.Finalize = func(context.Context, engine.JobSpec, engine.Result) (string, error) {
			return "", fmt.Errorf("finalize boom")
		}
	})
	addTask(t, s, "t1")
	if err := s.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := s.WaitIdle(ctx); err != nil {
		t.Fatalf("wait idle: %v", err)
	}
	q := s.State()
	task := q.TaskByID("t1")
	if task == nil || task.Status != core.TaskStatusFailed {
		t.Fatalf("task=%+v", task)
	}
	if !strings.Contains(task.Runtime.Error, "finalize boom") {
		t.Fatalf("runtime error=%q", task.Runtime.Error)
	}
}

func TestFailedTaskDoesNotBlockLaterTasks(t *testing.T) {
	out := t.TempDir()
	fb := fake.New()
	fb.SetDelay(time.Millisecond)
	fb.FailWait(1, fmt.Errorf("fake render failed"))
	s, _ := newTestService(t, func(context.Context) (engine.Backend, error) { return fb, nil }, buildSpecForDir(out))
	addTask(t, s, "t1")
	addTask(t, s, "t2")
	if err := s.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := s.WaitIdle(ctx); err != nil {
		t.Fatalf("wait idle: %v", err)
	}
	q := s.State()
	if task := q.TaskByID("t1"); task == nil || task.Status != core.TaskStatusFailed {
		t.Fatalf("failed task=%+v", task)
	}
	if task := q.TaskByID("t2"); task == nil || task.Status != core.TaskStatusSucceeded {
		t.Fatalf("later task=%+v", task)
	}
}

func TestEditTaskRoundTripAndPrefix(t *testing.T) {
	outDir := t.TempDir()
	s, path := newTestService(t,
		func(context.Context) (engine.Backend, error) { return fake.New(), nil },
		buildSpecForDir(t.TempDir()))

	out := core.TaskOutput{
		Dir: outDir, Prefix: "old", BaseNum: 7, Version: 2, Ext: ".mp4",
	}
	out.FileName = core.BuildOutputFileName(out.Prefix, out.BaseNum, out.Version, out.Ext)
	out.Path = filepath.Join(outDir, out.FileName)
	task := core.TaskRecord{
		ID: "t1", Mode: "image", Title: "before", Prompt: "before",
		Params: core.TaskParams{
			Size: "640x384", Seed: 1, Frames: "120",
			AudioMode: "generate", OutputPrefix: "old",
			RefLora: "ref.safetensors",
		},
		Output: out,
	}
	if _, err := s.Add(task); err != nil {
		t.Fatalf("add: %v", err)
	}

	patch := task
	patch.Title = "after"
	patch.Prompt = "after"
	patch.Params.Seed = 42
	patch.Params.OutputPrefix = "new"
	patch.Output.Prefix = "new"
	patch.Output.FileName = core.BuildOutputFileName("new", 7, 2, ".mp4")
	patch.Output.Path = filepath.Join(outDir, patch.Output.FileName)
	if err := s.EditTask("t1", patch); err != nil {
		t.Fatalf("edit: %v", err)
	}

	state := s.State()
	got := state.TaskByID("t1")
	if got == nil {
		t.Fatal("edited task not found")
	}
	if got.Prompt != "after" || got.Params.Seed != 42 || got.Params.RefLora != "ref.safetensors" {
		t.Fatalf("edited fields not round-tripped: %+v", got)
	}
	if got.Output.BaseNum != 7 || got.Output.Version != 2 || got.Output.Prefix != "new" {
		t.Fatalf("output identity/prefix wrong: %+v", got.Output)
	}
	if got.Output.FileName != patch.Output.FileName || got.Output.Path != patch.Output.Path {
		t.Fatalf("output name/path wrong: %+v", got.Output)
	}
	if b, err := os.ReadFile(path); err != nil || !strings.Contains(string(b), "after") {
		t.Fatalf("edit was not persisted: err=%v", err)
	}

	bad := patch
	bad.Output.BaseNum = 99
	if err := s.EditTask("t1", bad); err != nil {
		t.Fatalf("second edit: %v", err)
	}
	state = s.State()
	got = state.TaskByID("t1")
	if got.Output.BaseNum != 7 || got.Output.Prefix != "new" {
		t.Fatalf("output number changed illegally: %+v", got.Output)
	}
}
