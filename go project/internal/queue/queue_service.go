// Package queue implements the queue scheduler. It depends only on the core
// data model and the engine.Backend interface, so local serve, one-shot and
// future remote backends can all be swapped without changing the scheduler.
package queue

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"telah3/internal/core"
	"telah3/internal/engine"
)

// SpecBuilder converts a persisted task snapshot into an execution request.
// The GUI supplies this at integration time; Phase 4 tests use a small fake.
type SpecBuilder func(core.TaskRecord) (engine.JobSpec, error)

// ResultFinalizer runs after a job completes and before the task is marked
// succeeded. UI-side post-processing (for example, normalizing an upscaled
// video to 24 fps) is injected here so the scheduler stays independent of the
// GUI and of any particular backend. It returns the final output path.
type ResultFinalizer func(ctx context.Context, spec engine.JobSpec, res engine.Result) (string, error)

// BackendFactory creates a backend for one server session. Restarting the
// backend (recycleAfterN) is simply a new factory call plus Close() on the old
// one, which keeps the scheduler independent of local serve internals.
type BackendFactory func(ctx context.Context) (engine.Backend, error)

// ServerInfoProvider is optional. Backends that own a process can expose
// listen/PID information for the persisted queue file.
type ServerInfoProvider interface {
	ServerInfo() (listen string, pid int)
}

type Options struct {
	Path      string
	Backend   BackendFactory
	BuildSpec SpecBuilder
	Finalize  ResultFinalizer
	Now       func() time.Time
	OnChange  func()
	OnLog     func(string)
}

// Status is the small read-only view used by UI enable/disable logic.
type Status struct {
	State             core.QueueState
	PauseReason       string
	OneshotAllowed    bool
	OneshotBlockedBy  string
	ServerRunning     bool
	ActiveTaskID      string
	Pending           int
	Total             int
	RecycleAfterN     int
	RunCountSinceBoot int
}

type Service struct {
	mu      sync.Mutex
	rerunMu sync.Mutex // serializes output-path scans without blocking the run loop
	opt     Options
	q       core.QueueFile

	backend   engine.Backend
	activeID  string
	running   bool
	runCtx    context.Context
	runCancel context.CancelFunc
	jobCancel context.CancelFunc
	loopDone  chan struct{}
}

func New(opt Options) (*Service, error) {
	if strings.TrimSpace(opt.Path) == "" {
		opt.Path = core.QueuePath()
	}
	if opt.Now == nil {
		opt.Now = time.Now
	}
	q, err := core.LoadQueue(opt.Path)
	if err != nil {
		return nil, err
	}
	recovered, changed := core.RecoverQueueAfterCrash(q, opt.Now())
	// A stale PID/listen must never be reused after an abnormal exit.
	if recovered.QueueState != core.QueueStateRunning && recovered.Server != (core.QueueServer{}) {
		recovered.Server = core.QueueServer{}
		changed = true
	}
	if changed {
		if err := core.SaveQueueAtomic(opt.Path, recovered); err != nil {
			return nil, err
		}
	}
	return &Service{opt: opt, q: recovered}, nil
}

func (s *Service) now() time.Time {
	if s.opt.Now != nil {
		return s.opt.Now()
	}
	return time.Now()
}

func (s *Service) logf(format string, args ...any) {
	fn := s.opt.OnLog
	if fn == nil {
		return
	}
	line := fmt.Sprintf(format, args...)
	// Callbacks may query the service; never invoke them while holding mu.
	go fn(line)
}

func (s *Service) persistLocked() error {
	if err := core.SaveQueueAtomic(s.opt.Path, s.q); err != nil {
		s.logf("save queue failed: %v", err)
		return err
	}
	if s.opt.OnChange != nil {
		go s.opt.OnChange()
	}
	return nil
}

func cloneTask(t core.TaskRecord) core.TaskRecord {
	out := t
	out.Inputs.Images = append([]string(nil), t.Inputs.Images...)
	out.Inputs.Videos = append([]string(nil), t.Inputs.Videos...)
	out.Inputs.Audios = append([]string(nil), t.Inputs.Audios...)
	return out
}

