package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"telah3/internal/core"
)

func planWriteStub(t *testing.T, root, rel string) string {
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

func planAllValues(args []string, flag string) []string {
	var out []string
	for i := 0; i+1 < len(args); i++ {
		if args[i] == flag {
			out = append(out, args[i+1])
		}
	}
	return out
}

func planHasToken(args []string, tok string) bool {
	for _, a := range args {
		if a == tok {
			return true
		}
	}
	return false
}

type crossDriveFixture struct {
	work       string
	comfy      string
	ext        string
	tokDir     string
	ckptFL     string
	ckptRef    string
	te         string
	videoVAE   string
	audioVAE   string
	lora8      string
	modelPaths map[string]string
}

func newCrossDriveFixture(t *testing.T) crossDriveFixture {
	t.Helper()
	root := t.TempDir()
	f := crossDriveFixture{
		work:  filepath.Join(root, "work"),
		comfy: filepath.Join(root, "comfy-empty"),
		ext:   filepath.Join(root, "other-drive", "ComfyUI-portable-old", "deep", "nested", "models"),
	}
	// WorkDir and ComfyModelsDir flat model folders exist but are completely EMPTY.
	for _, sub := range []string{"diffusion_models", "text_encoders", "vae", "loras"} {
		for _, base := range []string{f.work, f.comfy} {
			if err := os.MkdirAll(filepath.Join(base, "models", sub), 0o755); err != nil {
				t.Fatal(err)
			}
		}
	}
	_ = planWriteStub(t, f.work, filepath.Join("bin", "tela.exe"))
	f.tokDir = filepath.Join(f.work, "assets", "qwen2-tokenizer")
	if err := os.MkdirAll(f.tokDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(f.tokDir, "vocab.json"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Real weights live scattered in non-standard subfolders of the other root.
	f.ckptFL = planWriteStub(t, f.ext, filepath.Join("checkpoints", "h3", checkpointFL2VA))
	f.ckptRef = planWriteStub(t, f.ext, filepath.Join("checkpoints", "h3", checkpointRef2VA))
	f.te = planWriteStub(t, f.ext, filepath.Join("clip", "encoders", core.Int4Encoder))
	f.videoVAE = planWriteStub(t, f.ext, filepath.Join("vae", "video", core.VideoVAE))
	f.audioVAE = planWriteStub(t, f.ext, filepath.Join("vae", "audio", core.AudioVAE))
	f.lora8 = planWriteStub(t, f.ext, filepath.Join("loras", "turbo", lora8Step))

	scan := core.ScanModelRoots([]string{f.ext}, nil)
	f.modelPaths = core.MergeModelPaths(nil, scan.Found)
	return f
}

func (f crossDriveFixture) settings() core.Settings {
	mp := make(map[string]string, len(f.modelPaths))
	for k, v := range f.modelPaths {
		mp[k] = v
	}
	return core.Settings{
		WorkDir:        f.work,
		ComfyModelsDir: f.comfy,
		OutputDir:      filepath.Join(f.work, "outputs"),
		ModelPaths:     mp,
	}
}

func (f crossDriveFixture) assertAbsOutsideRoots(t *testing.T, label, got, want string) {
	t.Helper()
	if got == "" || !filepath.IsAbs(got) {
		t.Fatalf("%s = %q must be an absolute path", label, got)
	}
	if _, err := os.Stat(got); err != nil {
		t.Fatalf("%s = %q does not exist: %v", label, got, err)
	}
	if want != "" && !strings.EqualFold(filepath.Clean(got), filepath.Clean(want)) {
		t.Fatalf("%s = %q, want %q", label, got, want)
	}
	for _, root := range []string{f.work, f.comfy} {
		rel, err := filepath.Rel(root, got)
		if err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			// Only tokenizer is allowed under WorkDir (assets/qwen2-tokenizer).
			if !strings.HasPrefix(strings.ToLower(rel), "assets"+string(filepath.Separator)) {
				t.Fatalf("%s unexpectedly resolved inside local root %s: %s", label, root, got)
			}
		}
	}
}

func TestBuildPlanCrossDriveComponents(t *testing.T) {
	f := newCrossDriveFixture(t)
	s := f.settings()
	trackWav := planWriteStub(t, f.ext, filepath.Join("audio", "refs", "t.wav"))

	// Scan presence gate agrees with cross-drive ModelPaths.
	if miss := core.MissingAssets(s, false, false, false, "", false, false); len(miss) != 0 {
		t.Fatalf("MissingAssets must be empty: %+v", miss)
	}

	cases := []struct {
		name      string
		mode      string
		audioMode string
		audios    []string
		wantAudio string
		wantCKPT  string
	}{
		{"image forces no audio", modeImg, "generate", nil, "none", f.ckptFL},
		{"ref2v audio none", modeRef, "none", nil, "none", f.ckptRef},
		{"ref2v audio generate", modeRef, "generate", nil, "generate", f.ckptRef},
		{"ref2v audio track", modeRef, "track", []string{trackWav}, trackWav, f.ckptRef},
		{"fl2va audio none", modeFL, "none", nil, "none", f.ckptFL},
		{"fl2va audio generate", modeFL, "generate", nil, "generate", f.ckptFL},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p, err := buildPlan(s, planInput{
				mode:      tc.mode,
				prompt:    "a cat waving",
				size:      "640x384",
				vram:      "auto",
				frames:    22,
				seed:      42,
				audioMode: tc.audioMode,
				audios:    tc.audios,
				prefix:    "t",
			})
			if err != nil {
				t.Fatalf("buildPlan: %v", err)
			}
			if len(p.Args) == 0 || p.Args[0] != "render" {
				t.Fatalf("expected render plan, got %v", p.Args)
			}
			if !planHasToken(p.Args, "--offline") {
				t.Fatalf("render plan should pass --offline: %v", p.Args)
			}
			f.assertAbsOutsideRoots(t, "--checkpoint", planArgValue(p.Args, "--checkpoint"), tc.wantCKPT)
			f.assertAbsOutsideRoots(t, "--text-encoder", planArgValue(p.Args, "--text-encoder"), f.te)
			f.assertAbsOutsideRoots(t, "--video-vae", planArgValue(p.Args, "--video-vae"), f.videoVAE)
			f.assertAbsOutsideRoots(t, "--video-vae-decode", planArgValue(p.Args, "--video-vae-decode"), f.videoVAE)
			// Audio VAE is present in this fixture, so BuildComponentArgs passes it too.
			f.assertAbsOutsideRoots(t, "--audio-vae", planArgValue(p.Args, "--audio-vae"), f.audioVAE)
			if tok := planArgValue(p.Args, "--tokenizer"); tok != f.tokDir {
				t.Fatalf("--tokenizer = %q, want %q", tok, f.tokDir)
			}
			requireArg(t, p.Args, "--lora", "none")
			requireArg(t, p.Args, "--steps", "25")
			requireArg(t, p.Args, "--audio", tc.wantAudio)

			// Canonical int8 DiT + int8 video VAE use engine defaults: no --quant flags.
			if quants := planAllValues(p.Args, "--quant"); len(quants) != 0 {
				t.Fatalf("int8 DiT + int8 VAE should not emit extra --quant flags: %v", quants)
			}
		})
	}
}

