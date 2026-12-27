package main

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
	"telah3/internal/engine/oneshot"
	"telah3/internal/engine/router"
	"telah3/internal/engine/serve"
	"telah3/internal/queue"
)

// TestSmokeQueueUpscale runs one real task through the queue scheduler:
// Add -> Start -> BuildSpec -> router -> oneshot -> Finalize (24 fps) ->
// succeeded. It is opt-in because it uses the local GPU. Run it alone.
//
//	TELA_SMOKE_QUEUE=1 go test -run TestSmokeQueueUpscale -count=1 -v .
func TestSmokeQueueUpscale(t *testing.T) {
	if os.Getenv("TELA_SMOKE_QUEUE") != "1" {
		t.Skip("set TELA_SMOKE_QUEUE=1 to run the real queue upscale smoke test")
	}

	exe := `D:\tela\bin\tela.exe`
	modelsDir := `D:\Comfy-Desktop\ComfyUI-Shared\models`
	input := `D:\tela\outputs\_agent_test_t2v_none.mp4`

	settings := core.DefaultSettings()
	settings.WorkDir = `D:\tela`
	settings.ComfyModelsDir = modelsDir
	settings.OutputDir = `D:\tela\outputs`
	settings.TelaExe = exe

	model := core.FindUpscalerModel(settings, "diffusion_models", relayVSRX2)
	vae := core.FindUpscalerModel(settings, "vae", relayVAEX2)
	for _, p := range []string{exe, input, model, vae} {
		if strings.TrimSpace(p) == "" {
			t.Skipf("upscale model missing: relayvsr-x2")
		}
		if _, err := os.Stat(p); err != nil {
			t.Skipf("required file missing: %s: %v", p, err)
		}
	}
	if findFFmpeg() == "" {
		t.Skip("ffmpeg not found; queue upscale needs 24 fps normalization")
	}

	outDir := `D:\tela\outputs`
	outPath := filepath.Join(outDir, "_agent_smoke_queue_upscale.mp4")
	_ = os.Remove(outPath)
	if stale, _ := filepath.Glob(filepath.Join(outDir, "_agent_smoke_queue_upscale-tela-*.mp4")); len(stale) > 0 {
		for _, p := range stale {
			_ = os.Remove(p)
		}
	}

	a := &App{cfg: Config{Settings: settings}, logCh: make(chan logEvent, 256)}

	var logsMu sync.Mutex
	var logs []string
	addLog := func(line string) {
		logsMu.Lock()
		logs = append(logs, line)
		if len(logs) > 200 {
			logs = logs[len(logs)-200:]
		}
		logsMu.Unlock()
	}
	dumpLogs := func() string {
		logsMu.Lock()
		defer logsMu.Unlock()
		return strings.Join(logs, "\n")
	}

	svc, err := queue.New(queue.Options{
		Path: filepath.Join(t.TempDir(), "queue.json"),
		Backend: func(context.Context) (engine.Backend, error) {
			return router.New(router.Options{
				Serve: func(checkpoint string) (engine.Backend, error) {
					return serve.NewLocalBackend(serve.Options{
						Settings:   settings,
						Listen:     "127.0.0.1:8765",
						Checkpoint: checkpoint,
						OnLine:     func(line string) { addLog("[serve] " + line) },
					}), nil
				},
				Oneshot: func() engine.Backend {
					return oneshot.New(oneshot.Options{
						WorkDir: settings.WorkDir,
						Env:     settings.Env(),
						OnLine:  func(line string) { addLog("  " + line) },
					})
				},
				OnLog: func(line string) { addLog("[router] " + line) },
			}), nil
		},
		BuildSpec: a.buildQueueSpec,
		Finalize:  a.finalizeQueueResult,
		Now:       time.Now,
		OnLog:     func(line string) { addLog("[queue] " + line) },
	})
	if err != nil {
		t.Fatalf("queue.New: %v", err)
	}

	id, err := svc.Add(core.TaskRecord{
		Mode:  modeUpscale,
		Title: "smoke queue upscale",
		Params: core.TaskParams{
			UpscaleMode:  "relayvsr-x2",
			OutputPrefix: "_agent_smoke_queue_upscale",
		},
		Inputs: core.TaskInputs{UpscaleInput: input},
		Output: core.TaskOutput{
			Dir:     outDir,
			Prefix:  "_agent_smoke_queue_upscale",
			BaseNum: 1,
			Version: 1,
			Ext:     ".mp4",
			Path:    outPath,
		},
	})
	if err != nil {
		t.Fatalf("queue Add: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	defer cancel()
	if err := svc.Start(ctx); err != nil {
		t.Fatalf("queue Start: %v", err)
	}
	if err := svc.WaitIdle(ctx); err != nil {
		t.Fatalf("queue WaitIdle: %v\nlogs:\n%s", err, dumpLogs())
	}
	defer func() { _ = svc.Shutdown(context.Background()) }()

	q := svc.State()
	task := q.TaskByID(id)
	if task == nil || task.Status != core.TaskStatusSucceeded {
		t.Fatalf("task=%+v\nlogs:\n%s", task, dumpLogs())
	}
	if q.QueueState != core.QueueStateIdle || q.Server.Listen != "" || q.Server.PID != 0 {
		t.Fatalf("queue state=%s server=%+v\nlogs:\n%s", q.QueueState, q.Server, dumpLogs())
	}
	st, err := os.Stat(outPath)
	if err != nil || st.Size() == 0 {
		t.Fatalf("output missing/empty: %v size=%v\nlogs:\n%s", err, st, dumpLogs())
	}
	if !strings.Contains(dumpLogs(), "[router]") {
		t.Fatalf("router did not log a routing decision\nlogs:\n%s", dumpLogs())
	}
	t.Logf("task=%s output=%s size=%d", id, outPath, st.Size())
}

// TestSmokeQueueImage runs one real queue task through a local serve session,
// covering the router's image path and ServerInfo persistence. It is opt-in
// because it uses the local GPU. Run it alone.
//
//	TELA_SMOKE_QUEUE_IMAGE=1 go test -run TestSmokeQueueImage -count=1 -v .
func TestSmokeQueueImage(t *testing.T) {
	if os.Getenv("TELA_SMOKE_QUEUE_IMAGE") != "1" {
		t.Skip("set TELA_SMOKE_QUEUE_IMAGE=1 to run the real queue image smoke test")
	}

	exe := `D:\tela\bin\tela.exe`
	modelsDir := `D:\Comfy-Desktop\ComfyUI-Shared\models`
	for _, p := range []string{exe, core.FindModelFile(core.Settings{
		WorkDir:        `D:\tela`,
		ComfyModelsDir: modelsDir,
	}, "diffusion_models", router.CheckpointFL2VA)} {
		if strings.TrimSpace(p) == "" {
			t.Skipf("checkpoint missing: %s", router.CheckpointFL2VA)
		}
		if _, err := os.Stat(p); err != nil {
			t.Skipf("required file missing: %s: %v", p, err)
		}
	}

	settings := core.DefaultSettings()
	settings.WorkDir = `D:\tela`
	settings.ComfyModelsDir = modelsDir
	settings.OutputDir = `D:\tela\outputs`
	settings.TelaExe = exe

	outPath := filepath.Join(settings.OutputDir, "_agent_smoke_queue_image.png")
	_ = os.Remove(outPath)

	a := &App{cfg: Config{Settings: settings}, logCh: make(chan logEvent, 256)}
	var logsMu sync.Mutex
	var logs []string
	addLog := func(line string) {
		logsMu.Lock()
		logs = append(logs, line)
		if len(logs) > 200 {
			logs = logs[len(logs)-200:]
		}
		logsMu.Unlock()
	}
	dumpLogs := func() string {
		logsMu.Lock()
		defer logsMu.Unlock()
		return strings.Join(logs, "\n")
	}

	svc, err := queue.New(queue.Options{
		Path: filepath.Join(t.TempDir(), "queue.json"),
		Backend: func(context.Context) (engine.Backend, error) {
			return router.New(router.Options{
				Serve: func(checkpoint string) (engine.Backend, error) {
					return serve.NewLocalBackend(serve.Options{
						Settings:   settings,
						Listen:     "127.0.0.1:18768",
						Checkpoint: checkpoint,
						OnLine:     func(line string) { addLog("[serve] " + line) },
					}), nil
				},
				Oneshot: func() engine.Backend {
					return oneshot.New(oneshot.Options{
						WorkDir: settings.WorkDir,
						Env:     settings.Env(),
						OnLine:  func(line string) { addLog("  " + line) },
					})
				},
				OnLog: func(line string) { addLog("[router] " + line) },
			}), nil
		},
		BuildSpec: a.buildQueueSpec,
		Finalize:  a.finalizeQueueResult,
		Now:       time.Now,
		OnLog:     func(line string) { addLog("[queue] " + line) },
	})
	if err != nil {
		t.Fatalf("queue.New: %v", err)
	}

	id, err := svc.Add(core.TaskRecord{
		Mode:   modeImg,
		Title:  "smoke queue image",
		Prompt: "a small red cube on a white table",
		Params: core.TaskParams{
			Size:        "640x384",
			Orientation: "auto",
			Vram:        "auto",
			Seed:        1,
			AudioMode:   core.AudioModeNone,
		},
		Output: core.TaskOutput{
			Dir:     settings.OutputDir,
			Prefix:  "_agent_smoke_queue_image",
			BaseNum: 1,
			Version: 1,
			Ext:     ".png",
			Path:    outPath,
		},
	})
	if err != nil {
		t.Fatalf("queue Add: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Minute)
	defer cancel()
	if err := svc.Start(ctx); err != nil {
		t.Fatalf("queue Start: %v", err)
	}
	if err := svc.WaitIdle(ctx); err != nil {
		t.Fatalf("queue WaitIdle: %v\nlogs:\n%s", err, dumpLogs())
	}
	defer func() { _ = svc.Shutdown(context.Background()) }()

	q := svc.State()
	task := q.TaskByID(id)
	if task == nil || task.Status != core.TaskStatusSucceeded {
		t.Fatalf("task=%+v\nlogs:\n%s", task, dumpLogs())
	}
	st, err := os.Stat(outPath)
	if err != nil || st.Size() == 0 {
		t.Fatalf("output missing/empty: %v size=%v\nlogs:\n%s", err, st, dumpLogs())
	}
	if !strings.Contains(dumpLogs(), "serve session started") {
		t.Fatalf("router did not start a serve session\nlogs:\n%s", dumpLogs())
	}
	t.Logf("task=%s output=%s size=%d", id, outPath, st.Size())
}

// TestSmokeQueueRef2VServe reproduces the queue mode=ref2v serve failure from
// tela 0.6.1 ("serve video job failed: ... cannot upgrade shared ledger gate"):
// two sequential ref2v tasks with an image reference (<Picture 1>) and the 4-step
// ref2v LoRA run through queue -> router -> serve on the bundled tela runtime.
// It uses D:\tela\models (read-only) so it never touches ComfyUI-Shared. Run alone.
//
//	TELA_SMOKE_QUEUE_REF2V=1 go test -run TestSmokeQueueRef2VServe -count=1 -v -timeout 30m .
func TestSmokeQueueRef2VServe(t *testing.T) {
	if os.Getenv("TELA_SMOKE_QUEUE_REF2V") != "1" {
		t.Skip("set TELA_SMOKE_QUEUE_REF2V=1 to run the real queue ref2v serve smoke test")
	}

	exe := `D:\tela\bin\tela.exe`
	modelsDir := `D:\tela\models`
	refImage := `D:\tela\outputs\_agent_smoke_first.png`
	baseSettings := core.Settings{WorkDir: `D:\tela`, ComfyModelsDir: modelsDir}
	for _, p := range []string{
		exe,
		refImage,
		core.FindModelFile(baseSettings, "diffusion_models", router.CheckpointRef2V),
		core.FindModelFile(baseSettings, "loras", lora4Step),
		core.FindTextEncoder(baseSettings),
	} {
		if strings.TrimSpace(p) == "" {
			t.Skipf("required model path unresolved (exe/models in D:\\tela)")
		}
		if _, err := os.Stat(p); err != nil {
			t.Skipf("required file missing: %s: %v", p, err)
		}
	}

	settings := core.DefaultSettings()
	settings.WorkDir = `D:\tela`
	settings.ComfyModelsDir = modelsDir
	settings.OutputDir = `D:\tela\outputs`
	settings.TelaExe = exe

	a := &App{cfg: Config{Settings: settings}, logCh: make(chan logEvent, 256)}
	var logsMu sync.Mutex
	var logs []string
	addLog := func(line string) {
		logsMu.Lock()
		logs = append(logs, line)
		if len(logs) > 400 {
			logs = logs[len(logs)-400:]
		}
		logsMu.Unlock()
	}
	dumpLogs := func() string {
		logsMu.Lock()
		defer logsMu.Unlock()
		return strings.Join(logs, "\n")
	}

	svc, err := queue.New(queue.Options{
		Path: filepath.Join(t.TempDir(), "queue.json"),
		Backend: func(context.Context) (engine.Backend, error) {
			return router.New(router.Options{
				ServeForSession: func(key router.SessionKey) (engine.Backend, error) {
					return serve.NewLocalBackend(serve.Options{
						Settings:    settings,
						Listen:      "127.0.0.1:18769",
						Checkpoint:  key.Checkpoint,
						LoraFile:    key.LoraFile,
						LoraWeight:  key.LoraWeight,
						LoraSampler: key.LoraSampler,
						LoraShift:   key.LoraShift,
						LoraKnots:   key.LoraKnots,
						LoraSteps:   key.LoraSteps,
						OnLine:      func(line string) { addLog("[serve] " + line) },
					}), nil
				},
				Oneshot: func() engine.Backend {
					return oneshot.New(oneshot.Options{
						WorkDir: settings.WorkDir,
						Env:     settings.Env(),
						OnLine:  func(line string) { addLog("  " + line) },
					})
				},
				BuildOneshotPlan: a.buildOneshotPlanFromRequest,
				OnLog:            func(line string) { addLog("[router] " + line) },
			}), nil
		},
		BuildSpec: a.buildQueueSpec,
		Finalize:  a.finalizeQueueResult,
		Now:       time.Now,
		OnLog:     func(line string) { addLog("[queue] " + line) },
	})
	if err != nil {
		t.Fatalf("queue.New: %v", err)
	}
	defer func() { _ = svc.Shutdown(context.Background()) }()

	var ids, outs []string
	for i := 1; i <= 2; i++ {
		outPath := filepath.Join(settings.OutputDir, fmt.Sprintf("_agent_smoke_queue_ref2v_%d.mp4", i))
		_ = os.Remove(outPath)
		id, err := svc.Add(core.TaskRecord{
			Mode:   modeRef,
			Title:  fmt.Sprintf("smoke queue ref2v serve %d", i),
			Prompt: "subject_definitions:\n<S1> is the subject shown in <Picture 1>.\n\n<S1> slowly turns around in place, smooth natural motion, static camera.",
			Params: core.TaskParams{
				Size:        "640x384",
				Orientation: "auto",
				Vram:        "auto",
				Frames:      "22",
				Seed:        i,
				AudioMode:   core.AudioModeNone,
				RefLora:     lora4Step,
			},
			Inputs: core.TaskInputs{Images: []string{refImage}},
			Output: core.TaskOutput{
				Dir:     settings.OutputDir,
				Prefix:  fmt.Sprintf("_agent_smoke_queue_ref2v_%d", i),
				BaseNum: 1,
				Version: 1,
				Ext:     ".mp4",
				Path:    outPath,
			},
		})
		if err != nil {
			t.Fatalf("queue Add #%d: %v", i, err)
		}
		ids = append(ids, id)
		outs = append(outs, outPath)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Minute)
	defer cancel()
	if err := svc.Start(ctx); err != nil {
		t.Fatalf("queue Start: %v", err)
	}
	if err := svc.WaitIdle(ctx); err != nil {
		t.Fatalf("queue WaitIdle: %v\nlogs:\n%s", err, dumpLogs())
	}

	q := svc.State()
	for i, id := range ids {
		task := q.TaskByID(id)
		if task == nil || task.Status != core.TaskStatusSucceeded {
			t.Fatalf("task #%d = %+v\nlogs:\n%s", i+1, task, dumpLogs())
		}
		st, err := os.Stat(outs[i])
		if err != nil || st.Size() == 0 {
			t.Fatalf("output #%d missing/empty: %v size=%v\nlogs:\n%s", i+1, err, st, dumpLogs())
		}
		t.Logf("task #%d PASS: %s (%d bytes)", i+1, outs[i], st.Size())
	}
	all := dumpLogs()
	if strings.Contains(all, "cannot upgrade shared ledger gate") {
		t.Fatalf("ledger gate error still appeared on this runtime\nlogs:\n%s", all)
	}
	if strings.Contains(all, "using one-shot") || strings.Contains(all, "oneshot fallback") {
		t.Fatalf("tasks fell back to one-shot instead of running on serve\nlogs:\n%s", all)
	}
	if n := strings.Count(all, "serve session started"); n != 1 {
		t.Fatalf("serve sessions started = %d, want 1 (session reuse across 2 tasks)\nlogs:\n%s", n, all)
	}
}
