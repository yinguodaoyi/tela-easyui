package core

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

const (
	RelayVSRX2  = "relayvsr_x2_lightx2v_int8_convrot.safetensors"
	RelayVSRX4  = "relayvsr_x4_int8_convrot.safetensors"
	RelayVAEX2  = "relayvsr_flash_vae_x2_fp32.safetensors"
	RelayVAEX4  = "relayvsr_flash_vae_x4_fp32.safetensors"
	SeedVR2Int8 = "seedvr2_3b_int8_convrot.safetensors"
	SeedVR2VAE  = "seedvr2_ema_vae_fp16.safetensors"
)

type RenderPlan struct {
	Exe         string
	Args        []string
	Display     string
	OutPath     string
	PromptPath  string
	TempOutPath string
	Mode        string
}

type UpscaleRequest struct {
	InputPath string
	Mode      string
	Prefix    string
}

func FindUpscalerModel(s Settings, subdir, name string) string {
	for _, root := range []string{s.ComfyModelsDir, s.ModelsDir()} {
		if strings.TrimSpace(root) == "" {
			continue
		}
		p := filepath.Join(root, subdir, name)
		if FileExists(p) {
			return p
		}
	}
	return ""
}

// BuildUpscalePlan converts UI-independent values into the tela invocation.
// ffmpegPath is supplied by the platform adapter because it also performs the
// fixed-24-fps output normalization after tela completes.
func BuildUpscalePlan(s Settings, r UpscaleRequest, ffmpegPath string) (*RenderPlan, error) {
	exe := s.ExePath()
	if !FileExists(exe) {
		return nil, fmt.Errorf("tela executable not found: %s", exe)
	}
	if !FileExists(r.InputPath) {
		return nil, fmt.Errorf("choose a valid source video")
	}
	if strings.TrimSpace(s.OutputDir) == "" {
		return nil, fmt.Errorf("output folder is empty")
	}
	if strings.TrimSpace(ffmpegPath) == "" {
		return nil, fmt.Errorf("ffmpeg is required for fixed-24-fps output")
	}
	if err := os.MkdirAll(s.OutputDir, 0o755); err != nil {
		return nil, err
	}
	var model, vae, scale, quant string
	switch r.Mode {
	case "relayvsr-x2":
		model, vae, scale = RelayVSRX2, RelayVAEX2, "2"
	case "relayvsr-x4":
		model, vae, scale = RelayVSRX4, RelayVAEX4, "4"
	case "seedvr2-x2":
		model, vae, scale, quant = SeedVR2Int8, SeedVR2VAE, "2", ":quant=int8"
	case "seedvr2-x4":
		model, vae, scale, quant = SeedVR2Int8, SeedVR2VAE, "4", ":quant=int8"
	default:
		return nil, fmt.Errorf("invalid upscaler selection")
	}
	modelPath := FindUpscalerModel(s, "diffusion_models", model)
	vaePath := FindUpscalerModel(s, "vae", vae)
	if modelPath == "" || vaePath == "" {
		return nil, fmt.Errorf("upscaler model files are missing")
	}
	outPath, err := NextOutputPath(s.OutputDir, r.Prefix, ".mp4")
	if err != nil {
		return nil, err
	}
	tempPath := strings.TrimSuffix(outPath, filepath.Ext(outPath)) + fmt.Sprintf("-tela-%d.mp4", time.Now().UnixNano())
	modelSpec := modelPath + ":x" + scale + ":vae=" + vaePath + quant
	args := []string{"render", "--input", r.InputPath, "--upscaler", modelSpec, "-o", tempPath}
	return &RenderPlan{Exe: exe, Args: args, Display: joinCommand(exe, args), OutPath: outPath, TempOutPath: tempPath, Mode: "upscale"}, nil
}

func NextOutputPath(dir, prefix, ext string) (string, error) {
	if strings.TrimSpace(ext) == "" {
		ext = ".mp4"
	}
	prefix = SanitizePrefix(prefix)
	matcher := regexp.MustCompile(`(?i)^` + regexp.QuoteMeta(prefix) + `_(\d+)` + regexp.QuoteMeta(ext) + `$`)
	entries, err := os.ReadDir(dir)
	if err != nil && !os.IsNotExist(err) {
		return "", err
	}
	max := 0
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		var n int
		match := matcher.FindStringSubmatch(e.Name())
		if len(match) != 2 {
			continue
		}
		if _, err := fmt.Sscanf(match[1], "%d", &n); err == nil && n > max {
			max = n
		}
	}
	return filepath.Join(dir, fmt.Sprintf("%s_%04d%s", prefix, max+1, ext)), nil
}

var invalidPrefix = regexp.MustCompile(`[\\/:*?"<>|\x00-\x1f]`)

func SanitizePrefix(s string) string {
	s = strings.Trim(invalidPrefix.ReplaceAllString(strings.TrimSpace(s), "_"), " .")
	if len([]rune(s)) > 80 {
		s = string([]rune(s)[:80])
	}
	if s == "" {
		return "h3"
	}
	return s
}

func joinCommand(exe string, args []string) string {
	parts := make([]string, 0, len(args)+1)
	parts = append(parts, quoteArg(exe))
	for _, arg := range args {
		parts = append(parts, quoteArg(arg))
	}
	return strings.Join(parts, " ")
}

func quoteArg(s string) string {
	if s == "" {
		return `""`
	}
	if !strings.ContainsAny(s, " \t\"") {
		return s
	}
	s = strings.ReplaceAll(s, `"`, `\"`)
	return `"` + s + `"`
}