func planArgValue(args []string, flag string) string {
	i := argIndex(args, flag)
	if i < 0 || i+1 >= len(args) {
		return ""
	}
	return args[i+1]
}

func TestBuildPlanAudioVAERequiredOnlyWhenNeeded(t *testing.T) {
	f := newCrossDriveFixture(t)
	s := f.settings()
	delete(s.ModelPaths, core.ModelKey(core.AudioVAE))

	// Audio mode none: succeeds without audio VAE and omits --audio-vae.
	p, err := buildPlan(s, planInput{
		mode: modeRef, prompt: "p", size: "640x384", vram: "auto", frames: 22, seed: 1, audioMode: "none",
	})
	if err != nil {
		t.Fatalf("audio none must not require audio VAE: %v", err)
	}
	if planArgValue(p.Args, "--audio-vae") != "" {
		t.Fatalf("--audio-vae must be omitted when audio VAE absent: %v", p.Args)
	}

	// Image mode: forces audio none even if caller passed generate.
	pImg, err := buildPlan(s, planInput{
		mode: modeImg, prompt: "p", size: "640x384", vram: "auto", frames: 22, seed: 1, audioMode: "generate",
	})
	if err != nil {
		t.Fatalf("image must not require audio VAE: %v", err)
	}
	requireArg(t, pImg.Args, "--audio", "none")

	// Audio modes that need the audio VAE must fail with a clear bilingual hint.
	wav := planWriteStub(t, f.ext, "audio/t.wav")
	for _, tc := range []struct {
		mode, am string
		audios   []string
	}{
		{modeRef, "generate", nil},
		{modeFL, "track", []string{wav}},
		{modeRef, "voiceRef", []string{wav}},
	} {
		_, err := buildPlan(s, planInput{
			mode: tc.mode, prompt: "p", size: "640x384", vram: "auto", frames: 22, seed: 1, audioMode: tc.am, audios: tc.audios,
		})
		if err == nil || !strings.Contains(err.Error(), "audio VAE not found") {
			t.Fatalf("mode=%s am=%s: expected audio VAE error, got %v", tc.mode, tc.am, err)
		}
	}
}

