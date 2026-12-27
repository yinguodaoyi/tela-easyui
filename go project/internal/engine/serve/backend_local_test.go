package serve

import (
	"os"
	"path/filepath"
	"testing"

	"telah3/internal/core"
)

func TestResolveServeModelPathPrefersModelsRootAndFallsBackToWorkdir(t *testing.T) {
	base := t.TempDir()
	modelsDir := filepath.Join(base, "comfy", "models")
	workDir := filepath.Join(base, "portable")
	settings := core.Settings{ComfyModelsDir: modelsDir, WorkDir: workDir}

	// File present in --models root: resolved to its clean absolute path.
	sharedLora := filepath.Join(modelsDir, "loras", "shared.safetensors")
	if err := os.MkdirAll(filepath.Dir(sharedLora), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(sharedLora, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	wantShared, err := filepath.Abs(sharedLora)
	if err != nil {
		t.Fatal(err)
	}
	if got := resolveServeModelPath(settings, modelsDir, "loras", "shared.safetensors"); got != wantShared {
		t.Fatalf("shared model = %q, want %q", got, wantShared)
	}

	// File present only in workdir models root: return its absolute path so
	// serve can load it even though --models points at ComfyUI-Shared.
	portableLora := filepath.Join(workDir, "models", "loras", "portable.safetensors")
	if err := os.MkdirAll(filepath.Dir(portableLora), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(portableLora, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	got := resolveServeModelPath(settings, modelsDir, "loras", "portable.safetensors")
	want, err := filepath.Abs(portableLora)
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("portable model = %q, want %q", got, want)
	}

	// Missing file is returned unchanged so serve reports a clear error.
	if got := resolveServeModelPath(settings, modelsDir, "loras", "missing.safetensors"); got != "missing.safetensors" {
		t.Fatalf("missing model = %q, want unchanged name", got)
	}
}
