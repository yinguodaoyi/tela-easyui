package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"telah3/internal/core"
	"telah3/internal/engine"
	"telah3/internal/engine/oneshot"
	"telah3/internal/engine/router"
)

// TestSmokeUIPlanGenerateSpeech is an opt-in real render smoke. It simulates a
// user selecting the Ref2V page, choosing the recommended 4-step LoRA, setting
// Audio=Generate, and entering dialogue with (S1) + <d>...</d>, then verifies
// that buildPlan/routing produce a oneshot job that actually renders a file.
//
// Run alone with a free GPU:
//
//	TELA_SMOKE_AUDIO=1 go test -run TestSmokeUIPlanGenerateSpeech -count=1 -v .
func TestSmokeUIPlanGenerateSpeech(t *testing.T) {
	if os.Getenv("TELA_SMOKE_AUDIO") != "1" {
		t.Skip("set TELA_SMOKE_AUDIO=1 to run the real generate-speech smoke test")
	}

	exe := `D:\tela\bin\tela.exe`
	modelsDir := `D:\Comfy-Desktop\ComfyUI-Shared\models`
	if _, err := os.Stat(exe); err != nil {
		t.Skipf("tela exe missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(modelsDir, "diffusion_models", checkpointRef2VA)); err != nil {
		t.Skipf("checkpoint missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(modelsDir, "loras", lora4Step)); err != nil {
		t.Skipf("lora missing: %v", err)
	}

	outDir := `D:\tela\outputs`
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatal(err)
	}
	outPath := filepath.Join(outDir, "_agent_smoke_generate.mp4")
	_ = os.Remove(outPath)

	settings := core.DefaultSettings()
	settings.WorkDir = `D:\tela`
	settings.ComfyModelsDir = modelsDir
	settings.OutputDir = outDir
	settings.TelaExe = exe

	in := planInput{
		mode:        modeRef,
		prompt:      "A young woman sitting at a desk, static camera, soft window light. (S1) speaks clearly and naturally: <d>[Chinese] 大家好，这是语音生成冒烟测试。</d>",
		size:        "640x384",
		orientation: "auto",
		vram:        "auto",
		frames:      22,
		seed:        1,
		audioMode:   core.AudioModeGenerate,
		prefix:      "_agent_smoke_generate",
		outPath:     outPath,
		lora: loraOption{
			File:    lora4Step,
			Steps:   4,
			Shift:   "12/3",
			Sampler: "euler",
			Weight:  ":1.0",
		},
	}

	plan, err := buildPlan(settings, in)
	if err != nil {
		t.Fatalf("buildPlan: %v", err)
	}
	t.Logf("plan: %s", plan.Display)
	if !hasPlanArg(plan.Args, "--audio", core.AudioModeGenerate) {
		t.Fatalf("audio mode not propagated: %s", plan.Display)
	}
	if !hasPlanLoraArg(plan.Args, lora4Step) {
		t.Fatalf("lora not propagated: %s", plan.Display)
	}

	req := engine.Request{
		Kind:      engine.TaskKindRef2V,
		Prompt:    in.prompt,
		Size:      in.size,
		Frames:    in.frames,
		Seed:      in.seed,
		AudioMode: in.audioMode,
		LoraFile:  in.lora.File,
	}
	decision := router.Route(engine.TaskKindRef2V, req)
	if decision.UseServe {
		t.Fatalf("generate-speech with LoRA should route to oneshot: %+v", decision)
	}

	var logsMu sync.Mutex
	var logs []string
	backend := oneshot.New(oneshot.Options{
		WorkDir: settings.WorkDir,
		Env:     settings.Env(),
		OnLine: func(line string) {
			logsMu.Lock()
			logs = append(logs, line)
			if len(logs) > 200 {
				logs = logs[len(logs)-200:]
			}
			logsMu.Unlock()
		},
	})
	dumpLogs := func() string {
		logsMu.Lock()
		defer logsMu.Unlock()
		return strings.Join(logs, "\n")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()
	job, err := backend.Submit(ctx, engine.JobSpec{Plan: *plan, Request: req})
	if err != nil {
		t.Fatalf("submit: %v", err)
	}
	if _, err := job.Wait(ctx); err != nil {
		t.Fatalf("wait: %v\nlogs:\n%s", err, dumpLogs())
	}
	st, err := os.Stat(outPath)
	if err != nil || st.Size() == 0 {
		t.Fatalf("output missing/empty: %v size=%v\nlogs:\n%s", err, st, dumpLogs())
	}
	t.Logf("output=%s size=%d", outPath, st.Size())
}

// TestSmokeUIPlanVoiceRef simulates a user selecting VoiceRef, dropping an
// audio file as a timbre reference, and entering (S1) + <d>...</d> dialogue.
// It verifies buildPlan uses --ref <wav> + --audio generate, routing falls back
// to oneshot, and the real render succeeds.
//
// Run alone with a free GPU:
//
//	TELA_SMOKE_VOICEREF=1 go test -run TestSmokeUIPlanVoiceRef -count=1 -v .
func TestSmokeUIPlanVoiceRef(t *testing.T) {
	if os.Getenv("TELA_SMOKE_VOICEREF") != "1" {
		t.Skip("set TELA_SMOKE_VOICEREF=1 to run the real voiceRef smoke test")
	}

	exe := `D:\tela\bin\tela.exe`
	modelsDir := `D:\Comfy-Desktop\ComfyUI-Shared\models`
	voiceRef := `D:\tela\outputs\_agent_smoke_voice_ref.wav`
	for _, p := range []string{exe, voiceRef, filepath.Join(modelsDir, "diffusion_models", checkpointRef2VA), filepath.Join(modelsDir, "loras", lora4Step)} {
		if _, err := os.Stat(p); err != nil {
			t.Skipf("required file missing: %s: %v", p, err)
		}
	}

	outDir := `D:\tela\outputs`
	outPath := filepath.Join(outDir, "_agent_smoke_voiceref.mp4")
	_ = os.Remove(outPath)

	settings := core.DefaultSettings()
	settings.WorkDir = `D:\tela`
	settings.ComfyModelsDir = modelsDir
	settings.OutputDir = outDir
	settings.TelaExe = exe

	in := planInput{
		mode:        modeRef,
		prompt:      "A young woman sitting at a desk, static camera, soft window light. (S1) uses the voice timbre of <Audio 1> and speaks naturally: <d>[Chinese] 你好，这是音色参考冒烟测试，今天的会议现在开始。</d>",
		size:        "640x384",
		orientation: "auto",
		vram:        "auto",
		frames:      22,
		seed:        1,
		audioMode:   core.AudioModeVoiceRef,
		audios:      []string{voiceRef},
		prefix:      "_agent_smoke_voiceref",
		outPath:     outPath,
		lora: loraOption{
			File:    lora4Step,
			Steps:   4,
			Shift:   "12/3",
			Sampler: "euler",
			Weight:  ":1.0",
		},
	}

	plan, err := buildPlan(settings, in)
	if err != nil {
		t.Fatalf("buildPlan: %v", err)
	}
	t.Logf("plan: %s", plan.Display)
	if !hasPlanArg(plan.Args, "--audio", core.AudioModeGenerate) {
		t.Fatalf("voiceRef must send --audio generate: %s", plan.Display)
	}
	if !hasPlanArg(plan.Args, "--ref", voiceRef) {
		t.Fatalf("voiceRef must send audio as --ref: %s", plan.Display)
	}
	if hasPlanArg(plan.Args, "--audio", voiceRef) {
		t.Fatalf("voiceRef must not send audio as --audio track: %s", plan.Display)
	}

	req := engine.Request{
		Kind:      engine.TaskKindRef2V,
		Prompt:    in.prompt,
		Images:    in.images,
		Videos:    in.videos,
		Audios:    in.audios,
		Size:      in.size,
		Frames:    in.frames,
		Seed:      in.seed,
		AudioMode: in.audioMode,
		LoraFile:  in.lora.File,
	}
	decision := router.Route(engine.TaskKindRef2V, req)
	if decision.UseServe {
		t.Fatalf("voiceRef with audio ref should route to oneshot: %+v", decision)
	}

	var logsMu sync.Mutex
	var logs []string
	backend := oneshot.New(oneshot.Options{
		WorkDir: settings.WorkDir,
		Env:     settings.Env(),
		OnLine: func(line string) {
			logsMu.Lock()
			logs = append(logs, line)
			if len(logs) > 200 {
				logs = logs[len(logs)-200:]
			}
			logsMu.Unlock()
		},
	})
	dumpLogs := func() string {
		logsMu.Lock()
		defer logsMu.Unlock()
		return strings.Join(logs, "\n")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()
	job, err := backend.Submit(ctx, engine.JobSpec{Plan: *plan, Request: req})
	if err != nil {
		t.Fatalf("submit: %v", err)
	}
	if _, err := job.Wait(ctx); err != nil {
		t.Fatalf("wait: %v\nlogs:\n%s", err, dumpLogs())
	}
	st, err := os.Stat(outPath)
	if err != nil || st.Size() == 0 {
		t.Fatalf("output missing/empty: %v size=%v\nlogs:\n%s", err, st, dumpLogs())
	}
	t.Logf("output=%s size=%d", outPath, st.Size())
}

// TestSmokeUIPlanFirstFrame simulates the FL2V page with a first-frame image.
// It verifies buildPlan includes --first-frame, routing falls back to oneshot,
// and the real render succeeds.
//
// Run alone with a free GPU:
//
//	TELA_SMOKE_FIRSTFRAME=1 go test -run TestSmokeUIPlanFirstFrame -count=1 -v .
func TestSmokeUIPlanFirstFrame(t *testing.T) {
	if os.Getenv("TELA_SMOKE_FIRSTFRAME") != "1" {
		t.Skip("set TELA_SMOKE_FIRSTFRAME=1 to run the real first-frame smoke test")
	}

	exe := `D:\tela\bin\tela.exe`
	modelsDir := `D:\Comfy-Desktop\ComfyUI-Shared\models`
	firstFrame := `D:\tela\outputs\_agent_smoke_first.png`
	for _, p := range []string{exe, firstFrame, filepath.Join(modelsDir, "diffusion_models", checkpointFL2VA), filepath.Join(modelsDir, "loras", lora8Step)} {
		if _, err := os.Stat(p); err != nil {
			t.Skipf("required file missing: %s: %v", p, err)
		}
	}

	outDir := `D:\tela\outputs`
	outPath := filepath.Join(outDir, "_agent_smoke_firstframe.mp4")
	_ = os.Remove(outPath)

	settings := core.DefaultSettings()
	settings.WorkDir = `D:\tela`
	settings.ComfyModelsDir = modelsDir
	settings.OutputDir = outDir
	settings.TelaExe = exe

	in := planInput{
		mode:        modeFL,
		prompt:      "A red apple on a wooden table, slow push in, soft window light.",
		size:        "640x384",
		orientation: "auto",
		vram:        "auto",
		frames:      22,
		seed:        1,
		audioMode:   core.AudioModeNone,
		firstFrame:  firstFrame,
		prefix:      "_agent_smoke_firstframe",
		outPath:     outPath,
		lora: loraOption{
			File:    lora8Step,
			Steps:   8,
			Shift:   "6/3",
			Knots:   knots8Step,
			Sampler: "euler",
			Weight:  ":1.0",
		},
	}

	plan, err := buildPlan(settings, in)
	if err != nil {
		t.Fatalf("buildPlan: %v", err)
	}
	t.Logf("plan: %s", plan.Display)
	if !hasPlanArg(plan.Args, "--first-frame", firstFrame) {
		t.Fatalf("first frame not propagated: %s", plan.Display)
	}

	req := engine.Request{
		Kind:       engine.TaskKindFL2VA,
		Prompt:     in.prompt,
		FirstFrame: in.firstFrame,
		Size:       in.size,
		Frames:     in.frames,
		Seed:       in.seed,
		AudioMode:  in.audioMode,
		LoraFile:   in.lora.File,
	}
	decision := router.Route(engine.TaskKindFL2VA, req)
	if decision.UseServe {
		t.Fatalf("first-frame task should route to oneshot: %+v", decision)
	}

	runOneshotSmoke(t, settings, *plan, req, outPath, nil)
}

// TestSmokeUIPlanUpscale simulates the upscale page with a short generated
// video and relayvsr-x2, verifying buildPlan/routing/oneshot all work together.
//
// Run alone with a free GPU:
//
//	TELA_SMOKE_UPSCALE=1 go test -run TestSmokeUIPlanUpscale -count=1 -v .
func TestSmokeUIPlanUpscale(t *testing.T) {
	if os.Getenv("TELA_SMOKE_UPSCALE") != "1" {
		t.Skip("set TELA_SMOKE_UPSCALE=1 to run the real upscale smoke test")
	}

	exe := `D:\tela\bin\tela.exe`
	modelsDir := `D:\Comfy-Desktop\ComfyUI-Shared\models`
	input := `D:\tela\outputs\_agent_test_t2v_none.mp4`
	for _, p := range []string{exe, input, filepath.Join(modelsDir, "diffusion_models", checkpointFL2VA)} {
		if _, err := os.Stat(p); err != nil {
			t.Skipf("required file missing: %s: %v", p, err)
		}
	}

	outDir := `D:\tela\outputs`
	outPath := filepath.Join(outDir, "_agent_smoke_upscale.mp4")
	_ = os.Remove(outPath)

	settings := core.DefaultSettings()
	settings.WorkDir = `D:\tela`
	settings.ComfyModelsDir = modelsDir
	settings.OutputDir = outDir
	settings.TelaExe = exe

	in := planInput{
		mode:        modeUpscale,
		upscaleMode: "relayvsr-x2",
		videoPath:   input,
		prefix:      "_agent_smoke_upscale",
		outPath:     outPath,
	}

	plan, err := buildUpscalePlan(settings, in)
	if err != nil {
		t.Fatalf("buildUpscalePlan: %v", err)
	}
	t.Logf("plan: %s", plan.Display)
	if !strings.Contains(plan.Display, "--upscaler") {
		t.Fatalf("upscaler flag missing: %s", plan.Display)
	}

	req := engine.Request{
		Kind:        engine.TaskKindUpscale,
		UpscaleMode: in.upscaleMode,
		VideoPath:   in.videoPath,
	}
	decision := router.Route(engine.TaskKindUpscale, req)
	if decision.UseServe {
		t.Fatalf("upscale must route to oneshot: %+v", decision)
	}

	// Upscale writes a temp render and then normalizes it to 24 fps in the UI
	// path. Exercise that exact post-processing here before checking output.
	a := &App{cfg: Config{Settings: settings}, logCh: make(chan logEvent, 64)}
	runOneshotSmoke(t, settings, *plan, req, outPath, func() error {
		return a.convertUpscaleFPS(plan)
	})
}

func runOneshotSmoke(t *testing.T, settings core.Settings, plan core.RenderPlan, req engine.Request, outPath string, post func() error) {
	t.Helper()
	var logsMu sync.Mutex
	var logs []string
	backend := oneshot.New(oneshot.Options{
		WorkDir: settings.WorkDir,
		Env:     settings.Env(),
		OnLine: func(line string) {
			logsMu.Lock()
			logs = append(logs, line)
			if len(logs) > 200 {
				logs = logs[len(logs)-200:]
			}
			logsMu.Unlock()
		},
	})
	dumpLogs := func() string {
		logsMu.Lock()
		defer logsMu.Unlock()
		return strings.Join(logs, "\n")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()
	job, err := backend.Submit(ctx, engine.JobSpec{Plan: plan, Request: req})
	if err != nil {
		t.Fatalf("submit: %v", err)
	}
	if _, err := job.Wait(ctx); err != nil {
		t.Fatalf("wait: %v\nlogs:\n%s", err, dumpLogs())
	}
	if post != nil {
		if err := post(); err != nil {
			t.Fatalf("post-process: %v\nlogs:\n%s", err, dumpLogs())
		}
	}
	st, err := os.Stat(outPath)
	if err != nil || st.Size() == 0 {
		t.Fatalf("output missing/empty: %v size=%v\nlogs:\n%s", err, st, dumpLogs())
	}
	t.Logf("output=%s size=%d", outPath, st.Size())
}

func hasPlanArg(args []string, key, value string) bool {
	for i := 0; i+1 < len(args); i++ {
		if args[i] == key && strings.HasPrefix(args[i+1], value) {
			return true
		}
	}
	return false
}

// hasPlanLoraArg matches either a canonical LoRA filename or a resolved
// absolute path (with optional :weight suffix) passed to --lora.
func hasPlanLoraArg(args []string, name string) bool {
	for i := 0; i+1 < len(args); i++ {
		if args[i] != "--lora" {
			continue
		}
		v := args[i+1]
		// Strip only a trailing :weight suffix, never the drive letter colon.
		if idx := strings.LastIndex(v, ":"); idx > 1 {
			v = v[:idx]
		}
		if filepath.Base(v) == name {
			return true
		}
	}
	return false
}