func TestBuildPlanMissingTEErrorAndSearchPathDedup(t *testing.T) {
	f := newCrossDriveFixture(t)
	s := f.settings()
	delete(s.ModelPaths, core.ModelKey(core.Int4Encoder))
	// Point ComfyModelsDir at WorkDir/models to verify searched paths are deduplicated.
	s.ComfyModelsDir = s.ModelsDir()

	_, err := buildPlan(s, planInput{
		mode: modeFL, prompt: "p", size: "640x384", vram: "auto", frames: 22, seed: 1, audioMode: "none",
	})
	if err == nil {
		t.Fatal("expected missing text encoder error")
	}
	msg := err.Error()
	if !strings.Contains(msg, "text encoder not found") || !strings.Contains(msg, "Recursive Model Scan") || !strings.Contains(msg, "递归扫描") {
		t.Fatalf("error should be actionable and bilingual: %s", msg)
	}
	teDir := filepath.Join(s.ModelsDir(), "text_encoders")
	if n := strings.Count(strings.ToLower(msg), strings.ToLower(teDir)); n != 1 {
		t.Fatalf("searched path %s should appear once (deduped), appeared %d times: %s", teDir, n, msg)
	}
}

func TestBuildPlanVariantCheckpointFPVAEAndImageVAE(t *testing.T) {
	f := newCrossDriveFixture(t)
	// Replace canonical Ref2VA with INT4 variant name and int8 VAE with FP16 video VAE, add image VAE.
	ckptInt4 := planWriteStub(t, f.ext, "variants/minimax-h3-ref2va-int4.safetensors")
	fpVAE := planWriteStub(t, f.ext, "variants/minimax_h3_video_vae_fp16.safetensors")
	imgVAE := planWriteStub(t, f.ext, "variants/ostris_h3_image_vae_fp16.safetensors")

	s := f.settings()
	delete(s.ModelPaths, core.ModelKey(checkpointRef2VA))
	delete(s.ModelPaths, core.ModelKey(core.VideoVAE))
	s.ModelPaths[core.ModelKey("minimax-h3-ref2va-int4.safetensors")] = ckptInt4
	s.ModelPaths[core.ModelKey("minimax_h3_video_vae_fp16.safetensors")] = fpVAE
	s.ModelPaths[core.ModelKey("ostris_h3_image_vae_fp16.safetensors")] = imgVAE

	// Also pass a cross-drive LoRA by bare name via ModelPaths.
	s.ModelPaths[core.ModelKey(lora4Step)] = planWriteStub(t, f.ext, filepath.Join("loras", "deep", lora4Step))

	p, err := buildPlan(s, planInput{
		mode: modeRef, prompt: "p", size: "640x384", vram: "auto", frames: 22, seed: 7, audioMode: "none",
		lora: loraOption{
			File: lora4Step, Steps: 4, Shift: "12/3", Sampler: "euler", Weight: ":1.0",
		},
	})
	if err != nil {
		t.Fatalf("buildPlan variant: %v", err)
	}
	requireArg(t, p.Args, "--checkpoint", ckptInt4)
	requireArg(t, p.Args, "--video-vae", fpVAE)
	requireArg(t, p.Args, "--video-vae-decode", fpVAE)
	requireArg(t, p.Args, "--image-vae", imgVAE)
	quants := planAllValues(p.Args, "--quant")
	// Repeated --quant flags must appear as separate pairs, never comma-joined.
	if len(quants) != 3 {
		t.Fatalf("expected 3 separate --quant flags (dit, enc, dec), got %v in args %v", quants, p.Args)
	}
	for _, q := range quants {
		if strings.Contains(q, ",") || strings.Count(q, "=") != 1 {
			t.Fatalf("--quant must be single part=type pair, got %q", q)
		}
	}
	for _, want := range []string{"dit=w4a8", "vae-video-enc=fp16", "vae-video-dec=fp16"} {
		found := false
		for _, q := range quants {
			if q == want {
				found = true
			}
		}
		if !found {
			t.Fatalf("missing --quant %s in %v", want, quants)
		}
	}
}

