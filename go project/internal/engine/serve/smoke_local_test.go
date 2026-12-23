package serve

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
)

func TestSmokeLocalServeTwoImages(t *testing.T) {
	if os.Getenv("TELA_SMOKE") != "1" {
		t.Skip("set TELA_SMOKE=1 to run real local tela serve smoke test")
	}
	exe := `D:\tela\bin\tela.exe`
	modelsDir := `D:\Comfy-Desktop\ComfyUI-Shared\models`
	ckpt := "minimax_h3_fl2va_pruned_int8_convrot.safetensors"
	if _, err := os.Stat(exe); err != nil {
		t.Skipf("tela exe missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(modelsDir, "diffusion_models", ckpt)); err != nil {
		t.Skipf("checkpoint missing: %v", err)
	}

	outDir := t.TempDir()
	settings := core.DefaultSettings()
	settings.WorkDir = `D:\tela`
	settings.ComfyModelsDir = modelsDir
	settings.OutputDir = outDir
	settings.TelaExe = exe

	var logsMu sync.Mutex
	var logs []string
	capture := func(line string) {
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

	b := NewLocalBackend(Options{
		Settings:   settings,
		Listen:     "127.0.0.1:18766",
		Checkpoint: ckpt,
		MaxQueue:   2,
		JobTTL:     10 * time.Minute,
		OnLine:     capture,
	})
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()
	if err := b.Start(ctx); err != nil {
		t.Fatalf("start: %v\nserve logs:\n%s", err, dumpLogs())
	}
	defer func() { _ = b.Close() }()

	// health/models
	h, err := b.client.Health(ctx)
	if err != nil || !h.Ready {
		t.Fatalf("health: %+v err=%v\nserve logs:\n%s", h, err, dumpLogs())
	}
	models, err := b.client.ListModels(ctx)
	if err != nil || len(models.Data) == 0 {
		t.Fatalf("models: %+v err=%v\nserve logs:\n%s", models, err, dumpLogs())
	}

	for i := 0; i < 2; i++ {
		out := filepath.Join(outDir, fmt.Sprintf("smoke_%d.png", i+1))
		job, err := b.Submit(ctx, engine.JobSpec{
			Plan: core.RenderPlan{OutPath: out},
			Request: engine.Request{
				Kind:   engine.TaskKindImage,
				Prompt: "a small red cube on a white table",
				Size:   "640x384",
				Seed:   1 + i,
			},
		})
		if err != nil {
			t.Fatalf("submit %d: %v\nserve logs:\n%s", i, err, dumpLogs())
		}
		res, err := job.Wait(ctx)
		if err != nil {
			t.Fatalf("wait %d: %v\nserve logs:\n%s", i, err, dumpLogs())
		}
		st, err := os.Stat(res.OutPath)
		if err != nil || st.Size() == 0 {
			t.Fatalf("output %d missing/empty: %v size=%v", i, err, st)
		}
	}
}

// TestSmokeLocalServeVideo verifies the real local tela serve video-job path:
// /health -> /v1/models -> POST /v1/videos -> GET /v1/videos/{id} ->
// GET /v1/videos/{id}/content -> DELETE /v1/videos/{id}.
// It is opt-in because it uses the local GPU. Run it alone (not with other smoke tests).
func TestSmokeLocalServeVideo(t *testing.T) {
	if os.Getenv("TELA_SMOKE_VIDEO") != "1" {
		t.Skip("set TELA_SMOKE_VIDEO=1 to run real local tela serve video smoke test")
	}
	exe := `D:\tela\bin\tela.exe`
	modelsDir := `D:\Comfy-Desktop\ComfyUI-Shared\models`
	ckpt := "minimax_h3_fl2va_pruned_int8_convrot.safetensors"
	if _, err := os.Stat(exe); err != nil {
		t.Skipf("tela exe missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(modelsDir, "diffusion_models", ckpt)); err != nil {
		t.Skipf("checkpoint missing: %v", err)
	}

	outDir := t.TempDir()
	settings := core.DefaultSettings()
	settings.WorkDir = `D:\tela`
	settings.ComfyModelsDir = modelsDir
	settings.OutputDir = outDir
	settings.TelaExe = exe

	var logsMu sync.Mutex
	var logs []string
	capture := func(line string) {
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

	b := NewLocalBackend(Options{
		Settings:   settings,
		Listen:     "127.0.0.1:18767",
		Checkpoint: ckpt,
		MaxQueue:   1,
		JobTTL:     15 * time.Minute,
		OnLine:     capture,
	})
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()
	if err := b.Start(ctx); err != nil {
		t.Fatalf("start: %v\nserve logs:\n%s", err, dumpLogs())
	}
	defer func() { _ = b.Close() }()

	h, err := b.client.Health(ctx)
	if err != nil || !h.Ready {
		t.Fatalf("health: %+v err=%v\nserve logs:\n%s", h, err, dumpLogs())
	}
	models, err := b.client.ListModels(ctx)
	if err != nil || len(models.Data) == 0 {
		t.Fatalf("models: %+v err=%v\nserve logs:\n%s", models, err, dumpLogs())
	}

	out := filepath.Join(outDir, "smoke_video.mp4")
	job, err := b.Submit(ctx, engine.JobSpec{
		Plan: core.RenderPlan{OutPath: out},
		Request: engine.Request{
			Kind:      engine.TaskKindFL2VA,
			Prompt:    "a small red cube slowly rotating on a white table",
			Size:      "320x192",
			Frames:    22,
			Seed:      1,
			AudioMode: "none",
		},
	})
	if err != nil {
		t.Fatalf("submit video: %v\nserve logs:\n%s", err, dumpLogs())
	}
	res, err := job.Wait(ctx)
	if err != nil {
		t.Fatalf("wait video: %v\nserve logs:\n%s", err, dumpLogs())
	}
	st, err := os.Stat(res.OutPath)
	if err != nil || st.Size() == 0 {
		t.Fatalf("video output missing/empty: %v size=%v\nserve logs:\n%s", err, st, dumpLogs())
	}
}
