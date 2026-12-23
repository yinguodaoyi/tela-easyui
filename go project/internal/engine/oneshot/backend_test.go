package oneshot

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"telah3/internal/core"
	"telah3/internal/engine"
)

func TestBackendRunsFakeCommandAndCapturesLine(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("windows only")
	}
	dir := t.TempDir()
	out := filepath.Join(dir, "out.mp4")
	script := filepath.Join(dir, "fake.cmd")
	// print a line then create output file
	content := "@echo off\r\necho hello-from-fake\r\necho x> \"" + out + "\"\r\nexit /b 0\r\n"
	if err := os.WriteFile(script, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	var lines []string
	b := New(Options{WorkDir: dir, OnLine: func(s string) { lines = append(lines, s) }})
	job, err := b.Submit(context.Background(), engine.JobSpec{Plan: core.RenderPlan{Exe: script, Args: nil, OutPath: out}})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	res, err := job.Wait(ctx)
	if err != nil {
		t.Fatalf("wait err: %v", err)
	}
	if res.OutPath != out {
		t.Fatalf("out=%s", res.OutPath)
	}
	if _, err := os.Stat(out); err != nil {
		t.Fatalf("output missing: %v", err)
	}
	found := false
	for _, l := range lines {
		if strings.Contains(l, "hello-from-fake") {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("lines=%v", lines)
	}
}

func TestBackendCancelStopsProcess(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("windows only")
	}
	dir := t.TempDir()
	script := filepath.Join(dir, "sleep.cmd")
	// ping for delay
	content := "@echo off\r\necho start\r\nping -n 30 127.0.0.1>nul\r\n"
	if err := os.WriteFile(script, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	b := New(Options{WorkDir: dir})
	job, err := b.Submit(context.Background(), engine.JobSpec{Plan: core.RenderPlan{Exe: script, OutPath: filepath.Join(dir, "x.mp4")}})
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(300 * time.Millisecond)
	if err := job.Cancel(); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_, err = job.Wait(ctx)
	if err == nil {
		t.Fatal("expected error after cancel")
	}
}
