package serve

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
)

// TestSmokeServeWorkdirLoRA is an opt-in low-load real serve check for the
// dual-root LoRA fix. On this machine the 4-step FL2V LoRA exists only under
// D:\tela\models\loras while serve is started with --models pointing at
// ComfyUI-Shared\models. Run ONE at a time, with no other render active:
//
//	TELA_SMOKE_SERVE_WORKDIR_LORA=1 go test ./internal/engine/serve -run TestSmokeServeWorkdirLoRA -count=1 -v
func TestSmokeServeWorkdirLoRA(t *testing.T) {
	if os.Getenv("TELA_SMOKE_SERVE_WORKDIR_LORA") != "1" {
		t.Skip("set TELA_SMOKE_SERVE_WORKDIR_LORA=1 to run the real workdir-only LoRA serve smoke")
	}
	const (
		workDir    = `D:\tela`
		comfyModel = `D:\Comfy-Desktop\ComfyUI-Shared\models`
		ckpt       = "minimax_h3_fl2va_pruned_int8_convrot.safetensors"
		lora       = "minimax_h3_fl2v_turbo_4step_v1.0_768p_comfyui_bf16.safetensors"
	)
	settings := core.Settings{
		WorkDir:        workDir,
		ComfyModelsDir: comfyModel,
		OutputDir:      filepath.Join(workDir, "outputs"),
	}
	resolved := resolveServeModelPath(settings, comfyModel, "loras", lora)
	if !strings.EqualFold(filepath.Dir(resolved), filepath.Join(workDir, "models", "loras")) {
		t.Skipf("workdir-only 4-step LoRA not present at expected path: %s", resolved)
	}
	if !core.FileExists(filepath.Join(comfyModel, "diffusion_models", ckpt)) {
		t.Skipf("shared checkpoint not present: %s", ckpt)
	}

	out := filepath.Join(workDir, "outputs", "_agent_smoke_workdir_lora.png")
	var mu sync.Mutex
	var logs []string
	dumpLogs := func() string {
		mu.Lock()
		defer mu.Unlock()
		return strings.Join(logs, "\n")
	}
	b := NewLocalBackend(Options{
		Settings:    settings,
		Listen:      "127.0.0.1:18774",
		Checkpoint:  ckpt,
		LoraFile:    lora,
		LoraWeight:  "1.0",
		LoraSampler: "euler",
		LoraShift:   "6/3",
		LoraKnots:   "1.0,0.947368,0.857143,0.666667,0.0",
		LoraSteps:   4,
		MaxQueue:    1,
		JobTTL:      10 * time.Minute,
		OnLine: func(line string) {
			mu.Lock()
			logs = append(logs, line)
			mu.Unlock()
			t.Logf("serve: %s", line)
		},
	})
	defer func() { _ = b.Close() }()

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	defer cancel()
	job, err := b.Submit(ctx, engine.JobSpec{
		Plan: core.RenderPlan{OutPath: out, TempOutPath: out + ".tmp"},
		Request: engine.Request{
			Kind:   engine.TaskKindImage,
			Prompt: "a red apple on a wooden table, soft window light",
			Size:   "320x192",
			Seed:   1,
		},
	})
	if err != nil {
		t.Fatalf("submit with workdir-only LoRA: %v\nlogs:\n%s", err, dumpLogs())
	}
	res, err := job.Wait(ctx)
	if err != nil {
		t.Fatalf("wait: %v\nlogs:\n%s", err, dumpLogs())
	}
	t.Logf("smoke output=%s", res.OutPath)
}
