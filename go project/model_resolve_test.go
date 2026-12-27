package main

import (
	"os"
	"path/filepath"
	"testing"

	"telah3/internal/core"
)

func TestAvailableLorasFromDiscoveredModelPaths(t *testing.T) {
	root := t.TempDir()
	scattered := filepath.Join(root, "comfy-misc", "nested", "archive")
	if err := os.MkdirAll(scattered, 0o755); err != nil {
		t.Fatal(err)
	}
	discovered := filepath.Join(scattered, lora8Step)
	if err := os.WriteFile(discovered, []byte("stub"), 0o644); err != nil {
		t.Fatal(err)
	}
	s := core.Settings{
		WorkDir:        filepath.Join(root, "work"),
		ComfyModelsDir: filepath.Join(root, "comfy-empty"),
		ModelPaths:     map[string]string{core.ModelKey(lora8Step): discovered},
	}
	var foundAbs bool
	for _, opt := range availableLoras(s, modeFL) {
		if opt.File == discovered {
			foundAbs = true
			break
		}
	}
	if !foundAbs {
		t.Fatalf("discovered nested LoRA missing from picker: %+v", availableLoras(s, modeFL))
	}
	if got := findModelFile(s, "loras", discovered); got != discovered {
		t.Fatalf("findModelFile(abs) = %q, want %q", got, discovered)
	}
	if got := findModelFile(s, "loras", lora8Step); got != discovered {
		t.Fatalf("findModelFile(name) = %q, want %q", got, discovered)
	}
}
