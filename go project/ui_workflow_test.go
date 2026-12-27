package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"telah3/internal/core"
	"telah3/internal/engine"
	"telah3/internal/engine/router"
	"telah3/internal/engine/serve"
)

// These tests simulate what the four workflow pages put into a queue task and
// then check the resulting request/plan/route without starting tela or the GUI.

func uiWriteFile(t *testing.T, root, rel string) string {
	t.Helper()
	p := filepath.Join(root, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte("stub"), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func uiWorkflowSettings(t *testing.T) core.Settings {
	t.Helper()
	root := t.TempDir()
	uiWriteFile(t, root, filepath.Join("bin", "tela.exe"))
	for _, name := range []string{checkpointFL2VA, checkpointRef2VA} {
		uiWriteFile(t, root, filepath.Join("models", "diffusion_models", name))
		uiWriteFile(t, root, filepath.Join("comfy-models", "diffusion_models", name))
	}
	for _, name := range []string{lora8Step, lora4Step} {
		uiWriteFile(t, root, filepath.Join("models", "loras", name))
	}
	uiWriteFile(t, root, filepath.Join("models", "diffusion_models", relayVSRX2))
	uiWriteFile(t, root, filepath.Join("models", "vae", relayVAEX2))
	uiWriteFile(t, root, filepath.Join("models", "text_encoders", core.Int4Encoder))
	uiWriteFile(t, root, filepath.Join("models", "vae", core.VideoVAE))
	uiWriteFile(t, root, filepath.Join("models", "vae", core.AudioVAE))
	uiWriteFile(t, root, filepath.Join("assets", "qwen2-tokenizer", "vocab.json"))

	s := core.DefaultSettings()
	s.WorkDir = root
	s.ComfyModelsDir = filepath.Join(root, "comfy-models")
	s.OutputDir = filepath.Join(root, "outputs")
	s.TelaExe = filepath.Join(root, "bin", "tela.exe")
	if err := os.MkdirAll(s.OutputDir, 0o755); err != nil {
		t.Fatal(err)
	}
	return s
}

func uiWorkflowApp(t *testing.T) (*App, core.Settings) {
	t.Helper()
	s := uiWorkflowSettings(t)
	return &App{cfg: Config{Settings: s}}, s
}

func uiWorkflowTask(mode string, s core.Settings, id string) core.TaskRecord {
	ext := ".mp4"
	if mode == modeImg {
		ext = ".png"
	}
	return core.TaskRecord{
		ID:     id,
		Mode:   mode,
		Status: core.TaskStatusPending,
		Params: core.TaskParams{
			Size:        "640x384",
			Orientation: "auto",
			Vram:        "auto",
			Frames:      "22",
			Seed:        1,
			AudioMode:   core.AudioModeNone,
		},
		Output: core.TaskOutput{
			Dir:     s.OutputDir,
			Prefix:  id,
			BaseNum: 1,
			Version: 1,
			Ext:     ext,
			Path:    filepath.Join(s.OutputDir, id+ext),
		},
	}
}

func TestSimulatedUIImageWorkflow(t *testing.T) {
	a, s := uiWorkflowApp(t)
	task := uiWorkflowTask(modeImg, s, "image-task")
	task.Prompt = "a red apple on a wooden table"

	spec, err := a.buildQueueSpec(task)
	if err != nil {
		t.Fatalf("buildQueueSpec: %v", err)
	}
	decision := router.Route(spec.Request.Kind, spec.Request)
	if !decision.UseServe {
		t.Fatalf("plain image should route to serve: %+v", decision)
	}
	wantKey := router.SessionKey{Kind: router.SessionImage, Checkpoint: router.CheckpointFL2VA}
	if decision.Key != wantKey {
		t.Fatalf("key=%v want %v", decision.Key, wantKey)
	}
	if spec.Request.Kind != engine.TaskKindImage || spec.Request.Prompt != task.Prompt || spec.Request.Size != "640x384" || spec.Request.Seed != 1 {
		t.Fatalf("request=%+v", spec.Request)
	}

	// Serve API params built from the UI request.
	got := make(chan serve.ImageGenerationRequest, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req serve.ImageGenerationRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		got <- req
		_ = json.NewEncoder(w).Encode(serve.ImageGenerationResponse{})
	}))
	defer srv.Close()
	_, err = serve.NewClient(srv.URL).CreateImage(context.Background(), serve.ImageGenerationRequest{
		Model:          decision.Key.Checkpoint,
		Prompt:         spec.Request.Prompt,
		Size:           spec.Request.Size,
		Seed:           spec.Request.Seed,
		ResponseFormat: "b64_json",
	})
	if err != nil {
		t.Fatalf("create image: %v", err)
	}
	imgReq := <-got
	if imgReq.Model != router.CheckpointFL2VA || imgReq.Prompt != task.Prompt || imgReq.Size != "640x384" || imgReq.Seed != 1 || imgReq.ResponseFormat != "b64_json" {
		t.Fatalf("image API request=%+v", imgReq)
	}
}

