package core

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeScanStub(t *testing.T, root, rel string) string {
	t.Helper()
	p := filepath.Join(root, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte("stub:"+rel), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestScanModelRootsAndResolution(t *testing.T) {
	root := t.TempDir()
	work := filepath.Join(root, "work")
	scattered := filepath.Join(root, "comfy-scattered")

	checkpoint := writeScanStub(t, scattered, filepath.Join("weird", "a", "b", CheckpointRef2VA))
	encoder := writeScanStub(t, scattered, filepath.Join("old-install", "text_encoders", NVFP4Encoder))
	vae := writeScanStub(t, scattered, filepath.Join("vae-backup", "minimax_h3_video_vae_int8_convrot.safetensors"))
	lora := writeScanStub(t, scattered, filepath.Join("loras-archive", "sub", Lora8Step))
	writeScanStub(t, scattered, filepath.Join("unrelated", "some_other_model.safetensors"))

	res := ScanModelRoots([]string{scattered}, nil)
	for _, p := range []string{checkpoint, encoder, vae, lora} {
		key := ModelKey(filepath.Base(p))
		if got := res.Found[key]; got != p {
			t.Errorf("scan[%s] = %q, want %q", key, got, p)
		}
	}
	if len(res.Found) != 4 {
		t.Fatalf("found %d models, want 4: %v", len(res.Found), res.Found)
	}
	if res.Truncated {
		t.Fatal("small scan unexpectedly truncated")
	}

	// Resolution must work purely from ModelPaths, with no files under the
	// standard <workDir>/models or <comfyModelsDir> directories.
	s := Settings{WorkDir: work, ComfyModelsDir: filepath.Join(root, "comfy-empty"), ModelPaths: res.Found}
	if got := FindModelFile(s, "diffusion_models", CheckpointRef2VA); got != checkpoint {
		t.Errorf("FindModelFile checkpoint = %q, want %q", got, checkpoint)
	}
	if got := FindTextEncoder(s); got != encoder {
		t.Errorf("FindTextEncoder = %q, want %q", got, encoder)
	}
	if !HasModelMatching(s, "vae", "minimax_h3_video_vae") {
		t.Error("HasModelMatching video VAE = false")
	}
	if HasModelMatching(s, "vae", "minimax_h3_audio_vae") {
		t.Error("HasModelMatching audio VAE = true for a video VAE")
	}
	if !ModelPresent(s, ModelAsset{Kind: "diffusion_models", Name: CheckpointRef2VA}) {
		t.Error("ModelPresent checkpoint = false")
	}
	if !ModelPresent(s, ModelAsset{Kind: "text_encoders", Name: Int4Encoder}) {
		t.Error("ModelPresent text encoder = false")
	}
	missing := MissingAssets(s, true, true, false, "", false, false)
	for _, m := range missing {
		if ModelKey(m.Name) == ModelKey(CheckpointRef2VA) || ModelKey(m.Name) == ModelKey(VideoVAE) ||
			ModelKey(m.Name) == ModelKey(NVFP4Encoder) || ModelKey(m.Name) == ModelKey(Lora8Step) {
			t.Fatalf("discovered model still reported missing: %s", m.Name)
		}
	}

	// Settings JSON must persist absolute discovered paths.
	data, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	var loaded Settings
	if err := json.Unmarshal(data, &loaded); err != nil {
		t.Fatal(err)
	}
	if loaded.ModelPaths[ModelKey(CheckpointRef2VA)] != checkpoint {
		t.Fatalf("ModelPaths did not survive JSON roundtrip: %v", loaded.ModelPaths)
	}
}

func TestMergeModelPathsDropsMissing(t *testing.T) {
	root := t.TempDir()
	existing := writeScanStub(t, root, "keep/model.safetensors")
	out := MergeModelPaths(
		map[string]string{"gone.safetensors": filepath.Join(root, "gone.safetensors")},
		map[string]string{"KEEP.SAFETENSORS": existing},
	)
	if len(out) != 1 || out["keep.safetensors"] != existing {
		t.Fatalf("MergeModelPaths = %v", out)
	}
	if MergeModelPaths(nil, nil) != nil {
		t.Fatal("empty merge should return nil")
	}
}

func TestLinkDiscoveredModels(t *testing.T) {
	root := t.TempDir()
	work := filepath.Join(root, "work")
	src := writeScanStub(t, root, filepath.Join("comfy", "deep", "more", VideoVAE))
	found := map[string]string{ModelKey(filepath.Base(src)): src}

	linked, skipped := LinkDiscoveredModels(Settings{WorkDir: work}, found)
	if len(skipped) != 0 {
		t.Fatalf("unexpected skips: %v", skipped)
	}
	target := filepath.Join(work, "models", "vae", VideoVAE)
	if len(linked) != 1 || linked[0] != target {
		t.Fatalf("linked = %v, want [%s]", linked, target)
	}
	if !FileExists(src) {
		t.Fatal("source file was modified/removed")
	}
	got, err := os.ReadFile(target)
	if err != nil || !strings.HasPrefix(string(got), "stub:") {
		t.Fatalf("hardlink content = %q err=%v", got, err)
	}
	// Re-running must be idempotent.
	linked2, skipped2 := LinkDiscoveredModels(Settings{WorkDir: work}, found)
	if len(linked2) != 0 || len(skipped2) != 0 {
		t.Fatalf("second link = (%v, %v), want empty", linked2, skipped2)
	}
}

func TestClassifyCandidateHeuristics(t *testing.T) {
	kinds := catalogKinds()
	cases := []struct {
		name, subdir string
	}{
		{"qwen3vl_32b_minimax_h3_nvfp4_awq.safetensors", "text_encoders"},
		{"minimax_h3_video_vae_int8_convrot_v2.safetensors", "vae"},
		{"minimax_h3_audio_vae_fp32_alt.safetensors", "vae"},
		{"minimax_h3_ref2v_turbo_4step_custom.safetensors", "loras"},
		{"minimax_h3_fl2v_turbo_8step_custom.safetensors", "loras"},
	}
	for _, tc := range cases {
		_, info, ok := classifyCandidate(tc.name, kinds)
		if !ok || info.subdir != tc.subdir {
			t.Errorf("classifyCandidate(%q) = (%v, %v), want subdir %q", tc.name, info, ok, tc.subdir)
		}
	}
	if _, _, ok := classifyCandidate("random_diffusion_model.safetensors", kinds); ok {
		t.Error("unrelated safetensors must not be classified")
	}
}
