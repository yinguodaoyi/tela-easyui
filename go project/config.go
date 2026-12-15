package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Settings are machine level paths, edited in the settings dialog.
type Settings struct {
	ComfyModelsDir string `json:"comfyModelsDir"` // read-only ComfyUI models root
	WorkDir        string `json:"workDir"`        // tela home: bin/, models/, cache/
	OutputDir      string `json:"outputDir"`      // rendered videos
	TelaExe        string `json:"telaExe,omitempty"`
	Language       string `json:"language"` // "en" (default) or "zh"
}

func defaultSettings() Settings {
	// Portable by default: when the exe sits next to bin\tela.exe (e.g. D:\tela),
	// that folder becomes the work dir, so the whole folder can be copied elsewhere.
	exeDir := ""
	if exe, err := os.Executable(); err == nil {
		exeDir = filepath.Dir(exe)
	}
	work := `D:\tela`
	if exeDir != "" && fileExists(filepath.Join(exeDir, "bin", "tela.exe")) {
		work = exeDir
	}

	// ComfyUI weights: env first, then the common local install, then a bundled
	// models folder next to the exe (fully portable setup).
	comfy := strings.TrimSpace(os.Getenv("COMFYUI_MODELS"))
	if comfy == "" {
		const localComfy = `D:\Comfy-Desktop\ComfyUI-Shared\models`
		if dirExists(localComfy) {
			comfy = localComfy
		} else if exeDir != "" && dirExists(filepath.Join(exeDir, "models")) {
			comfy = filepath.Join(exeDir, "models")
		}
	}
	return Settings{
		ComfyModelsDir: comfy,
		WorkDir:        work,
		OutputDir:      filepath.Join(work, "outputs"),
		Language:       string(langEN),
	}
}

func (s Settings) exePath() string {
	if strings.TrimSpace(s.TelaExe) != "" {
		return s.TelaExe
	}
	return filepath.Join(s.WorkDir, "bin", "tela.exe")
}

func (s Settings) modelsDir() string { return filepath.Join(s.WorkDir, "models") }
func (s Settings) cacheDir() string  { return filepath.Join(s.WorkDir, "cache") }
func (s Settings) spillDir() string  { return filepath.Join(s.WorkDir, "cache", "spill") }

// env merges the paths above into the current process environment.
func (s Settings) env() []string {
	env := os.Environ()
	env = setEnv(env, "COMFYUI_MODELS", s.ComfyModelsDir)
	env = setEnv(env, "TELA_MODELS", s.modelsDir())
	env = setEnv(env, "TELA_CACHE", s.cacheDir())
	env = setEnv(env, "TELA_SPILL_DIR", s.spillDir())
	env = setEnv(env, "TELA_OUTPUT_DIR", s.OutputDir)
	env = setEnv(env, "NO_COLOR", "1")
	env = setEnv(env, "TELA_PREVIEW", "off")
	return env
}

func setEnv(env []string, key, value string) []string {
	prefix := key + "="
	for i, e := range env {
		if len(e) >= len(prefix) && strings.EqualFold(e[:len(prefix)], prefix) {
			env[i] = prefix + value
			return env
		}
	}
	return append(env, prefix+value)
}

// Per-tab form state, persisted so a restart keeps the last prompt and refs.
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

// ImgState is the still-image tab: reference pictures plus a prompt.
type ImgState struct {
	Images []string `json:"images"`
	Prompt string   `json:"prompt"`
}

type UIState struct {
	Ref          RefState `json:"ref"`
	FL           FLState  `json:"fl"`
	Img          ImgState `json:"img"`
	OutputPrefix string   `json:"outputPrefix"`
	Size         string   `json:"size"`
	Orientation  string   `json:"orientation"` // "auto" | "16:9" | "9:16" | "1:1"
	Vram         string   `json:"vram"`        // "auto" | "3gb" … "24gb"
	Frames       string   `json:"frames"`
	Seconds      string   `json:"seconds"`
	ByFrames     bool     `json:"byFrames"`
	Seed         int      `json:"seed"`
	Audio        bool     `json:"audio"`
	ExtraArgs    string   `json:"extraArgs"`
	RefLora      string   `json:"refLora"` // file name, "" = recommended, "none" = native 25 steps
	FLLora       string   `json:"flLora"`
}

