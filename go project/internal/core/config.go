// Package core contains application data and behavior that does not depend on
// a particular UI toolkit. The Walk front end adapts controls to these types.
package core

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

type Settings struct {
	ComfyModelsDir string `json:"comfyModelsDir"`
	WorkDir        string `json:"workDir"`
	OutputDir      string `json:"outputDir"`
	TelaExe        string `json:"telaExe,omitempty"`
	Language       string `json:"language"`
}

func DefaultSettings() Settings {
	exeDir := ""
	if exe, err := os.Executable(); err == nil {
		exeDir = filepath.Dir(exe)
	}
	work := `D:\tela`
	if exeDir != "" && FileExists(filepath.Join(exeDir, "bin", "tela.exe")) {
		work = exeDir
	}
	comfy := strings.TrimSpace(os.Getenv("COMFYUI_MODELS"))
	if comfy == "" {
		const localComfy = `D:\Comfy-Desktop\ComfyUI-Shared\models`
		if DirExists(localComfy) {
			comfy = localComfy
		} else if exeDir != "" && DirExists(filepath.Join(exeDir, "models")) {
			comfy = filepath.Join(exeDir, "models")
		}
	}
	return Settings{ComfyModelsDir: comfy, WorkDir: work, OutputDir: filepath.Join(work, "outputs"), Language: "en"}
}

func (s Settings) ExePath() string {
	if strings.TrimSpace(s.TelaExe) != "" {
		return s.TelaExe
	}
	return filepath.Join(s.WorkDir, "bin", "tela.exe")
}

func (s Settings) ModelsDir() string { return filepath.Join(s.WorkDir, "models") }
func (s Settings) CacheDir() string  { return filepath.Join(s.WorkDir, "cache") }
func (s Settings) SpillDir() string  { return filepath.Join(s.WorkDir, "cache", "spill") }

func (s Settings) Env() []string {
	env := os.Environ()
	env = SetEnv(env, "COMFYUI_MODELS", s.ComfyModelsDir)
	env = SetEnv(env, "TELA_MODELS", s.ModelsDir())
	env = SetEnv(env, "TELA_CACHE", s.CacheDir())
	env = SetEnv(env, "TELA_SPILL_DIR", s.SpillDir())
	env = SetEnv(env, "TELA_OUTPUT_DIR", s.OutputDir)
	env = SetEnv(env, "NO_COLOR", "1")
	env = SetEnv(env, "TELA_PREVIEW", "off")
	return env
}

func SetEnv(env []string, key, value string) []string {
	prefix := key + "="
	for i, e := range env {
		if len(e) >= len(prefix) && strings.EqualFold(e[:len(prefix)], prefix) {
			env[i] = prefix + value
			return env
		}
	}
	return append(env, prefix+value)
}

type RefState struct {
	Images []string `json:"images"`
	Videos []string `json:"videos"`
	Audios []string `json:"audios"`
	Prompt string   `json:"prompt"`
}

type FLState struct {
	FirstFrame string   `json:"firstFrame"`
	LastFrame  string   `json:"lastFrame"`
	Images     []string `json:"images"`
	Videos     []string `json:"videos"`
	Audios     []string `json:"audios"`
	Prompt     string   `json:"prompt"`
}

type ImgState struct {
	Images []string `json:"images"`
	Prompt string   `json:"prompt"`
}

type UpscaleState struct {
	Input string `json:"input"`
	Mode  string `json:"mode"`
}

type UIState struct {
	Ref              RefState     `json:"ref"`
	FL               FLState      `json:"fl"`
	Img              ImgState     `json:"img"`
	OutputPrefix     string       `json:"outputPrefix"`
	PromptSavePrefix string       `json:"promptSavePrefix"`
	PromptSaveNext   int          `json:"promptSaveNext"`
	Size             string       `json:"size"`
	Orientation      string       `json:"orientation"`
	Vram             string       `json:"vram"`
	Frames           string       `json:"frames"`
	Seconds          string       `json:"seconds"`
	ByFrames         bool         `json:"byFrames"`
	Seed             int          `json:"seed"`
	Audio            bool         `json:"audio"`
	Mode             string       `json:"mode"`
	RefLora          string       `json:"refLora"`
	FLLora           string       `json:"flLora"`
	Upscale          UpscaleState `json:"upscale"`
}

func DefaultUI() UIState {
	return UIState{Mode: "image", OutputPrefix: "tela-easyui-", PromptSavePrefix: "prompt", PromptSaveNext: 1, Size: "0.92mp", Orientation: "auto", Vram: "auto", Frames: "73", Seconds: "3", Seed: -1, Audio: true, Upscale: UpscaleState{Mode: "relayvsr-x2"}}
}

type Config struct {
	Settings Settings `json:"settings"`
	UI       UIState  `json:"ui"`
}

func DefaultConfig() Config { return Config{Settings: DefaultSettings(), UI: DefaultUI()} }

