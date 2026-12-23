package router

import (
	"context"
	"testing"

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
	if _, err := r.Submit(context.Background(), engine.JobSpec{Request: engine.Request{Kind: engine.TaskKindUpscale, UpscaleMode: "relayvsr-x2", VideoPath: "in.mp4"}}); err != nil {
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
		if _, err := r.Submit(context.Background(), engine.JobSpec{Request: engine.Request{Kind: engine.TaskKindUpscale, UpscaleMode: "relayvsr-x2", VideoPath: "in.mp4"}}); err != nil {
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