func TestSimulatedUIRef2VWorkflowUsesServe(t *testing.T) {
	a, s := uiWorkflowApp(t)
	ref := uiWriteFile(t, s.WorkDir, filepath.Join("refs", "person.png"))
	track := uiWriteFile(t, s.WorkDir, filepath.Join("refs", "dubbing.wav"))
	task := uiWorkflowTask(modeRef, s, "ref-task")
	task.Prompt = "A woman at a desk. (S1) says: <d>[Chinese] 你好。</d>"
	task.Params.AudioMode = core.AudioModeTrack
	task.Params.RefLora = lora4Step
	task.Inputs.Images = []string{ref}
	task.Inputs.Audios = []string{track}

	spec, err := a.buildQueueSpec(task)
	if err != nil {
		t.Fatalf("buildQueueSpec: %v", err)
	}
	d := router.Route(spec.Request.Kind, spec.Request)
	if !d.UseServe {
		t.Fatalf("track audio with ref/LoRA must route to serve: %s", d.Reason)
	}
	wantKey := router.SessionKey{
		Kind: router.SessionVideo, Checkpoint: router.CheckpointRef2V,
		LoraFile: lora4Step, LoraWeight: ":1.0", LoraSampler: "euler", LoraShift: "12/3", LoraSteps: 4,
	}
	if d.Key != wantKey {
		t.Fatalf("key=%+v want %+v", d.Key, wantKey)
	}
	if spec.Request.AudioMode != core.AudioModeTrack || len(spec.Request.Images) != 1 || spec.Request.Images[0] != ref {
		t.Fatalf("request=%+v", spec.Request)
	}
	if len(spec.Request.Audios) != 1 || spec.Request.Audios[0] != track {
		t.Fatalf("track audio missing from request: %+v", spec.Request.Audios)
	}
	if spec.Request.LoraFile != lora4Step || spec.Request.LoraShift != "12/3" || spec.Request.LoraSteps != 4 {
		t.Fatalf("lora schedule missing from request: %+v", spec.Request)
	}
	if len(spec.Plan.Args) != 0 {
		t.Fatalf("serve task should not carry a oneshot render plan: %s", spec.Plan.Display)
	}
}

func TestSimulatedUIFL2VWorkflowUsesServe(t *testing.T) {
	a, s := uiWorkflowApp(t)
	first := uiWriteFile(t, s.WorkDir, filepath.Join("refs", "first.png"))
	last := uiWriteFile(t, s.WorkDir, filepath.Join("refs", "last.png"))
	task := uiWorkflowTask(modeFL, s, "fl-task")
	task.Prompt = "A red apple on a wooden table, slow push in."
	task.Params.FLLora = lora8Step
	task.Inputs.FirstFrame = first
	task.Inputs.LastFrame = last

	spec, err := a.buildQueueSpec(task)
	if err != nil {
		t.Fatalf("buildQueueSpec: %v", err)
	}
	d := router.Route(spec.Request.Kind, spec.Request)
	if !d.UseServe {
		t.Fatalf("first/last frame with LoRA must route to serve: %s", d.Reason)
	}
	wantKey := router.SessionKey{
		Kind: router.SessionVideo, Checkpoint: router.CheckpointFL2VA,
		LoraFile: lora8Step, LoraWeight: ":1.0", LoraSampler: "euler", LoraShift: "6/3",
		LoraKnots: knots8Step, LoraSteps: 8,
	}
	if d.Key != wantKey {
		t.Fatalf("key=%+v want %+v", d.Key, wantKey)
	}
	if spec.Request.FirstFrame != first || spec.Request.LastFrame != last {
		t.Fatalf("frame inputs missing from request: %+v", spec.Request)
	}
	if spec.Request.LoraFile != lora8Step || spec.Request.LoraShift != "6/3" || spec.Request.LoraKnots != knots8Step {
		t.Fatalf("lora schedule missing from request: %+v", spec.Request)
	}
	if len(spec.Plan.Args) != 0 {
		t.Fatalf("serve task should not carry a oneshot render plan: %s", spec.Plan.Display)
	}
}