func ConfigFilePath() string {
	if exe, err := os.Executable(); err == nil {
		dir := filepath.Dir(exe)
		low := strings.ToLower(dir)
		if !strings.Contains(low, `\go-build`) && !strings.Contains(low, `\temp\`) {
			return filepath.Join(dir, "telah3-config.json")
		}
	}
	if wd, err := os.Getwd(); err == nil {
		return filepath.Join(wd, "telah3-config.json")
	}
	return "telah3-config.json"
}

func LoadConfig(path string) Config {
	cfg := DefaultConfig()
	if b, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(b, &cfg)
	}
	cfg.Settings = MergeSettings(cfg.Settings)
	cfg.UI = MergeUI(cfg.UI)
	return cfg
}

func MergeSettings(s Settings) Settings {
	d := DefaultSettings()
	if strings.TrimSpace(s.ComfyModelsDir) == "" || !DirExists(s.ComfyModelsDir) {
		s.ComfyModelsDir = d.ComfyModelsDir
	}
	if strings.TrimSpace(s.WorkDir) == "" || !FileExists(filepath.Join(s.WorkDir, "bin", "tela.exe")) {
		if strings.TrimSpace(s.TelaExe) == "" || !FileExists(s.TelaExe) {
			s.WorkDir, s.TelaExe = d.WorkDir, ""
		}
	}
	if strings.TrimSpace(s.OutputDir) == "" {
		s.OutputDir = filepath.Join(s.WorkDir, "outputs")
	}
	s.Language = NormalizeLanguage(s.Language)
	return s
}

func MergeUI(u UIState) UIState {
	d := DefaultUI()
	switch u.Mode {
	case "image", "ref2v", "fl2va", "upscale":
	default:
		u.Mode = d.Mode
	}
	if strings.TrimSpace(u.OutputPrefix) == "" {
		u.OutputPrefix = d.OutputPrefix
	}
	u.PromptSavePrefix = SanitizePrefix(u.PromptSavePrefix)
	if u.PromptSavePrefix == "h3" && strings.TrimSpace(u.PromptSavePrefix) == "" {
		u.PromptSavePrefix = d.PromptSavePrefix
	}
	if strings.TrimSpace(u.PromptSavePrefix) == "" {
		u.PromptSavePrefix = d.PromptSavePrefix
	}
	if u.PromptSaveNext < 1 {
		u.PromptSaveNext = d.PromptSaveNext
	}
	if strings.TrimSpace(u.Size) == "" {
		u.Size = d.Size
	}
	if strings.TrimSpace(u.Frames) == "" {
		u.Frames = d.Frames
	}
	if strings.TrimSpace(u.Seconds) == "" {
		if n, err := strconv.Atoi(strings.TrimSpace(u.Frames)); err == nil {
			u.Seconds = FormatSeconds(SecondsForFrames(n))
		} else {
			u.Seconds = d.Seconds
		}
	}
	u.Ref.Images, u.Ref.Videos, u.Ref.Audios = PadSlots(u.Ref.Images), PadSlots(u.Ref.Videos), PadSlots(u.Ref.Audios)
	u.FL.Images, u.FL.Videos, u.FL.Audios = PadSlots(u.FL.Images), PadSlots(u.FL.Videos), PadSlots(u.FL.Audios)
	u.Img.Images = PadSlots(u.Img.Images)
	u.Orientation = NormalizeOrientation(u.Orientation)
	u.Vram = NormalizeVram(u.Vram)
	switch u.Upscale.Mode {
	case "relayvsr-x2", "relayvsr-x4", "seedvr2-x2", "seedvr2-x4":
	default:
		u.Upscale.Mode = d.Upscale.Mode
	}
	return u
}

func PadSlots(in []string) []string { out := make([]string, 5); copy(out, in); return out }

func SaveConfig(path string, cfg Config) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o644)
}

func FileExists(p string) bool { st, err := os.Stat(p); return err == nil && !st.IsDir() }
func DirExists(p string) bool  { st, err := os.Stat(p); return err == nil && st.IsDir() }

func NormalizeLanguage(s string) string {
	if strings.HasPrefix(strings.ToLower(strings.TrimSpace(s)), "zh") {
		return "zh"
	}
	return "en"
}

func NormalizeOrientation(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	switch s {
	case "16:9", "9:16", "1:1":
		return s
	}
	return "auto"
}

func NormalizeVram(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	switch s {
	case "3gb", "4gb", "6gb", "8gb", "12gb", "16gb", "24gb":
		return s
	default:
		return "auto"
	}
}

func SecondsForFrames(n int) float64 {
	if n <= 1 {
		return 0
	}
	return float64(n-1) / 24
}
func FormatSeconds(sec float64) string {
	return strings.TrimSuffix(strings.TrimSuffix(strconv.FormatFloat(sec, 'f', 1, 64), ".0"), ".") + "s"
}
