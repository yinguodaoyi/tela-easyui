package serve

import (
	"os"
	"path/filepath"
	"testing"

	"telah3/internal/core"
)

func writeTinyFile(t *testing.T, path string, content string) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestServeModelsDirUsesPreferredRootWhenSameFile(t *testing.T) {
	base := t.TempDir()
	comfy := filepath.Join(base, "comfy-models")
	work := filepath.Join(base, "work")
	ckpt := writeTinyFile(t, filepath.Join(comfy, "diffusion_models", core.CheckpointRef2VA), "real weights")
	s := core.Settings{WorkDir: work, ComfyModelsDir: comfy}

	got, err := serveModelsDirForCheckpoint(s, comfy, ckpt)
	if err != nil {
		t.Fatal(err)
	}
	if got != comfy {
		t.Fatalf("got %q, want preferred modelsDir %q", got, comfy)
	}
	if core.DirExists(filepath.Join(work, ".serve_models")) {
		t.Fatal("view dir should not be created when preferred root already has the exact checkpoint")
	}
}

func TestServeModelsDirBridgesMessyLayoutWithoutCopyOrTouchingComfy(t *testing.T) {
	base := t.TempDir()
	comfy := filepath.Join(base, "ComfyUI-Shared", "models")
	work := filepath.Join(base, "work")
	// Messy non-standard layout with extra nesting that scan can find.
	ckpt := writeTinyFile(t, filepath.Join(base, "ComfyUI_custom", "ComfyUI", "models", "checkpoints", "nested_a", "my_ref2v_int8.safetensors"), "real weights payload")
	if err := os.MkdirAll(comfy, 0o755); err != nil {
		t.Fatal(err)
	}
	s := core.Settings{WorkDir: work, ComfyModelsDir: comfy, ModelPaths: map[string]string{core.ModelKey(core.CheckpointRef2VA): ckpt}}

	got, err := serveModelsDirForCheckpoint(s, comfy, ckpt)
	if err != nil {
		t.Fatal(err)
	}
	cleanView, _ := filepath.Abs(got)
	cleanWork, _ := filepath.Abs(work)
	if rel, err := filepath.Rel(cleanWork, cleanView); err != nil || rel == ".." || filepath.IsAbs(rel) || len(rel) >= 2 && rel[:2] == ".." {
		t.Fatalf("view %s is not inside WorkDir %s", got, work)
	}
	if filepath.Clean(filepath.Dir(got)) != filepath.Join(work, ".serve_models") {
		t.Fatalf("view dir parent = %q, want %s", filepath.Dir(got), filepath.Join(work, ".serve_models"))
	}
	resolved := filepath.Join(got, "diffusion_models", filepath.Base(ckpt))
	if !sameExistingFile(resolved, ckpt) {
		t.Fatalf("view checkpoint %s does not resolve to %s", resolved, ckpt)
	}

	// Call a second time (idempotent rebuild after previous run).
	got2, err := serveModelsDirForCheckpoint(s, comfy, ckpt)
	if err != nil {
		t.Fatal(err)
	}
	if got2 != got || !sameExistingFile(filepath.Join(got2, "diffusion_models", filepath.Base(ckpt)), ckpt) {
		t.Fatalf("second call did not produce working view: %q", got2)
	}

	// ComfyUI-Shared and WorkDir/models must not gain any model files.
	if ents, _ := os.ReadDir(comfy); len(ents) != 0 {
		t.Fatalf("ComfyModelsDir was written to: %+v", ents)
	}
	if core.FileExists(filepath.Join(work, "models", "diffusion_models", filepath.Base(ckpt))) {
		t.Fatal("checkpoint must not be linked/copied into WorkDir/models by serve view")
	}

	// Removing the junction must never delete the source checkpoint.
	if err := os.Remove(filepath.Join(got, "diffusion_models")); err != nil {
		t.Fatalf("remove junction: %v", err)
	}
	if !core.FileExists(ckpt) {
		t.Fatal("removing view junction deleted the real checkpoint!")
	}
}

func TestServeModelsDirPrefersResolvedCheckpointOverSameNameDecoy(t *testing.T) {
	base := t.TempDir()
	comfy := filepath.Join(base, "comfy")
	work := filepath.Join(base, "work")
	// ComfyModelsDir has a different (e.g. stub/other build) file with identical basename.
	name := "shared_name_ckpt.safetensors"
	decoy := writeTinyFile(t, filepath.Join(comfy, "diffusion_models", name), "decoy")
	real := writeTinyFile(t, filepath.Join(base, "external_drive_mirror", "weights", name), "real resolved weights")
	if sameExistingFile(decoy, real) {
		t.Fatal("test setup broken: decoy and real should differ")
	}
	s := core.Settings{WorkDir: work, ComfyModelsDir: comfy}

	got, err := serveModelsDirForCheckpoint(s, comfy, real)
	if err != nil {
		t.Fatal(err)
	}
	resolved := filepath.Join(got, "diffusion_models", name)
	if !sameExistingFile(resolved, real) {
		t.Fatalf("serve view resolved to decoy instead of resolved checkpoint: %s", resolved)
	}
}

func TestServeModelsDirCrossDriveJunctionReadOnly(t *testing.T) {
	// Use C: temp WorkDir and an existing directory on D: (read-only junction target).
	dRoot := `D:\tela\bin`
	if !core.DirExists(dRoot) {
		t.Skip("D:\\tela\\bin not present (single-drive or non-standard test host)")
	}
	targetFile := filepath.Join(dRoot, "tela.exe")
	if !core.FileExists(targetFile) {
		t.Skip("D:\\tela\\bin\\tela.exe not present")
	}
	tmpC, err := os.MkdirTemp(`C:\Users\steven\AppData\Local\Temp\opencode`, "junc-xvol-*")
	if err != nil {
		t.Skipf("C: temp dir unavailable: %v", err)
	}
	defer os.RemoveAll(tmpC)

	work := filepath.Join(tmpC, "work")
	s := core.Settings{WorkDir: work}
	got, err := serveModelsDirForCheckpoint(s, filepath.Join(tmpC, "empty_models"), targetFile)
	if err != nil {
		t.Fatalf("cross-drive junction: %v", err)
	}
	// Clean up only the junction link itself before temp dir removal.
	linkDir := filepath.Join(got, "diffusion_models")
	defer os.Remove(linkDir)

	p := filepath.Join(linkDir, "tela.exe")
	fiView, err := os.Stat(p)
	if err != nil {
		t.Fatalf("stat via C: junction: %v", err)
	}
	fiReal, err := os.Stat(targetFile)
	if err != nil {
		t.Fatal(err)
	}
	if !os.SameFile(fiView, fiReal) {
		t.Fatalf("junction file is not the same file: %s vs %s", p, targetFile)
	}
	if !stringsEqualFoldVol(p, "C:") || !stringsEqualFoldVol(targetFile, "D:") {
		t.Fatalf("expected C: link -> D: target, got %s -> %s", p, targetFile)
	}
	if err := os.Remove(linkDir); err != nil {
		t.Fatalf("remove cross-drive junction: %v", err)
	}
	if !core.FileExists(targetFile) {
		t.Fatal("cross-drive junction removal affected D: source file")
	}
}

func stringsEqualFoldVol(p, vol string) bool {
	v := filepath.VolumeName(p)
	return len(v) == len(vol) && (v == vol || (len(v) == 2 && (v[0]|0x20) == (vol[0]|0x20)))
}