func cloneQueue(q core.QueueFile) core.QueueFile {
	out := q
	out.Tasks = make([]core.TaskRecord, len(q.Tasks))
	for i := range q.Tasks {
		out.Tasks[i] = cloneTask(q.Tasks[i])
	}
	return out
}

func normalizeTaskRecord(t core.TaskRecord, now time.Time) core.TaskRecord {
	wrapped := core.QueueFile{Tasks: []core.TaskRecord{t}}
	out := core.NormalizeQueue(wrapped).Tasks[0]
	if strings.TrimSpace(out.CreatedAt) == "" {
		out.CreatedAt = now.Format(time.RFC3339)
	}
	if out.Output.Version <= 0 {
		out.Output.Version = 1
	}
	return cloneTask(out)
}

// State returns a defensive copy of the persisted queue.
func (s *Service) State() core.QueueFile {
	s.mu.Lock()
	defer s.mu.Unlock()
	return cloneQueue(s.q)
}

// Status reports queue/running state for manual render gating.
func (s *Service) Status() Status {
	s.mu.Lock()
	defer s.mu.Unlock()
	pending := 0
	for _, t := range s.q.Tasks {
		if t.Status == core.TaskStatusPending {
			pending++
		}
	}
	blocked := s.q.QueueState == core.QueueStateRunning || s.q.QueueState == core.QueueStateStopping
	st := Status{
		State:             s.q.QueueState,
		PauseReason:       s.q.PauseReason,
		OneshotAllowed:    !blocked,
		ServerRunning:     s.backend != nil,
		ActiveTaskID:      s.activeID,
		Pending:           pending,
		Total:             len(s.q.Tasks),
		RecycleAfterN:     s.q.Settings.RecycleAfterN,
		RunCountSinceBoot: s.q.Server.RunCountSinceBoot,
	}
	if blocked {
		st.OneshotBlockedBy = "queue_running"
	}
	return st
}

func (s *Service) UpdateSettings(settings core.QueueSettings) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.q.Settings = core.NormalizeQueue(s.q).Settings
	s.q.Settings = settings
	s.q.Settings = core.NormalizeQueue(s.q).Settings
	return s.persistLocked()
}

// Add appends a task snapshot. Refs/prompt/params are stored as-is so the task
// can be edited and rerun later without recreating the UI state.
func (s *Service) Add(task core.TaskRecord) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	task = normalizeTaskRecord(task, s.now())
	if task.Status == "" {
		task.Status = core.TaskStatusPending
	}
	for _, existing := range s.q.Tasks {
		if existing.ID == task.ID {
			return "", fmt.Errorf("duplicate task id: %s", task.ID)
		}
	}
	s.q.Tasks = append(s.q.Tasks, task)
	if err := s.persistLocked(); err != nil {
		return "", err
	}
	return task.ID, nil
}

func (s *Service) taskMutableLocked(id string) (int, bool) {
	for i := range s.q.Tasks {
		if s.q.Tasks[i].ID != id {
			continue
		}
		if s.activeID == id {
			return i, false
		}
		switch s.q.Tasks[i].Status {
		case core.TaskStatusSubmitting, core.TaskStatusQueued, core.TaskStatusRunning:
			return i, false
		}
		return i, true
	}
	return -1, false
}

// EditTask replaces user-editable fields while preserving runtime/output data.
func (s *Service) EditTask(id string, patch core.TaskRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	i, ok := s.taskMutableLocked(id)
	if !ok {
		if i < 0 {
			return fmt.Errorf("task not found: %s", id)
		}
		return fmt.Errorf("task %s is active and cannot be edited", id)
	}
	old := s.q.Tasks[i]
	patch.ID = old.ID
	patch.CreatedAt = old.CreatedAt
	patch.SourceTaskID = old.SourceTaskID
	patch.Status = old.Status
	patch.Runtime = old.Runtime
	// Keep the reserved output number/version. A prefix edit is allowed as long
	// as the directory, base number, version and extension stay unchanged.
	if sameOutputSlot(patch.Output, old.Output) && patch.Output.Version == old.Output.Version {
		patch.Output.Dir = old.Output.Dir
		patch.Output.BaseNum = old.Output.BaseNum
		patch.Output.Version = old.Output.Version
		patch.Output.Ext = old.Output.Ext
	} else {
		patch.Output = old.Output
	}
	s.q.Tasks[i] = normalizeTaskRecord(patch, s.now())
	return s.persistLocked()
}