func TestScanImmediateSavePersistsModelPathsAndPreservesConfig(t *testing.T) {
	f := newCrossDriveFixture(t)
	cfgPath := filepath.Join(t.TempDir(), "telah3-config.json")

	oldLoraDir := filepath.Join(t.TempDir(), "old")
	oldExisting := filepath.Join(oldLoraDir, "keep_old.safetensors")
	if err := os.MkdirAll(oldLoraDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(oldExisting, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	stalePath := filepath.Join(oldLoraDir, "stale_deleted.safetensors")

	cfg := core.DefaultConfig()
	cfg.Settings = f.settings()
	cfg.Settings.TelaExe = filepath.Join(f.work, "bin", "tela.exe")
	cfg.Settings.Language = "zh"
	cfg.Settings.ModelPaths = map[string]string{
		"keep_old.safetensors":      oldExisting,
		"stale_deleted.safetensors": stalePath,
	}
	cfg.UI.Mode = modeFL
	cfg.UI.Size = "1280x704"
	cfg.UI.Frames = "22"
	cfg.UI.Seed = 777
	if err := core.SaveConfig(cfgPath, cfg); err != nil {
		t.Fatal(err)
	}

	// Simulate Settings dialog "Recursive Model Scan" worker + completion.
	aCfg := core.LoadConfig(cfgPath)
	baseModelPaths := make(map[string]string, len(aCfg.Settings.ModelPaths))
	for k, v := range aCfg.Settings.ModelPaths {
		baseModelPaths[k] = v
	}
	res := core.ScanModelRoots([]string{f.ext}, nil)
	merged := core.MergeModelPaths(baseModelPaths, res.Found)
	sForLink := aCfg.Settings
	sForLink.ModelPaths = merged
	core.LinkDiscoveredModels(sForLink, merged)
	aCfg.Settings.ModelPaths = core.MergeModelPaths(aCfg.Settings.ModelPaths, merged)
	// Mirror saveConfig(a.cfgPath, a.cfg).
	if err := saveConfig(cfgPath, aCfg); err != nil {
		t.Fatal(err)
	}

	// Reload from disk (what Download missing models, render and serve will read).
	reloaded := core.LoadConfig(cfgPath)
	if reloaded.Settings.ModelPaths[core.ModelKey(checkpointRef2VA)] != f.ckptRef {
		t.Fatalf("Ref2VA not persisted: %+v", reloaded.Settings.ModelPaths)
	}
	if reloaded.Settings.ModelPaths[core.ModelKey(core.Int4Encoder)] != f.te {
		t.Fatalf("TE not persisted: %+v", reloaded.Settings.ModelPaths)
	}
	if _, ok := reloaded.Settings.ModelPaths["stale_deleted.safetensors"]; ok {
		t.Fatal("stale missing-file ModelPaths entry should have been dropped by MergeModelPaths")
	}
	if reloaded.Settings.ModelPaths[core.ModelKey("keep_old.safetensors")] != oldExisting {
		t.Fatal("existing unrelated ModelPaths entry must be kept")
	}
	if reloaded.Settings.WorkDir != f.work ||
		reloaded.Settings.ComfyModelsDir != f.comfy ||
		reloaded.Settings.Language != "zh" ||
		reloaded.Settings.TelaExe != filepath.Join(f.work, "bin", "tela.exe") {
		t.Fatalf("other settings fields were clobbered: %+v", reloaded.Settings)
	}
	if reloaded.UI.Mode != modeFL || reloaded.UI.Size != "1280x704" || reloaded.UI.Frames != "22" || reloaded.UI.Seed != 777 {
		t.Fatalf("UI fields were clobbered: %+v", reloaded.UI)
	}

	// Reloaded config must pass MissingAssets and render plans for all main modes without further saves.
	if miss := core.MissingAssets(reloaded.Settings, false, false, false, "", false, false); len(miss) != 0 {
		t.Fatalf("MissingAssets after reload must be empty: %+v", miss)
	}
	for _, mode := range []string{modeRef, modeFL, modeImg} {
		if _, err := buildPlan(reloaded.Settings, planInput{
			mode: mode, prompt: "p", size: "640x384", vram: "auto", frames: 22, seed: 1, audioMode: "none",
		}); err != nil {
			t.Fatalf("buildPlan(%s) from reloaded saved config: %v", mode, err)
		}
	}
}

func TestH3LoraMatchTokensCoverAllProfiles(t *testing.T) {
	tokens := core.H3LoraMatchTokens()
	for _, p := range h3LoraProfiles {
		want := strings.ToLower(strings.TrimSpace(p.Match))
		found := false
		for _, tok := range tokens {
			if tok == want {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("h3LoraProfiles Match %q missing from core.H3LoraMatchTokens() (%v)", p.Match, tokens)
		}
	}
}
