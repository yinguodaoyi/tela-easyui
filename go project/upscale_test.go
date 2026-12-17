package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestUpscaleModelCatalogContainsAllModelAndVAEFiles(t *testing.T) {
	assets := upscaleModelCatalog(false, "")
	if len(assets) != 6 {
		t.Fatalf("expected 6 model/VAE files for all upscalers, got %d", len(assets))
	}
	seen := make(map[string]bool, len(assets))
	for _, asset := range assets {
		seen[asset.Name] = true
		if !asset.Upscaler || asset.HFRepo == "" || asset.MSRepo == "" {
			t.Errorf("incomplete source metadata for %s", asset.Name)
		}
	}
	for _, name := range []string{relayVSRX2, relayVAEX2, relayVSRX4, relayVAEX4, seedVR2Int8, seedVR2VAE} {
		if !seen[name] {
			t.Errorf("upscaler asset missing from catalog: %s", name)
		}
	}
}

func TestUpscaleModelCatalogSelectsRequiredPair(t *testing.T) {
	for _, mode := range []string{"relayvsr-x2", "relayvsr-x4", "seedvr2-x2", "seedvr2-x4"} {
		assets := upscaleModelCatalog(true, mode)
		if len(assets) != 2 {
			t.Errorf("%s: expected model + VAE, got %d files", mode, len(assets))
		}
		for _, asset := range assets {
			if asset.MSRepo == "" || asset.MSPath == "" {
				t.Errorf("%s: missing ModelScope source for %s", mode, asset.Name)
			}
		}
	}
}

func TestFindUpscalerModelPrefersComfyUI(t *testing.T) {
	root := t.TempDir()
	comfy := filepath.Join(root, "comfy")
	work := filepath.Join(root, "portable")
	name := relayVSRX2
	for _, base := range []string{comfy, work} {
		p := filepath.Join(base, "diffusion_models", name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("stub"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got := findUpscalerModel(Settings{ComfyModelsDir: comfy, WorkDir: work}, "diffusion_models", name)
	want := filepath.Join(comfy, "diffusion_models", name)
	if got != want {
		t.Fatalf("preferred path = %q, want ComfyUI path %q", got, want)
	}
}
