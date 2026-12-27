package router

import (
	"context"
	"errors"
	"strings"
	"testing"

	"telah3/internal/core"
	"telah3/internal/engine"
)

func TestRouteDecisions(t *testing.T) {
	tests := []struct {
		name     string
		kind     engine.TaskKind
		req      engine.Request
		useServe bool
		key      SessionKey
	}{
		{
			name:     "plain image",
			kind:     engine.TaskKindImage,
			req:      engine.Request{Prompt: "a red apple"},
			useServe: true,
			key:      SessionKey{Kind: SessionImage, Checkpoint: CheckpointFL2VA},
		},
		{
			name:     "image with reference picture uses serve edits",
			kind:     engine.TaskKindImage,
			req:      engine.Request{Prompt: "p", Images: []string{"ref.png"}},
			useServe: true,
			key:      SessionKey{Kind: SessionImage, Checkpoint: CheckpointFL2VA},
		},
		{
			name:     "plain text-to-video",
			kind:     engine.TaskKindFL2VA,
			req:      engine.Request{Prompt: "p", Frames: 121},
			useServe: true,
			key:      SessionKey{Kind: SessionVideo, Checkpoint: CheckpointFL2VA},
		},
		{
			name:     "ref2v without refs uses ref2va checkpoint via serve",
			kind:     engine.TaskKindRef2V,
			req:      engine.Request{Prompt: "p"},
			useServe: true,
			key:      SessionKey{Kind: SessionVideo, Checkpoint: CheckpointRef2V},
		},
		{
			name:     "ref2v with reference video uses serve",
			kind:     engine.TaskKindRef2V,
			req:      engine.Request{Prompt: "p", Videos: []string{"v.mp4"}},
			useServe: true,
			key:      SessionKey{Kind: SessionVideo, Checkpoint: CheckpointRef2V},
		},
		{
			name:     "fl2va with first frame uses serve",
			kind:     engine.TaskKindFL2VA,
			req:      engine.Request{Prompt: "p", FirstFrame: "f.png"},
			useServe: true,
			key:      SessionKey{Kind: SessionVideo, Checkpoint: CheckpointFL2VA},
		},
		{
			name:     "fl2va with last frame uses serve",
			kind:     engine.TaskKindFL2VA,
			req:      engine.Request{Prompt: "p", LastFrame: "l.png"},
			useServe: true,
			key:      SessionKey{Kind: SessionVideo, Checkpoint: CheckpointFL2VA},
		},
		{
			name:     "video with audio ref and generate mode uses serve",
			kind:     engine.TaskKindRef2V,
			req:      engine.Request{Prompt: "p", Audios: []string{"a.wav"}, AudioMode: "generate"},
			useServe: true,
			key:      SessionKey{Kind: SessionVideo, Checkpoint: CheckpointRef2V},
		},
		{
			name: "video with audio ref and none mode stays oneshot",
			kind: engine.TaskKindRef2V,
			req:  engine.Request{Prompt: "p", Audios: []string{"a.wav"}},
		},
		{
			name: "video with lora falls back",
			kind: engine.TaskKindFL2VA,
			req:  engine.Request{Prompt: "p", LoraFile: "turbo.safetensors"},
		},
		{
			name: "image with lora falls back",
			kind: engine.TaskKindImage,
			req:  engine.Request{Prompt: "p", LoraFile: "turbo.safetensors"},
		},
		{
			name: "image with video input stays oneshot",
			kind: engine.TaskKindImage,
			req:  engine.Request{Prompt: "p", Videos: []string{"v.mp4"}},
		},
		{
			name: "image with audio input stays oneshot",
			kind: engine.TaskKindImage,
			req:  engine.Request{Prompt: "p", Audios: []string{"a.wav"}},
		},
		{
			name: "upscale falls back",
			kind: engine.TaskKindUpscale,
			req:  engine.Request{UpscaleMode: "relayvsr-x2", VideoPath: "in.mp4"},
		},
		{
			name: "unknown kind falls back",
			kind: engine.TaskKind("mystery"),
			req:  engine.Request{Prompt: "p"},
		},
		{
			name: "video with audio track mode falls back",
			kind: engine.TaskKindFL2VA,
			req:  engine.Request{Prompt: "p", Frames: 121, AudioMode: "track"},
		},
		{
			name: "image with audio track mode falls back",
			kind: engine.TaskKindImage,
			req:  engine.Request{Prompt: "p", AudioMode: "track"},
		},
		{
			name: "video with voiceRef mode falls back",
			kind: engine.TaskKindFL2VA,
			req:  engine.Request{Prompt: "p", Frames: 121, AudioMode: "voiceRef"},
		},
		{
			name:     "video with generate speech mode uses serve",
			kind:     engine.TaskKindFL2VA,
			req:      engine.Request{Prompt: "p", Frames: 121, AudioMode: "generate"},
			useServe: true,
			key:      SessionKey{Kind: SessionVideo, Checkpoint: CheckpointFL2VA},
		},
		{
			name: "image with generate speech mode falls back",
			kind: engine.TaskKindImage,
			req:  engine.Request{Prompt: "p", AudioMode: "generate"},
		},
		{
			name: "ref2v first frame stays oneshot",
			kind: engine.TaskKindRef2V,
			req:  engine.Request{Prompt: "p", FirstFrame: "f.png"},
		},
		{
			name: "image with complete lora schedule stays oneshot",
			kind: engine.TaskKindImage,
			req: engine.Request{Prompt: "p", LoraFile: "turbo.safetensors", LoraShift: "6/3",
				LoraKnots: "1.0,0.0", LoraSteps: 8},
		},
		{
			name:     "video with track audio file uses serve",
			kind:     engine.TaskKindRef2V,
			req:      engine.Request{Prompt: "p", Audios: []string{"track.wav"}, AudioMode: "track"},
			useServe: true,
			key:      SessionKey{Kind: SessionVideo, Checkpoint: CheckpointRef2V},
		},
		{
			name:     "video with voiceRef audio file uses serve",
			kind:     engine.TaskKindRef2V,
			req:      engine.Request{Prompt: "p", Audios: []string{"voice.wav"}, AudioMode: "voiceRef"},
			useServe: true,
			key:      SessionKey{Kind: SessionVideo, Checkpoint: CheckpointRef2V},
		},
		{
			name:     "video with complete lora schedule uses serve with lora key",
			kind:     engine.TaskKindFL2VA,
			req:      engine.Request{Prompt: "p", LoraFile: "turbo.safetensors", LoraShift: "6/3", LoraKnots: "1.0,0.0", LoraSteps: 8},
			useServe: true,
			key: SessionKey{Kind: SessionVideo, Checkpoint: CheckpointFL2VA, LoraFile: "turbo.safetensors",
				LoraShift: "6/3", LoraKnots: "1.0,0.0", LoraSteps: 8},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := Route(tt.kind, tt.req)
			if d.UseServe != tt.useServe {
				t.Fatalf("UseServe=%v want %v (reason=%s)", d.UseServe, tt.useServe, d.Reason)
			}
			if d.UseServe && d.Key != tt.key {
				t.Fatalf("key=%v want %v", d.Key, tt.key)
			}
			if d.Reason == "" {
				t.Fatal("reason must not be empty")
			}
		})
	}
}