func (s *Service) RemoveTask(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	i, ok := s.taskMutableLocked(id)
	if !ok {
		if i < 0 {
			return fmt.Errorf("task not found: %s", id)
		}
		return fmt.Errorf("task %s is active and cannot be removed", id)
	}
	s.q.Tasks = append(s.q.Tasks[:i], s.q.Tasks[i+1:]...)
	return s.persistLocked()
}

// ClearTasks removes every task that is not currently running/submitting. The
// active task (and any queued job attached to it) is preserved so clearing the
// queue never kills an in-flight render.
func (s *Service) ClearTasks() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	kept := make([]core.TaskRecord, 0, len(s.q.Tasks))
	for _, t := range s.q.Tasks {
		if s.activeID == t.ID {
			kept = append(kept, t)
			continue
		}
		switch t.Status {
		case core.TaskStatusSubmitting, core.TaskStatusQueued, core.TaskStatusRunning:
			kept = append(kept, t)
		default:
			// Removed task is no longer a valid edit target.
		}
	}
	if len(kept) == len(s.q.Tasks) {
		return nil
	}
	s.q.Tasks = kept
	return s.persistLocked()
}

// MoveTask reorders a pending/finished task. toIndex is the desired zero-based
// position in the full task list.
func (s *Service) MoveTask(id string, toIndex int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	from, ok := s.taskMutableLocked(id)
	if !ok {
		if from < 0 {
			return fmt.Errorf("task not found: %s", id)
		}
		return fmt.Errorf("task %s is active and cannot be moved", id)
	}
	if toIndex < 0 || toIndex >= len(s.q.Tasks) {
		return fmt.Errorf("target index out of range: %d", toIndex)
	}
	task := s.q.Tasks[from]
	copy(s.q.Tasks[from:], s.q.Tasks[from+1:])
	s.q.Tasks[len(s.q.Tasks)-1] = core.TaskRecord{}
	if toIndex > from {
		toIndex--
	}
	copy(s.q.Tasks[toIndex+1:], s.q.Tasks[toIndex:])
	s.q.Tasks[toIndex] = task
	return s.persistLocked()
}

func sameOutputBase(a, b core.TaskOutput) bool {
	return strings.EqualFold(filepath.Clean(a.Dir), filepath.Clean(b.Dir)) &&
		a.Prefix == b.Prefix && a.BaseNum == b.BaseNum
}

// sameOutputSlot compares the stable parts of a reserved output path. The
// prefix (and therefore the file name) may change, but the number and version
// may not.
func sameOutputSlot(a, b core.TaskOutput) bool {
	return strings.EqualFold(filepath.Clean(a.Dir), filepath.Clean(b.Dir)) &&
		a.BaseNum == b.BaseNum && strings.EqualFold(a.Ext, b.Ext)
}

func (s *Service) rerunOutput(src core.TaskRecord, tasks []core.TaskRecord) (core.TaskOutput, error) {
	out := src.Output
	if strings.TrimSpace(out.Dir) == "" || strings.TrimSpace(out.Prefix) == "" || out.BaseNum <= 0 {
		return core.TaskOutput{}, nil
	}
	ext := strings.TrimSpace(out.Ext)
	if ext == "" {
		ext = filepath.Ext(out.Path)
	}
	if ext == "" {
		ext = ".mp4"
	}
	reserved := map[string]struct{}{}
	maxVer := out.Version
	if maxVer <= 0 {
		maxVer = 1
	}
	for _, t := range tasks {
		if !sameOutputBase(t.Output, out) {
			continue
		}
		if strings.TrimSpace(t.Output.Path) != "" {
			reserved[strings.ToLower(t.Output.Path)] = struct{}{}
		}
		if t.Output.Version > maxVer {
			maxVer = t.Output.Version
		}
	}
	if next, err := core.NextOutputVersion(out.Dir, out.Prefix, out.BaseNum, ext); err == nil {
		if next > 0 && next-1 > maxVer {
			maxVer = next - 1
		}
	}
	return core.ReserveOutputVersion(out.Dir, out.Prefix, out.BaseNum, maxVer+1, ext, reserved)
}