func TestSimulatedUIUpscaleWorkflow(t *testing.T) {
	// buildUpscalePlan only needs a non-empty ffmpeg path for this check.
	ffmpegOnce.Do(func() {})
	ffmpegBin = "ffmpeg"

	a, s := uiWorkflowApp(t)
	src := uiWriteFile(t, s.WorkDir, filepath.Join("inputs", "source.mp4"))
	task := uiWorkflowTask(modeUpscale, s, "upscale-task")
	task.Params.UpscaleMode = "relayvsr-x2"
	task.Inputs.UpscaleInput = src

	spec, err := a.buildQueueSpec(task)
	if err != nil {
		t.Fatalf("buildQueueSpec: %v", err)
	}
	if router.Route(spec.Request.Kind, spec.Request).UseServe {
		t.Fatal("upscale must route to oneshot")
	}
	if !hasPlanArg(spec.Plan.Args, "--upscaler", "") {
		t.Fatalf("upscaler flag missing: %s", spec.Plan.Display)
	}
	if spec.Plan.OutPath != task.Output.Path || spec.Plan.TempOutPath == "" {
		t.Fatalf("plan out=%q temp=%q want out=%q and a temp render", spec.Plan.OutPath, spec.Plan.TempOutPath, task.Output.Path)
	}
}

func TestQueueRebuildPreservesAudioModeAndRoutesServe(t *testing.T) {
	a, s := uiWorkflowApp(t)
	task := uiWorkflowTask(modeRef, s, "speech-task")
	task.Prompt = "A woman at a desk. (S1) says: <d>[Chinese] 你好，世界。</d>"
	task.Params.AudioMode = core.AudioModeGenerate

	spec, err := a.buildQueueSpec(task)
	if err != nil {
		t.Fatalf("buildQueueSpec: %v", err)
	}
	if spec.Request.AudioMode != core.AudioModeGenerate {
		t.Fatalf("audio mode lost during queue rebuild: %q", spec.Request.AudioMode)
	}
	d := router.Route(spec.Request.Kind, spec.Request)
	if !d.UseServe {
		t.Fatalf("generate speech now routes to serve after audio smoke proof: %s", d.Reason)
	}
	// Serve tasks carry only the output path in Plan; the audio mode travels in
	// Request and is mapped to serve `options` by buildVideoMultipart.
	if len(spec.Plan.Args) != 0 {
		t.Fatalf("serve task should not carry a oneshot render plan: %s", spec.Plan.Display)
	}
}

func TestQueueRebuildFallbackKeepsTrackAudioInOneshotPlan(t *testing.T) {
	a, s := uiWorkflowApp(t)
	task := uiWorkflowTask(modeRef, s, "fallback-track-task")
	task.Prompt = "A woman at a desk. (S1) says: <d>[Chinese] 你好，世界。</d>"
	task.Params.AudioMode = core.AudioModeTrack
	task.Params.RefLora = lora4Step
	// Track mode without an uploaded audio file is still refused by serve, so
	// the conservative router must rebuild a full one-shot plan.

	spec, err := a.buildQueueSpec(task)
	if err != nil {
		t.Fatalf("buildQueueSpec: %v", err)
	}
	if spec.Request.AudioMode != core.AudioModeTrack {
		t.Fatalf("track mode lost during queue rebuild: %q", spec.Request.AudioMode)
	}
	if router.Route(spec.Request.Kind, spec.Request).UseServe {
		t.Fatal("track mode without an audio file must fall back to oneshot")
	}
	// One-shot treats a missing dubbing file as speech generation.
	if !hasPlanArg(spec.Plan.Args, "--audio", core.AudioModeGenerate) {
		t.Fatalf("track fallback lost audio mode: %s", spec.Plan.Display)
	}
}