// fakeBackend records submits and closes for router tests.
type fakeBackend struct {
	name     string
	submits  *int
	closes   *int
	ck       string
	failNext bool
}

func (b *fakeBackend) Name() string { return b.name }
func (b *fakeBackend) Capabilities() engine.Capabilities {
	return engine.Capabilities{SupportsQueue: true}
}
func (b *fakeBackend) Submit(ctx context.Context, spec engine.JobSpec) (engine.Job, error) {
	*b.submits++
	if b.failNext {
		return nil, context.DeadlineExceeded
	}
	return &fakeJob{id: b.name}, nil
}
func (b *fakeBackend) Close() error {
	*b.closes++
	return nil
}
func (b *fakeBackend) ServerInfo() (string, int) { return "127.0.0.1:8765", 1234 }

type fakeJob struct{ id string }

func (j *fakeJob) ID() string                                      { return j.id }
func (j *fakeJob) Wait(ctx context.Context) (engine.Result, error) { return engine.Result{}, nil }
func (j *fakeJob) Cancel() error                                   { return nil }

func TestRouterReusesSessionForSameKey(t *testing.T) {
	submits, closes := 0, 0
	sessions := 0
	r := New(Options{
		Serve: func(ck string) (engine.Backend, error) {
			sessions++
			return &fakeBackend{name: "serve", submits: &submits, closes: &closes, ck: ck}, nil
		},
		Oneshot: func() engine.Backend {
			return &fakeBackend{name: "oneshot", submits: &submits, closes: &closes}
		},
	})
	req := engine.Request{Kind: engine.TaskKindImage, Prompt: "p"}
	for i := 0; i < 3; i++ {
		if _, err := r.Submit(context.Background(), engine.JobSpec{Request: req}); err != nil {
			t.Fatal(err)
		}
	}
	if sessions != 1 {
		t.Fatalf("serve sessions=%d want 1 (session reuse broken)", sessions)
	}
	if submits != 3 || closes != 0 {
		t.Fatalf("submits=%d closes=%d", submits, closes)
	}
	if r.SessionCount() != 1 {
		t.Fatalf("SessionCount=%d", r.SessionCount())
	}
}