// RerunTask creates a new pending task from a snapshot. When the source has a
// reserved output base, the rerun gets the next version (0001 -> 0001_v002).
// Output directory scans run outside s.mu so a large output folder cannot
// stall the running queue (the UI saw ~1 min freezes on "Render again").
func (s *Service) RerunTask(id string) (string, error) {
	s.rerunMu.Lock()
	defer s.rerunMu.Unlock()

	s.mu.Lock()
	i, ok := s.taskMutableLocked(id)
	if !ok {
		s.mu.Unlock()
		if i < 0 {
			return "", fmt.Errorf("task not found: %s", id)
		}
		return "", fmt.Errorf("task %s is active and cannot be rerun", id)
	}
	src := cloneTask(s.q.Tasks[i])
	snapshot := append([]core.TaskRecord(nil), s.q.Tasks...)
	s.mu.Unlock()

	out, err := s.rerunOutput(src, snapshot)
	if err != nil {
		return "", err
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.taskMutableLocked(id); !ok {
		return "", fmt.Errorf("task %s is active and cannot be rerun", id)
	}
	next := cloneTask(src)
	next.ID = ""
	next.CreatedAt = s.now().Format(time.RFC3339)
	next.SourceTaskID = src.ID
	next.Status = core.TaskStatusPending
	next.Runtime = core.TaskRuntime{}
	if out != (core.TaskOutput{}) {
		// Re-check against tasks added while the directory scan ran outside s.mu.
		// ReserveOutputVersion only stats candidate paths here (no ReadDir), so
		// holding s.mu is cheap and the returned output stays unique.
		reserved := map[string]struct{}{}
		for _, t := range s.q.Tasks {
			if strings.TrimSpace(t.Output.Path) != "" {
				reserved[strings.ToLower(t.Output.Path)] = struct{}{}
			}
		}
		if fresh, err := core.ReserveOutputVersion(out.Dir, out.Prefix, out.BaseNum, out.Version, out.Ext, reserved); err == nil {
			next.Output = fresh
		} else {
			next.Output = out
		}
	}
	next = normalizeTaskRecord(next, s.now())
	for _, existing := range s.q.Tasks {
		if existing.ID == next.ID {
			return "", fmt.Errorf("duplicate task id: %s", next.ID)
		}
	}
	s.q.Tasks = append(s.q.Tasks, next)
	if err := s.persistLocked(); err != nil {
		return "", err
	}
	return next.ID, nil
}

// Start starts or resumes the queue. Server startup is owned by the backend
// factory/Submit, never by the GUI.
func (s *Service) Start(ctx context.Context) error {
	s.logf("queue start requested")
	if ctx == nil {
		ctx = context.Background()
	}
	s.mu.Lock()
	if s.q.QueueState == core.QueueStateRunning || s.running {
		s.mu.Unlock()
		return nil
	}
	if !s.q.HasPending() {
		s.q.QueueState = core.QueueStateIdle
		s.q.PauseReason = ""
		s.q.Server.RunCountSinceBoot = 0
		if err := s.persistLocked(); err != nil {
			s.mu.Unlock()
			return err
		}
		s.mu.Unlock()
		return nil
	}
	runCtx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	s.q.QueueState = core.QueueStateRunning
	s.q.PauseReason = ""
	s.q.Server.RunCountSinceBoot = 0
	s.running = true
	s.runCtx = runCtx
	s.runCancel = cancel
	s.loopDone = done
	if err := s.persistLocked(); err != nil {
		cancel()
		s.running = false
		s.runCtx = nil
		s.runCancel = nil
		s.loopDone = nil
		s.q.QueueState = core.QueueStatePaused
		s.mu.Unlock()
		return err
	}
	s.mu.Unlock()
	go s.loop(runCtx, done)
	return nil
}

func (s *Service) ensureBackend(ctx context.Context) (engine.Backend, error) {
	s.mu.Lock()
	if s.backend != nil {
		b := s.backend
		s.mu.Unlock()
		return b, nil
	}
	if s.q.QueueState != core.QueueStateRunning || !s.running {
		s.mu.Unlock()
		return nil, fmt.Errorf("queue is not running")
	}
	factory := s.opt.Backend
	s.mu.Unlock()
	if factory == nil {
		return nil, fmt.Errorf("queue backend factory is not configured")
	}
	b, err := factory(ctx)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	if s.q.QueueState != core.QueueStateRunning || !s.running {
		s.mu.Unlock()
		_ = b.Close()
		return nil, fmt.Errorf("queue stopped while backend was starting")
	}
	s.backend = b
	if info, ok := b.(ServerInfoProvider); ok {
		listen, pid := info.ServerInfo()
		s.q.Server.Listen = listen
		s.q.Server.PID = pid
	} else {
		s.q.Server.Listen = ""
		s.q.Server.PID = 0
	}
	_ = s.persistLocked()
	s.mu.Unlock()
	s.logf("backend ready: %s", b.Name())
	return b, nil
}

func (s *Service) closeBackendLocked() error {
	b := s.backend
	s.backend = nil
	s.q.Server.Listen = ""
	s.q.Server.PID = 0
	if b == nil {
		return nil
	}
	s.logf("stopping backend %s", b.Name())
	return b.Close()
}

// Pause stops dispatch and the backend; interrupted work returns to pending.
func (s *Service) Pause(ctx context.Context, reason string) error {
	s.logf("queue pause requested reason=%s", strings.TrimSpace(reason))
	if strings.TrimSpace(reason) == "" {
		reason = "user"
	}
	return s.stopLoop(ctx, core.QueueStatePaused, reason)
}

// Finish ends the queue without deleting tasks.
func (s *Service) Finish(ctx context.Context) error {
	s.logf("queue finish requested")
	return s.stopLoop(ctx, core.QueueStateIdle, "")
}

// End is an alias for Finish for UI callers.
func (s *Service) End(ctx context.Context) error { return s.Finish(ctx) }

// Shutdown is called on app exit. A running queue becomes paused so the user
// can resume it after relaunch; an already paused queue stays paused.
func (s *Service) Shutdown(ctx context.Context) error {
	st := s.Status().State
	if st == core.QueueStateRunning || st == core.QueueStateStopping {
		return s.Pause(ctx, "shutdown")
	}
	s.mu.Lock()
	err := s.closeBackendLocked()
	if err == nil {
		err = s.persistLocked()
	}
	s.mu.Unlock()
	return err
}

func (s *Service) stopLoop(ctx context.Context, final core.QueueState, reason string) error {
	if ctx == nil {
		ctx = context.Background()
	}
	s.mu.Lock()
	done := s.loopDone
	cancel := s.runCancel
	s.q.QueueState = final
	if final == core.QueueStatePaused {
		s.q.PauseReason = reason
	} else {
		s.q.PauseReason = ""
		s.q.Server.RunCountSinceBoot = 0
	}
	if err := s.persistLocked(); err != nil {
		s.mu.Unlock()
		return err
	}
	s.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	if done != nil {
		select {
		case <-done:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	err := s.closeBackendLocked()
	s.markActiveInterruptedLocked("queue stopped")
	if final == core.QueueStateIdle {
		s.q.Server.RunCountSinceBoot = 0
	}
	if saveErr := s.persistLocked(); err == nil {
		err = saveErr
	}
	return err
}

// CancelTask cancels only the active task; the queue keeps running with the
// next pending task.
func (s *Service) CancelTask(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.activeID != id {
		return fmt.Errorf("task %s is not active", id)
	}
	if s.jobCancel == nil {
		return fmt.Errorf("task %s has no cancellable job", id)
	}
	s.jobCancel()
	return nil
}

// WaitIdle waits until the queue is no longer running.
func (s *Service) WaitIdle(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	for {
		st := s.Status().State
		if st != core.QueueStateRunning && st != core.QueueStateStopping {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}
}

func (s *Service) beginNextLocked() (core.TaskRecord, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.q.QueueState != core.QueueStateRunning || !s.running {
		return core.TaskRecord{}, false
	}
	idx := s.q.NextPendingIndex()
	if idx < 0 {
		return core.TaskRecord{}, false
	}
	t := &s.q.Tasks[idx]
	t.Status = core.TaskStatusSubmitting
	t.Runtime.AttemptCount++
	t.Runtime.StartedAt = s.now().Format(time.RFC3339)
	t.Runtime.FinishedAt = ""
	t.Runtime.Error = ""
	t.Runtime.ServerJobID = ""
	s.activeID = t.ID
	s.logf("task start: id=%s mode=%s title=%q", t.ID, t.Mode, t.Title)
	_ = s.persistLocked()
	return cloneTask(*t), true
}

func (s *Service) markSucceededLocked(id, outPath string) {
	t := s.q.TaskByID(id)
	if t == nil {
		return
	}
	t.Status = core.TaskStatusSucceeded
	t.Runtime.Error = ""
	t.Runtime.ServerJobID = ""
	t.Runtime.FinishedAt = s.now().Format(time.RFC3339)
	s.logf("task succeeded: id=%s output=%s", t.ID, outPath)
	if strings.TrimSpace(outPath) != "" {
		t.Output.Path = outPath
		if strings.TrimSpace(t.Output.FileName) == "" {
			t.Output.FileName = filepath.Base(outPath)
		}
	}
}

func (s *Service) markFailedLocked(id string, err error) {
	t := s.q.TaskByID(id)
	if t == nil {
		return
	}
	t.Status = core.TaskStatusFailed
	s.logf("task failed: id=%s err=%v", t.ID, err)
	t.Runtime.Error = err.Error()
	t.Runtime.ServerJobID = ""
	t.Runtime.FinishedAt = s.now().Format(time.RFC3339)
}

func (s *Service) markInterruptedLocked(id, reason string) {
	t := s.q.TaskByID(id)
	if t == nil {
		return
	}
	s.logf("task interrupted: id=%s reason=%s status=%s", t.ID, reason, t.Status)
	switch t.Status {
	case core.TaskStatusSucceeded, core.TaskStatusFailed, core.TaskStatusCanceled:
		return
	}
	t.Status = core.TaskStatusPending
	t.Runtime.Error = reason
	t.Runtime.ServerJobID = ""
	t.Runtime.FinishedAt = s.now().Format(time.RFC3339)
}

func (s *Service) markActiveInterruptedLocked(reason string) {
	if s.activeID != "" {
		s.markInterruptedLocked(s.activeID, reason)
	}
	s.activeID = ""
}

// moveTaskToEndLocked keeps a canceled task pending (resumable) without making
// the running queue immediately retry it before the following task.
func (s *Service) moveTaskToEndLocked(id string) {
	for i := range s.q.Tasks {
		if s.q.Tasks[i].ID != id {
			continue
		}
		task := s.q.Tasks[i]
		copy(s.q.Tasks[i:], s.q.Tasks[i+1:])
		s.q.Tasks[len(s.q.Tasks)-1] = task
		return
	}
}

func (s *Service) loop(ctx context.Context, done chan struct{}) {
	finalState := core.QueueStatePaused
	finalReason := "interrupted"
	defer func() {
		s.mu.Lock()
		if s.q.QueueState == core.QueueStateRunning || s.q.QueueState == core.QueueStateStopping {
			s.q.QueueState = finalState
			if finalState == core.QueueStatePaused && strings.TrimSpace(s.q.PauseReason) == "" {
				s.q.PauseReason = finalReason
			}
		}
		if finalState == core.QueueStateIdle {
			s.q.Server.RunCountSinceBoot = 0
		}
		s.markActiveInterruptedLocked("queue stopped")
		_ = s.closeBackendLocked()
		s.running = false
		s.runCtx = nil
		s.runCancel = nil
		s.jobCancel = nil
		_ = s.persistLocked()
		s.mu.Unlock()
		close(done)
	}()

	for {
		if ctx.Err() != nil {
			finalState = core.QueueStatePaused
			finalReason = "canceled"
			return
		}
		task, ok := s.beginNextLocked()
		if !ok {
			s.mu.Lock()
			stillRunning := s.q.QueueState == core.QueueStateRunning && s.running
			s.mu.Unlock()
			if stillRunning {
				finalState = core.QueueStateIdle
				finalReason = ""
			}
			return
		}

		build := s.opt.BuildSpec
		if build == nil {
			s.mu.Lock()
			s.markFailedLocked(task.ID, fmt.Errorf("queue spec builder is not configured"))
			s.activeID = ""
			_ = s.persistLocked()
			s.mu.Unlock()
			continue
		}
		spec, err := build(task)
		if err != nil {
			s.mu.Lock()
			s.markFailedLocked(task.ID, err)
			s.activeID = ""
			_ = s.persistLocked()
			s.mu.Unlock()
			continue
		}

		backend, err := s.ensureBackend(ctx)
		if err != nil {
			s.mu.Lock()
			s.markFailedLocked(task.ID, err)
			s.activeID = ""
			s.q.QueueState = core.QueueStatePaused
			s.q.PauseReason = "backend_start_failed"
			_ = s.persistLocked()
			s.mu.Unlock()
			finalState = core.QueueStatePaused
			finalReason = "backend_start_failed"
			return
		}

		jobCtx, jobCancel := context.WithCancel(ctx)
		s.mu.Lock()
		s.jobCancel = jobCancel
		s.mu.Unlock()
		job, err := backend.Submit(jobCtx, spec)
		if err != nil {
			jobCancel()
			s.mu.Lock()
			s.jobCancel = nil
			if ctx.Err() != nil {
				s.markInterruptedLocked(task.ID, "queue canceled")
				s.activeID = ""
				_ = s.persistLocked()
				s.mu.Unlock()
				finalState = core.QueueStatePaused
				finalReason = "canceled"
				return
			}
			s.markFailedLocked(task.ID, err)
			s.activeID = ""
			_ = s.persistLocked()
			s.mu.Unlock()
			continue
		}

		s.mu.Lock()
		if t := s.q.TaskByID(task.ID); t != nil {
			t.Status = core.TaskStatusQueued
			t.Runtime.ServerJobID = job.ID()
		}
		_ = s.persistLocked()
		s.mu.Unlock()

		res, waitErr := job.Wait(jobCtx)
		// Snapshot before cleanup: jobCancel() below would otherwise make every
		// real failure look like a user cancellation.
		jobCanceledByUser := jobCtx.Err() != nil
		jobCancel()
		s.mu.Lock()
		s.jobCancel = nil
		if waitErr != nil {
			switch {
			case ctx.Err() != nil:
				s.markInterruptedLocked(task.ID, "queue stopped")
				s.activeID = ""
				_ = s.persistLocked()
				s.mu.Unlock()
				finalState = core.QueueStatePaused
				finalReason = "canceled"
				return
			case jobCanceledByUser:
				s.markInterruptedLocked(task.ID, "task canceled")
				s.moveTaskToEndLocked(task.ID)
				s.activeID = ""
				_ = s.persistLocked()
				s.mu.Unlock()
				continue
			case s.q.QueueState != core.QueueStateRunning:
				s.markInterruptedLocked(task.ID, "queue stopped")
				s.activeID = ""
				_ = s.persistLocked()
				s.mu.Unlock()
				return
			default:
				s.markFailedLocked(task.ID, waitErr)
				s.activeID = ""
				_ = s.persistLocked()
				s.mu.Unlock()
				continue
			}
		}

		if finalize := s.opt.Finalize; finalize != nil {
			// jobCtx was canceled above; post-processing belongs to the queue
			// run context, not to the already-finished render job.
			finalPath, ferr := finalize(ctx, spec, res)
			if ferr != nil {
				// s.mu is already held from the Wait cleanup above.
				if ctx.Err() != nil {
					s.markInterruptedLocked(task.ID, "queue stopped")
					s.activeID = ""
					_ = s.persistLocked()
					s.mu.Unlock()
					finalState = core.QueueStatePaused
					finalReason = "canceled"
					return
				}
				s.markFailedLocked(task.ID, ferr)
				s.activeID = ""
				_ = s.persistLocked()
				s.mu.Unlock()
				continue
			}
			res.OutPath = finalPath
		}

		s.markSucceededLocked(task.ID, res.OutPath)
		s.activeID = ""
		s.q.Server.RunCountSinceBoot++
		recycle := s.q.Settings.RecycleAfterN > 0 && s.q.Server.RunCountSinceBoot >= s.q.Settings.RecycleAfterN
		_ = s.persistLocked()
		s.mu.Unlock()

		if recycle {
			s.mu.Lock()
			_ = s.closeBackendLocked()
			s.q.Server.RunCountSinceBoot = 0
			_ = s.persistLocked()
			s.mu.Unlock()
			s.logf("recycle: backend restarted after %d completed task(s)", s.Status().RecycleAfterN)
		}
	}
}
