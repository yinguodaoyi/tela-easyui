package core

import (
	"os"
	"path/filepath"
	"testing"
)

func TestMergeSettingsPortableRelocatesMovedFolder(t *testing.T) {
	root := t.TempDir()
	oldRoot := filepath.Join(root, "D", "Tela-EasyUI")
	newRoot := filepath.Join(root, "E", "Tela-EasyUI")
	externalModels := filepath.Join(root, "shared", "ComfyUI", "models")
	for _, d := range []string{
		filepath.Join(oldRoot, "bin"),
		filepath.Join(newRoot, "bin"),
		filepath.Join(newRoot, "outputs"),
		externalModels,
	} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, f := range []string{filepath.Join(oldRoot, "bin", "tela.exe"), filepath.Join(newRoot, "bin", "tela.exe")} {
		if err := os.WriteFile(f, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	got := mergeSettingsWithExeDir(Settings{
		ComfyModelsDir: filepath.Join(oldRoot, "models"),
		WorkDir:        oldRoot,
		OutputDir:      filepath.Join(oldRoot, "outputs"),
		Language:       "zh",
	}, newRoot)
	if got.WorkDir != newRoot {
		t.Fatalf("WorkDir=%q want %q", got.WorkDir, newRoot)
	}
	if got.OutputDir != filepath.Join(newRoot, "outputs") {
		t.Fatalf("OutputDir=%q", got.OutputDir)
	}
	if got.ComfyModelsDir != filepath.Join(newRoot, "models") {
		t.Fatalf("ComfyModelsDir=%q", got.ComfyModelsDir)
	}
	if got.Language != "zh" {
		t.Fatalf("Language=%q", got.Language)
	}

	kept := mergeSettingsWithExeDir(Settings{
		ComfyModelsDir: externalModels,
		WorkDir:        oldRoot,
		OutputDir:      filepath.Join(root, "videos"),
		Language:       "en",
	}, newRoot)
	if kept.OutputDir != filepath.Join(root, "videos") {
		t.Fatalf("external OutputDir was changed: %q", kept.OutputDir)
	}
	if kept.ComfyModelsDir != externalModels {
		t.Fatalf("external ComfyModelsDir was changed: %q", kept.ComfyModelsDir)
	}
}