func defaultUI() UIState {
	return UIState{
		OutputPrefix: "h3",
		Size:         "0.92mp",
		Orientation:  "auto",
		Vram:         "auto",
		Frames:       "73",
		Seconds:      "3",
		Seed:         -1,
		Audio:        true,
	}
}

type Config struct {
	Settings Settings `json:"settings"`
	UI       UIState  `json:"ui"`
}

func defaultConfig() Config {
	return Config{Settings: defaultSettings(), UI: defaultUI()}
}

func configFilePath() string {
	if exe, err := os.Executable(); err == nil {
		dir := filepath.Dir(exe)
		low := strings.ToLower(dir)
		// When started via "go run" the binary lives in a temp dir: keep config in cwd.
		if !strings.Contains(low, `\go-build`) && !strings.Contains(low, `\temp\`) {
			return filepath.Join(dir, "telah3-config.json")
		}
	}
	if wd, err := os.Getwd(); err == nil {
		return filepath.Join(wd, "telah3-config.json")
	}
	return "telah3-config.json"
}

func loadConfig(path string) Config {
	cfg := defaultConfig()
	if b, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(b, &cfg)
	}
	cfg.Settings = mergeSettings(cfg.Settings)
	cfg.UI = mergeUI(cfg.UI)
	return cfg
}

func mergeSettings(s Settings) Settings {
	d := defaultSettings()
	if strings.TrimSpace(s.ComfyModelsDir) == "" || !dirExists(s.ComfyModelsDir) {
		s.ComfyModelsDir = d.ComfyModelsDir
	}
	if strings.TrimSpace(s.WorkDir) == "" || !fileExists(filepath.Join(s.WorkDir, "bin", "tela.exe")) {
		// Green/portable usage: the exe may have been copied to another machine
		// or folder, in which case the old absolute paths no longer exist.
		if strings.TrimSpace(s.TelaExe) == "" || !fileExists(s.TelaExe) {
			s.WorkDir = d.WorkDir
			s.TelaExe = ""
		}
	}
	if strings.TrimSpace(s.OutputDir) == "" {
		s.OutputDir = filepath.Join(s.WorkDir, "outputs")
	}
	s.Language = string(normalizeLang(s.Language))
	return s
}

func mergeUI(u UIState) UIState {
	d := defaultUI()
	if strings.TrimSpace(u.OutputPrefix) == "" {
		u.OutputPrefix = d.OutputPrefix
	}
	if strings.TrimSpace(u.Size) == "" {
		u.Size = d.Size
	}
	if strings.TrimSpace(u.Frames) == "" {
		u.Frames = d.Frames
	}
	if strings.TrimSpace(u.Seconds) == "" {
		// Older configs only stored frames; show the matching duration.
		if n, err := strconv.Atoi(strings.TrimSpace(u.Frames)); err == nil {
			u.Seconds = formatSeconds(secondsForFrames(n))
		} else {
			u.Seconds = d.Seconds
		}
	}
	u.Ref.Images = padSlots(u.Ref.Images)
	u.Ref.Videos = padSlots(u.Ref.Videos)
	u.Ref.Audios = padSlots(u.Ref.Audios)
	u.FL.Images = padSlots(u.FL.Images)
	u.FL.Videos = padSlots(u.FL.Videos)
	u.FL.Audios = padSlots(u.FL.Audios)
	u.Img.Images = padSlots(u.Img.Images)
	u.Orientation = normalizeOrientation(u.Orientation)
	u.Vram = normalizeVram(u.Vram)
	return u
}

func padSlots(in []string) []string {
	out := make([]string, refSlotCount)
	copy(out, in)
	return out
}

func saveConfig(path string, cfg Config) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o644)
}

func fileExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

func dirExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}