func TestQueueRebuildImageWithLoraFallsBack(t *testing.T) {
	a, s := uiWorkflowApp(t)
	task := uiWorkflowTask(modeImg, s, "image-lora-task")
	task.Prompt = "a red apple on a wooden table"
	task.Params.RefLora = lora8Step

	spec, err := a.buildQueueSpec(task)
	if err != nil {
		t.Fatalf("buildQueueSpec: %v", err)
	}
	if router.Route(spec.Request.Kind, spec.Request).UseServe {
		t.Fatal("image+LoRA is not proven via serve and must stay one-shot")
	}
	if !hasPlanLoraArg(spec.Plan.Args, lora8Step) {
		t.Fatalf("lora missing from one-shot fallback plan: %s", spec.Plan.Display)
	}
	if len(spec.Plan.Args) == 0 {
		t.Fatal("fallback task must carry a full render plan")
	}
}

func TestQueueServeSpecBuildsOneshotFallbackPlanOnDemand(t *testing.T) {
	a, s := uiWorkflowApp(t)
	ref := uiWriteFile(t, s.WorkDir, filepath.Join("refs", "person.png"))
	task := uiWorkflowTask(modeRef, s, "serve-ledger-fallback")
	task.Prompt = "<S1> is the subject in <Picture 1>."
	task.Params.RefLora = lora4Step
	task.Inputs.Images = []string{ref}

	spec, err := a.buildQueueSpec(task)
	if err != nil {
		t.Fatalf("buildQueueSpec: %v", err)
	}
	if !router.Route(spec.Request.Kind, spec.Request).UseServe || len(spec.Plan.Args) != 0 {
		t.Fatalf("expected serve-routed spec with bare Plan: %+v", spec.Plan)
	}

	// Only when the router needs one-shot fallback is the full render plan built.
	plan, err := a.buildOneshotPlanFromRequest(spec)
	if err != nil {
		t.Fatalf("buildOneshotPlanFromRequest: %v", err)
	}
	if plan.Exe == "" || len(plan.Args) == 0 || plan.Args[0] != "render" {
		t.Fatalf("incomplete fallback plan: %+v", plan)
	}
	if plan.OutPath != spec.Plan.OutPath {
		t.Fatalf("OutPath=%q want %q", plan.OutPath, spec.Plan.OutPath)
	}
	if !hasPlanArg(plan.Args, "--ref", ref) || !hasPlanLoraArg(plan.Args, lora4Step) || !hasPlanArg(plan.Args, "--shift", "12/3") {
		t.Fatalf("fallback plan lost refs/lora schedule: %s", plan.Display)
	}
}

func TestSimulatedUIServeVideoParams(t *testing.T) {
	a, s := uiWorkflowApp(t)
	task := uiWorkflowTask(modeFL, s, "serve-video-task")
	task.Prompt = "a small red cube slowly rotating on a white table"

	spec, err := a.buildQueueSpec(task)
	if err != nil {
		t.Fatalf("buildQueueSpec: %v", err)
	}
	decision := router.Route(spec.Request.Kind, spec.Request)
	if !decision.UseServe || decision.Key.Kind != router.SessionVideo {
		t.Fatalf("plain text-to-video should route to serve: %+v", decision)
	}

	got := make(chan serve.VideoCreateRequest, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req serve.VideoCreateRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		got <- req
		_ = json.NewEncoder(w).Encode(serve.VideoJob{ID: "job1", Status: "queued"})
	}))
	defer srv.Close()
	_, err = serve.NewClient(srv.URL).CreateVideo(context.Background(), serve.VideoCreateRequest{
		Model:  decision.Key.Checkpoint,
		Prompt: spec.Request.Prompt,
		Size:   spec.Request.Size,
		Frames: spec.Request.Frames,
		Seed:   spec.Request.Seed,
	})
	if err != nil {
		t.Fatalf("create video: %v", err)
	}
	vidReq := <-got
	if vidReq.Model != router.CheckpointFL2VA || vidReq.Prompt != task.Prompt || vidReq.Size != "640x384" || vidReq.Frames != 22 || vidReq.Seed != 1 {
		t.Fatalf("video API request=%+v", vidReq)
	}
}
