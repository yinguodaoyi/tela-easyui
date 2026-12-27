package serve

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"telah3/internal/core"
)

func serveWriteStub(t *testing.T, root, rel string) string {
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

func serveFlagVal(args []string, flag string) (string, bool) {
	for i := 0; i+1 < len(args); i++ {
		if args[i] == flag {
			return args[i+1], true
		}
	}
	return "", false
}

func serveHasToken(args []string, tok string) bool {
	for _, a := range args {
		if a == tok {
			return true
		}
	}
	return false
}

func serveCrossDriveSettings(t *testing.T) (core.Settings, map[string]string) {
	t.Helper()
	root := t.TempDir()
	work := filepath.Join(root, "work")
	comfy := filepath.Join(root, "comfy-empty")
	for _, sub := range []string{"diffusion_models", "text_encoders", "vae"} {
		_ = os.MkdirAll(filepath.Join(work, "models", sub), 0o755)
	}
	_ = os.MkdirAll(comfy, 0o755)
	tokDir := filepath.Join(work, "assets", "qwen2-tokenizer")
	_ = os.MkdirAll(tokDir, 0o755)
	_ = os.WriteFile(filepath.Join(tokDir, "vocab.json"), []byte("{}"), 0o644)

	ext := filepath.Join(root, "other-drive", "messy", "nested")
	paths := map[string]string{
		"ckptFL":   serveWriteStub(t, ext, filepath.Join("diffusion_models", core.CheckpointFL2VA)),
		"ckptInt4": serveWriteStub(t, ext, "minimax-h3-ref2va-int4.safetensors"),
		"te":       serveWriteStub(t, ext, core.Int4Encoder),
		"vvae":     serveWriteStub(t, ext, core.VideoVAE),
		"av":       serveWriteStub(t, ext, core.AudioVAE),
		"fpVAE":    serveWriteStub(t, ext, "minimax_h3_video_vae_fp16.safetensors"),
		"lora":     serveWriteStub(t, ext, core.Lora4Step),
	}
	mp := map[string]string{
		core.ModelKey(core.CheckpointFL2VA): paths["ckptFL"],
		core.ModelKey(core.Int4Encoder):     paths["te"],
		core.ModelKey(core.VideoVAE):        paths["vvae"],
		core.ModelKey(core.AudioVAE):        paths["av"],
		core.ModelKey(core.Lora4Step):       paths["lora"],
	}
	return core.Settings{WorkDir: work, ComfyModelsDir: comfy, ModelPaths: mp}, paths
}

func TestBuildServeExtraArgsBaseStartFreeOffline(t *testing.T) {
	s, paths := serveCrossDriveSettings(t)
	args, err := buildServeExtraArgs(Options{Settings: s}, paths["ckptFL"], "")
	if err != nil {
		t.Fatalf("buildServeExtraArgs: %v", err)
	}
	if !serveHasToken(args, "--start-free") || !serveHasToken(args, "--offline") {
		t.Fatalf("serve must start with --start-free --offline: %v", args)
	}
	if v, ok := serveFlagVal(args, "--lora"); !ok || v != "none" {
		t.Fatalf("base serve must pass --lora none, got %q (ok=%v)", v, ok)
	}
	if _, ok := serveFlagVal(args, "--steps"); ok {
		t.Fatalf("serve startup must not force --steps: %v", args)
	}
	for flag, want := range map[string]string{
		"--text-encoder":     paths["te"],
		"--video-vae":        paths["vvae"],
		"--video-vae-decode": paths["vvae"],
		"--audio-vae":        paths["av"],
		"--tokenizer":        filepath.Join(s.WorkDir, "assets", "qwen2-tokenizer"),
	} {
		v, ok := serveFlagVal(args, flag)
		if !ok || v != want || !filepath.IsAbs(v) {
			t.Fatalf("%s = %q (ok=%v), want abs %q", flag, v, ok, want)
		}
	}

	// INT4 checkpoint adds dit=w4a8 via separate --quant pair.
	int4Args, err := buildServeExtraArgs(Options{Settings: s}, paths["ckptInt4"], "")
	if err != nil {
		t.Fatal(err)
	}
	hasW4A8 := false
	for i := 0; i+1 < len(int4Args); i++ {
		if int4Args[i] == "--quant" {
			if int4Args[i+1] == "dit=w4a8" {
				hasW4A8 = true
			} else if strings.Contains(int4Args[i+1], ",") {
				t.Fatalf("comma-joined --quant in %v", int4Args)
			}
		}
	}
	if !hasW4A8 {
		t.Fatalf("int4 checkpoint must emit --quant dit=w4a8: %v", int4Args)
	}
}

func TestBuildServeExtraArgsRequiresAudioVAEForServeCapabilities(t *testing.T) {
	s, paths := serveCrossDriveSettings(t)
	delete(s.ModelPaths, core.ModelKey(core.AudioVAE))
	_, err := buildServeExtraArgs(Options{Settings: s}, paths["ckptFL"], "")
	if err == nil || !strings.Contains(err.Error(), "audio VAE not found") {
		t.Fatalf("serve declares audio capability at startup, so missing audio VAE must fail fast: %v", err)
	}
}

func TestBuildServeExtraArgsLoRAKeepsKnotsWithoutForcedSteps(t *testing.T) {
	s, paths := serveCrossDriveSettings(t)
	knots := "1.0,0.8,0.5,0.0"
	opt := Options{
		Settings:    s,
		LoraWeight:  ":1.0",
		LoraSampler: "lcm",
		LoraShift:   "12/3",
		LoraKnots:   knots,
		LoraSteps:   6,
	}
	args, err := buildServeExtraArgs(opt, paths["ckptFL"], paths["lora"])
	if err != nil {
		t.Fatal(err)
	}
	if !serveHasToken(args, "--start-free") || !serveHasToken(args, "--offline") {
		t.Fatalf("LoRA serve also needs --start-free --offline: %v", args)
	}
	if v, _ := serveFlagVal(args, "--lora"); v != paths["lora"]+":1.0" {
		t.Fatalf("--lora = %q", v)
	}
	if v, _ := serveFlagVal(args, "--sampler"); v != "lcm" {
		t.Fatalf("--sampler = %q", v)
	}
	if v, _ := serveFlagVal(args, "--shift"); v != "12/3" {
		t.Fatalf("--shift = %q", v)
	}
	if v, _ := serveFlagVal(args, "--knots"); v != knots {
		t.Fatalf("--knots = %q", v)
	}
	if _, ok := serveFlagVal(args, "--steps"); ok {
		t.Fatalf("--steps must not be passed when knots are set: %v", args)
	}
}

func TestCheckpointModelIDAndServeResolution(t *testing.T) {
	s, paths := serveCrossDriveSettings(t)
	if got := checkpointModelID(paths["ckptInt4"]); got != "minimax-h3-ref2va-int4.safetensors" {
		t.Fatalf("checkpointModelID(abs) = %q, want bare basename", got)
	}
	if got := checkpointModelID(""); got != "minimax_h3_fl2va_pruned_int8_convrot.safetensors" {
		t.Fatalf("checkpointModelID(empty) = %q", got)
	}
	// resolveServeModelPath resolves a bare SessionKey checkpoint name via ModelPaths
	// even when modelsDir (flat --models folder) is empty.
	got := resolveServeModelPath(s, filepath.Join(s.WorkDir, "models"), "diffusion_models", core.CheckpointFL2VA)
	if got != paths["ckptFL"] {
		t.Fatalf("resolveServeModelPath via ModelPaths = %q, want %q", got, paths["ckptFL"])
	}
	// And HTTP model id for that resolved abs path is the bare filename.
	if id := checkpointModelID(got); id != core.CheckpointFL2VA {
		t.Fatalf("HTTP model id = %q, want %q", id, core.CheckpointFL2VA)
	}
}