func TestRouterRestartsSessionOnTypeSwitch(t *testing.T) {
	submits, closes := 0, 0
	var keys []string
	r := New(Options{
		Serve: func(ck string) (engine.Backend, error) {
			keys = append(keys, ck)
			return &fakeBackend{name: "serve", submits: &submits, closes: &closes, ck: ck}, nil
		},
		Oneshot: func() engine.Backend {
			return &fakeBackend{name: "oneshot", submits: &submits, closes: &closes}
		},
	})
	// image 鈫?video: same checkpoint but different kind 鈫?restart.
	if _, err := r.Submit(context.Background(), engine.JobSpec{Request: engine.Request{Kind: engine.TaskKindImage, Prompt: "p"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Submit(context.Background(), engine.JobSpec{Request: engine.Request{Kind: engine.TaskKindFL2VA, Prompt: "p", Frames: 22}}); err != nil {
		t.Fatal(err)
	}
	if closes != 1 {
		t.Fatalf("closes=%d want 1 (image session must stop before video)", closes)
	}
	if r.Session() != (SessionKey{Kind: SessionVideo, Checkpoint: CheckpointFL2VA}) {
		t.Fatalf("session=%v", r.Session())
	}

	// ref2v without refs 鈫?different checkpoint 鈫?restart again.
	if _, err := r.Submit(context.Background(), engine.JobSpec{Request: engine.Request{Kind: engine.TaskKindRef2V, Prompt: "p"}}); err != nil {
		t.Fatal(err)
	}
	if closes != 2 {
		t.Fatalf("closes=%d want 2", closes)
	}
	if r.Session() != (SessionKey{Kind: SessionVideo, Checkpoint: CheckpointRef2V}) {
		t.Fatalf("session=%v", r.Session())
	}
}

func TestRouterRestartsSessionOnLoraChange(t *testing.T) {
	submits, closes := 0, 0
	var keys []SessionKey
	r := New(Options{
		ServeForSession: func(key SessionKey) (engine.Backend, error) {
			keys = append(keys, key)
			return &fakeBackend{name: "serve", submits: &submits, closes: &closes}, nil
		},
		Oneshot: func() engine.Backend {
			return &fakeBackend{name: "oneshot", submits: &submits, closes: &closes}
		},
	})
	base := engine.Request{Kind: engine.TaskKindFL2VA, Prompt: "p", Frames: 22,
		LoraShift: "6/3", LoraKnots: "1.0,0.0", LoraSteps: 8}
	first := base
	first.LoraFile = "turbo_a.safetensors"
	second := base
	second.LoraFile = "turbo_b.safetensors"
	for _, req := range []engine.Request{first, first, second} {
		if _, err := r.Submit(context.Background(), engine.JobSpec{Request: req}); err != nil {
			t.Fatal(err)
		}
	}
	if len(keys) != 2 || keys[0].LoraFile != "turbo_a.safetensors" || keys[1].LoraFile != "turbo_b.safetensors" {
		t.Fatalf("serve keys=%+v", keys)
	}
	if closes != 1 || r.SessionCount() != 2 || submits != 3 {
		t.Fatalf("closes=%d sessions=%d submits=%d", closes, r.SessionCount(), submits)
	}
}

func TestRouterRestartsSessionOnComponentSigChange(t *testing.T) {
	submits, closes := 0, 0
	var keys []SessionKey
	sig := "sig-a"
	r := New(Options{
		ComponentSig: func() string { return sig },
		ServeForSession: func(key SessionKey) (engine.Backend, error) {
			keys = append(keys, key)
			return &fakeBackend{name: "serve", submits: &submits, closes: &closes}, nil
		},
		Oneshot: func() engine.Backend {
			return &fakeBackend{name: "oneshot", submits: &submits, closes: &closes}
		},
	})
	for _, cur := range []string{"sig-a", "sig-a", "sig-b", "sig-b"} {
		sig = cur
		if _, err := r.Submit(context.Background(), engine.JobSpec{Request: engine.Request{Kind: engine.TaskKindImage, Prompt: "p"}}); err != nil {
			t.Fatal(err)
		}
	}
	if len(keys) != 2 {
		t.Fatalf("serve factory calls = %d (%+v), want 2 (one per component signature)", len(keys), keys)
	}
	if keys[0].ComponentSig != "sig-a" || keys[1].ComponentSig != "sig-b" {
		t.Fatalf("SessionKey.ComponentSig not propagated: %+v", keys)
	}
	if closes != 1 || r.SessionCount() != 2 || submits != 4 {
		t.Fatalf("closes=%d sessions=%d submits=%d", closes, r.SessionCount(), submits)
	}
}

func TestRouterNilComponentSigLeavesComponentSigEmpty(t *testing.T) {
	submits, closes := 0, 0
	var keys []SessionKey
	r := New(Options{
		ServeForSession: func(key SessionKey) (engine.Backend, error) {
			keys = append(keys, key)
			return &fakeBackend{name: "serve", submits: &submits, closes: &closes}, nil
		},
	})
	if _, err := r.Submit(context.Background(), engine.JobSpec{Request: engine.Request{Kind: engine.TaskKindImage, Prompt: "p"}}); err != nil {
		t.Fatal(err)
	}
	if len(keys) != 1 || keys[0].ComponentSig != "" {
		t.Fatalf("nil Options.ComponentSig must leave SessionKey.ComponentSig empty: %+v", keys)
	}
}

func TestRouterStopsServeForOneshotTask(t *testing.T) {
	submits, closes := 0, 0
	r := New(Options{
		Serve: func(ck string) (engine.Backend, error) {
			return &fakeBackend{name: "serve", submits: &submits, closes: &closes}, nil
		},
		Oneshot: func() engine.Backend {
			return &fakeBackend{name: "oneshot", submits: &submits, closes: &closes}
		},
	})
	// serve image first.
	if _, err := r.Submit(context.Background(), engine.JobSpec{Request: engine.Request{Kind: engine.TaskKindImage, Prompt: "p"}}); err != nil {
		t.Fatal(err)
	}
	// then an upscale task: serve must stop, oneshot runs.
	if _, err := r.Submit(context.Background(), engine.JobSpec{
		Plan:    core.RenderPlan{Exe: "tela.exe", Args: []string{"render"}, OutPath: "out.mp4"},
		Request: engine.Request{Kind: engine.TaskKindUpscale, UpscaleMode: "relayvsr-x2", VideoPath: "in.mp4"},
	}); err != nil {
		t.Fatal(err)
	}
	if closes != 1 {
		t.Fatalf("closes=%d want 1 (serve stopped for oneshot)", closes)
	}
	if r.Session() != (SessionKey{}) {
		t.Fatalf("session should be empty after oneshot, got %v", r.Session())
	}
	// next serve task starts a fresh session.
	if _, err := r.Submit(context.Background(), engine.JobSpec{Request: engine.Request{Kind: engine.TaskKindImage, Prompt: "p"}}); err != nil {
		t.Fatal(err)
	}
	if r.SessionCount() != 2 {
		t.Fatalf("SessionCount=%d want 2", r.SessionCount())
	}
}

func TestRouterCloseStopsSession(t *testing.T) {
	submits, closes := 0, 0
	r := New(Options{
		Serve: func(ck string) (engine.Backend, error) {
			return &fakeBackend{name: "serve", submits: &submits, closes: &closes}, nil
		},
		Oneshot: func() engine.Backend {
			return &fakeBackend{name: "oneshot", submits: &submits, closes: &closes}
		},
	})
	if _, err := r.Submit(context.Background(), engine.JobSpec{Request: engine.Request{Kind: engine.TaskKindImage, Prompt: "p"}}); err != nil {
		t.Fatal(err)
	}
	if err := r.Close(); err != nil {
		t.Fatal(err)
	}
	if closes != 1 {
		t.Fatalf("closes=%d want 1", closes)
	}
	if _, err := r.Submit(context.Background(), engine.JobSpec{Request: engine.Request{Kind: engine.TaskKindImage, Prompt: "p"}}); err == nil {
		t.Fatal("submit after Close must fail")
	}
}

func TestRouterPureOneshotQueueNeverStartsServe(t *testing.T) {
	submits, closes := 0, 0
	sessions := 0
	r := New(Options{
		Serve: func(ck string) (engine.Backend, error) {
			sessions++
			return &fakeBackend{name: "serve", submits: &submits, closes: &closes}, nil
		},
		Oneshot: func() engine.Backend {
			return &fakeBackend{name: "oneshot", submits: &submits, closes: &closes}
		},
	})
	for i := 0; i < 3; i++ {
		if _, err := r.Submit(context.Background(), engine.JobSpec{
			Plan:    core.RenderPlan{Exe: "tela.exe", Args: []string{"render"}, OutPath: "out.mp4"},
			Request: engine.Request{Kind: engine.TaskKindUpscale, UpscaleMode: "relayvsr-x2", VideoPath: "in.mp4"},
		}); err != nil {
			t.Fatal(err)
		}
	}
	if sessions != 0 {
		t.Fatalf("serve sessions=%d want 0 (lazy start broken)", sessions)
	}
	if submits != 3 {
		t.Fatalf("submits=%d want 3", submits)
	}
}

func TestRouterServeInfoDelegates(t *testing.T) {
	submits, closes := 0, 0
	r := New(Options{
		Serve: func(ck string) (engine.Backend, error) {
			return &fakeBackend{name: "serve", submits: &submits, closes: &closes}, nil
		},
		Oneshot: func() engine.Backend {
			return &fakeBackend{name: "oneshot", submits: &submits, closes: &closes}
		},
	})
	if _, err := r.Submit(context.Background(), engine.JobSpec{Request: engine.Request{Kind: engine.TaskKindImage, Prompt: "p"}}); err != nil {
		t.Fatal(err)
	}
	listen, pid := r.ServeInfo()
	if listen != "127.0.0.1:8765" || pid != 1234 {
		t.Fatalf("listen=%q pid=%d", listen, pid)
	}
	// The queue scheduler looks for ServerInfo(), not ServeInfo().
	listen2, pid2 := r.ServerInfo()
	if listen2 != listen || pid2 != pid {
		t.Fatalf("ServerInfo=%q,%d want %q,%d", listen2, pid2, listen, pid)
	}
}

// stubBackend/stubJob model async serve failures that only surface in Wait.
type stubBackend struct {
	name      string
	submitErr error
	jobFn     func(spec engine.JobSpec) *stubJob
	submits   int
	closes    int
	lastSpec  engine.JobSpec
}

func (b *stubBackend) Name() string { return b.name }
func (b *stubBackend) Capabilities() engine.Capabilities {
	return engine.Capabilities{SupportsQueue: true}
}
func (b *stubBackend) Submit(ctx context.Context, spec engine.JobSpec) (engine.Job, error) {
	b.submits++
	b.lastSpec = spec
	if b.submitErr != nil {
		return nil, b.submitErr
	}
	j := b.jobFn(spec)
	if j.id == "" {
		j.id = b.name
	}
	return j, nil
}
func (b *stubBackend) Close() error { b.closes++; return nil }

type stubJob struct {
	id      string
	res     engine.Result
	waitErr error
	cancels int
}

func (j *stubJob) ID() string { return j.id }
func (j *stubJob) Wait(ctx context.Context) (engine.Result, error) {
	return j.res, j.waitErr
}
func (j *stubJob) Cancel() error { j.cancels++; return nil }

func ledgerRef2VSpec() engine.JobSpec {
	return engine.JobSpec{
		Plan: core.RenderPlan{Exe: "tela.exe", OutPath: "out.mp4", TempOutPath: "out.part.mp4", Args: []string{"render"}},
		Request: engine.Request{
			Kind:      engine.TaskKindRef2V,
			Prompt:    "p",
			Images:    []string{"ref.png"},
			LoraFile:  "ref4.safetensors",
			LoraShift: "12/3",
			LoraSteps: 4,
		},
	}
}

func newLedgerTestRouter(t *testing.T, serveB, oneshotB engine.Backend, sessions *int) *Router {
	t.Helper()
	return New(Options{
		ServeForSession: func(key SessionKey) (engine.Backend, error) {
			*sessions++
			return serveB, nil
		},
		Oneshot: func() engine.Backend { return oneshotB },
	})
}

func TestRouterLedgerGateAsyncWaitFallsBackToOneshot(t *testing.T) {
	spec := ledgerRef2VSpec()
	serveJobStub := &stubJob{id: "srv1", waitErr: errors.New("serve video job failed: cannot upgrade shared ledger gate")}
	serveB := &stubBackend{name: "serve", jobFn: func(engine.JobSpec) *stubJob { return serveJobStub }}
	oneshotJob := &stubJob{id: "one1", res: engine.Result{OutPath: spec.Plan.OutPath}}
	oneshotB := &stubBackend{name: "oneshot", jobFn: func(engine.JobSpec) *stubJob { return oneshotJob }}
	sessions := 0
	r := newLedgerTestRouter(t, serveB, oneshotB, &sessions)
	defer r.Close()

	job, err := r.Submit(context.Background(), spec)
	if err != nil {
		t.Fatalf("Submit: %v", err)
	}
	res, err := job.Wait(context.Background())
	if err != nil {
		t.Fatalf("Wait should succeed via oneshot fallback, got %v", err)
	}
	if res.OutPath != spec.Plan.OutPath {
		t.Fatalf("res.OutPath=%q want %q", res.OutPath, spec.Plan.OutPath)
	}
	if oneshotB.submits != 1 {
		t.Fatalf("oneshot submits=%d want 1", oneshotB.submits)
	}
	if oneshotB.lastSpec.Plan.Args[0] != "render" || oneshotB.lastSpec.Request.Prompt != "p" {
		t.Fatalf("oneshot did not receive original spec: %+v", oneshotB.lastSpec)
	}
	// Broken serve must be closed BEFORE oneshot runs so VRAM is released.
	if serveB.closes != 1 {
		t.Fatalf("serve closes=%d want 1 (serve must be closed before oneshot retry)", serveB.closes)
	}
	if l, _ := r.ServeInfo(); l != "" {
		t.Fatalf("ServeInfo listen should be empty after fallback")
	}

	// Subsequent tasks in the same router must skip serve entirely.
	job2, err := r.Submit(context.Background(), spec)
	if err != nil {
		t.Fatalf("second Submit: %v", err)
	}
	if _, err := job2.Wait(context.Background()); err != nil {
		t.Fatalf("second Wait: %v", err)
	}
	if serveB.submits != 1 || sessions != 1 {
		t.Fatalf("serve should not be used again (submits=%d sessions=%d)", serveB.submits, sessions)
	}
	if oneshotB.submits != 2 {
		t.Fatalf("oneshot submits=%d want 2", oneshotB.submits)
	}
}

func TestRouterLedgerGateSubmitErrorFallsBackToOneshot(t *testing.T) {
	spec := ledgerRef2VSpec()
	serveB := &stubBackend{
		name:      "serve",
		submitErr: errors.New("cannot upgrade shared ledger gate"),
		jobFn:     func(engine.JobSpec) *stubJob { return &stubJob{} },
	}
	oneshotB := &stubBackend{
		name:  "oneshot",
		jobFn: func(engine.JobSpec) *stubJob { return &stubJob{res: engine.Result{OutPath: spec.Plan.OutPath}} },
	}
	sessions := 0
	r := newLedgerTestRouter(t, serveB, oneshotB, &sessions)
	defer r.Close()

	job, err := r.Submit(context.Background(), spec)
	if err != nil {
		t.Fatalf("Submit should fall back on ledger gate error, got %v", err)
	}
	if _, err := job.Wait(context.Background()); err != nil {
		t.Fatalf("Wait: %v", err)
	}
	if oneshotB.submits != 1 || serveB.closes != 1 {
		t.Fatalf("oneshot submits=%d serve closes=%d", oneshotB.submits, serveB.closes)
	}
	if _, err := r.Submit(context.Background(), spec); err != nil {
		t.Fatalf("second Submit: %v", err)
	}
	if sessions != 1 {
		t.Fatalf("serve sessions=%d want 1", sessions)
	}
}

func TestRouterNonLedgerServeErrorDoesNotFallback(t *testing.T) {
	spec := ledgerRef2VSpec()
	serveB := &stubBackend{
		name:  "serve",
		jobFn: func(engine.JobSpec) *stubJob { return &stubJob{waitErr: errors.New("CUDA out of memory")} },
	}
	oneshotB := &stubBackend{name: "oneshot", jobFn: func(engine.JobSpec) *stubJob { return &stubJob{} }}
	sessions := 0
	r := newLedgerTestRouter(t, serveB, oneshotB, &sessions)
	defer r.Close()

	job, err := r.Submit(context.Background(), spec)
	if err != nil {
		t.Fatalf("Submit: %v", err)
	}
	_, err = job.Wait(context.Background())
	if err == nil || !strings.Contains(err.Error(), "CUDA out of memory") {
		t.Fatalf("expected original OOM error, got %v", err)
	}
	if oneshotB.submits != 0 {
		t.Fatalf("oneshot must not run for non-ledger errors (submits=%d)", oneshotB.submits)
	}
	if serveB.closes != 0 {
		t.Fatalf("healthy serve session should stay open (closes=%d)", serveB.closes)
	}
}

func TestRouterLedgerFallbackRespectsContextCancelAndClosedRouter(t *testing.T) {
	spec := ledgerRef2VSpec()
	serveB := &stubBackend{
		name: "serve",
		jobFn: func(engine.JobSpec) *stubJob {
			return &stubJob{waitErr: errors.New("cannot upgrade shared ledger gate")}
		},
	}
	oneshotB := &stubBackend{name: "oneshot", jobFn: func(engine.JobSpec) *stubJob { return &stubJob{} }}
	sessions := 0
	r := newLedgerTestRouter(t, serveB, oneshotB, &sessions)
	defer r.Close()

	job, err := r.Submit(context.Background(), spec)
	if err != nil {
		t.Fatalf("Submit: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := job.Wait(ctx); err == nil || !isLedgerGateError(err) {
		t.Fatalf("expected ledger error without fallback when ctx already canceled, got %v", err)
	}
	if oneshotB.submits != 0 {
		t.Fatalf("oneshot must not run when ctx canceled (submits=%d)", oneshotB.submits)
	}

	// A closed router must not start oneshot work either.
	job2, err := r.Submit(context.Background(), spec)
	if err != nil {
		t.Fatalf("Submit 2: %v", err)
	}
	_ = r.Close()
	if _, err := job2.Wait(context.Background()); err == nil {
		t.Fatal("expected error after router close")
	}
	if oneshotB.submits != 0 {
		t.Fatalf("oneshot must not run after router close (submits=%d)", oneshotB.submits)
	}
}

func TestRouterLedgerFallbackReportsOneshotFailure(t *testing.T) {
	spec := ledgerRef2VSpec()
	serveB := &stubBackend{
		name: "serve",
		jobFn: func(engine.JobSpec) *stubJob {
			return &stubJob{waitErr: errors.New("cannot upgrade shared ledger gate")}
		},
	}
	oneshotB := &stubBackend{
		name:      "oneshot",
		submitErr: errors.New("empty execution plan"),
		jobFn:     func(engine.JobSpec) *stubJob { return &stubJob{} },
	}
	sessions := 0
	r := newLedgerTestRouter(t, serveB, oneshotB, &sessions)
	defer r.Close()

	job, err := r.Submit(context.Background(), spec)
	if err != nil {
		t.Fatalf("Submit: %v", err)
	}
	_, err = job.Wait(context.Background())
	if err == nil || !strings.Contains(err.Error(), "oneshot fallback") {
		t.Fatalf("expected fallback failure error, got %v", err)
	}
}

func TestServeJobCancelDelegatesToActiveJob(t *testing.T) {
	spec := ledgerRef2VSpec()
	first := &stubJob{id: "srv", waitErr: errors.New("cannot upgrade shared ledger gate")}
	serveB := &stubBackend{name: "serve", jobFn: func(engine.JobSpec) *stubJob { return first }}
	second := &stubJob{id: "one"}
	oneshotB := &stubBackend{name: "oneshot", jobFn: func(engine.JobSpec) *stubJob { return second }}
	sessions := 0
	r := newLedgerTestRouter(t, serveB, oneshotB, &sessions)
	defer r.Close()

	job, err := r.Submit(context.Background(), spec)
	if err != nil {
		t.Fatalf("Submit: %v", err)
	}
	if err := job.Cancel(); err != nil {
		t.Fatalf("Cancel: %v", err)
	}
	if first.cancels != 1 {
		t.Fatalf("first job cancels=%d want 1", first.cancels)
	}
	if _, err := job.Wait(context.Background()); err != nil {
		t.Fatalf("Wait: %v", err)
	}
	if job.ID() != "one" {
		t.Fatalf("ID after fallback=%q want one", job.ID())
	}
	if err := job.Cancel(); err != nil {
		t.Fatalf("Cancel after fallback: %v", err)
	}
	if second.cancels != 1 {
		t.Fatalf("fallback job cancels=%d want 1", second.cancels)
	}
}

func TestServeJobLedgerFallbackBuildsPlanLazily(t *testing.T) {
	spec := ledgerRef2VSpec()
	spec.Plan = core.RenderPlan{OutPath: "out.mp4", Mode: "ref2v"} // serve-only plan shape
	serveB := &stubBackend{
		name: "serve",
		jobFn: func(engine.JobSpec) *stubJob {
			return &stubJob{waitErr: errors.New("cannot upgrade shared ledger gate")}
		},
	}
	oneshotB := &stubBackend{
		name:  "oneshot",
		jobFn: func(engine.JobSpec) *stubJob { return &stubJob{id: "one", res: engine.Result{OutPath: "out.mp4"}} },
	}
	buildCalls := 0
	r := New(Options{
		Serve:   func(string) (engine.Backend, error) { return serveB, nil },
		Oneshot: func() engine.Backend { return oneshotB },
		BuildOneshotPlan: func(s engine.JobSpec) (core.RenderPlan, error) {
			buildCalls++
			return core.RenderPlan{Exe: "tela.exe", Args: []string{"render", "--ref", s.Request.Images[0]}, OutPath: s.Plan.OutPath}, nil
		},
	})
	defer r.Close()

	// Normal serve submit must NOT build a one-shot plan upfront.
	job, err := r.Submit(context.Background(), spec)
	if err != nil {
		t.Fatalf("Submit: %v", err)
	}
	if buildCalls != 0 {
		t.Fatalf("BuildOneshotPlan must be lazy (calls=%d)", buildCalls)
	}
	res, err := job.Wait(context.Background())
	if err != nil {
		t.Fatalf("Wait: %v", err)
	}
	if res.OutPath != "out.mp4" || buildCalls != 1 {
		t.Fatalf("res=%+v buildCalls=%d want out.mp4 and 1", res, buildCalls)
	}
	if len(oneshotB.lastSpec.Plan.Args) != 3 || oneshotB.lastSpec.Plan.Exe != "tela.exe" {
		t.Fatalf("oneshot got incomplete plan: %+v", oneshotB.lastSpec.Plan)
	}

	// Second submit routes straight to one-shot and reuses the lazy builder.
	if _, err := r.Submit(context.Background(), spec); err != nil {
		t.Fatalf("second Submit: %v", err)
	}
	if buildCalls != 2 {
		t.Fatalf("second fallback should also build plan (calls=%d)", buildCalls)
	}
}

func TestServeJobLedgerFallbackWithoutPlanBuilderFailsClearly(t *testing.T) {
	spec := ledgerRef2VSpec()
	spec.Plan = core.RenderPlan{OutPath: "out.mp4", Mode: "ref2v"}
	serveB := &stubBackend{
		name: "serve",
		jobFn: func(engine.JobSpec) *stubJob {
			return &stubJob{waitErr: errors.New("cannot upgrade shared ledger gate")}
		},
	}
	oneshotB := &stubBackend{name: "oneshot", jobFn: func(engine.JobSpec) *stubJob { return &stubJob{} }}
	sessions := 0
	r := newLedgerTestRouter(t, serveB, oneshotB, &sessions)
	defer r.Close()

	job, err := r.Submit(context.Background(), spec)
	if err != nil {
		t.Fatalf("Submit: %v", err)
	}
	_, err = job.Wait(context.Background())
	if err == nil || !strings.Contains(err.Error(), "BuildOneshotPlan") {
		t.Fatalf("expected clear missing-plan-builder error, got %v", err)
	}
	if oneshotB.submits != 0 {
		t.Fatalf("oneshot must not receive an empty plan (submits=%d)", oneshotB.submits)
	}
}
