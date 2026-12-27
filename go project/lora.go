package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// loraOption is one entry of the acceleration-LoRA picker. File == "" means
// "no acceleration LoRA": the base checkpoint is sampled the slow native way.
type loraOption struct {
	File        string // file name inside models/loras (tela resolves it)
	Label       string
	Steps       int
	Shift       string
	Knots       string
	Sampler     string
	Weight      string // suffix appended to the --lora value, e.g. ":1.0"
	Recommended bool
	Native      bool
	Note        string
}

// loraProfile maps a known MiniMax-H3 LoRA family to the sampler schedule it
// was distilled for. Only files matching a profile for the active mode are
// offered, so unrelated Qwen/FLUX LoRAs never show up in the picker.
type loraProfile struct {
	Match       string // lower-case substring of the file name
	Mode        string // modeRef or modeFL
	LabelZH     string
	LabelEN     string
	Steps       int
	Shift       string
	Knots       string
	Sampler     string
	Weight      string
	Recommended bool
	NoteZH      string
	NoteEN      string
}

const pikaKnots = "1.0,0.972973,0.923077,0.8,0.571429,0.333333,0.0"

var h3LoraProfiles = []loraProfile{
	{
		Match:       "minimax_h3_ref2v_turbo_4step",
		Mode:        modeRef,
		LabelZH:     "4 步 Turbo v0.1（推荐）",
		LabelEN:     "4-step Turbo v0.1 (recommended)",
		Steps:       4,
		Shift:       "12/3",
		Sampler:     "euler",
		Weight:      ":1.0",
		Recommended: true,
		NoteZH:      "Ref2V 角色参考专用；4 步出片，速度最快。",
		NoteEN:      "Ref2V character-reference distiller; 4 steps, fastest.",
	},
	{
		Match:   "anyflow2_h3_ref2va_33b_4step",
		Mode:    modeRef,
		LabelZH: "AnyFlow 2.0 · 4 步",
		LabelEN: "AnyFlow 2.0 · 4-step",
		Steps:   4,
		Shift:   "12/3",
		Sampler: "euler",
		Weight:  ":1.0",
		NoteZH:  "Ref2V 角色参考专用的 4 步蒸馏 LoRA。",
		NoteEN:  "4-step distiller for Ref2V character references.",
	},
	{
		Match:   "pika_h3_flex_ref2va",
		Mode:    modeRef,
		LabelZH: "Pika Flex · 6 步",
		LabelEN: "Pika Flex · 6-step",
		Steps:   6,
		Shift:   "12/3",
		Knots:   pikaKnots,
		Sampler: "lcm",
		Weight:  ":1.0",
		NoteZH:  "Ref2V 角色参考专用的 6 步 LoRA，走 LCM 采样。",
		NoteEN:  "6-step Ref2V distiller sampled with LCM.",
	},
	{
		Match:   "minimax_h3_fl2v_turbo_4step_v1.0_768p",
		Mode:    modeFL,
		LabelZH: "4 步 Turbo v1.0 · 768p",
		LabelEN: "4-step Turbo v1.0 · 768p",
		Steps:   4,
		Shift:   "6/3",
		Knots:   knots4StepFL768,
		Sampler: "euler",
		Weight:  ":1.0",
		NoteZH:  "首尾帧 / 文生视频专用；4 步出片。按 1344×768 训练，768p 附近画质最好。",
		NoteEN:  "For first/last-frame and text-to-video; 4 steps. Trained at 1344×768, best near 768p.",
	},
	{
		Match:       "minimax_h3_fl2v_turbo_8step",
		Mode:        modeFL,
		LabelZH:     "8 步 Turbo v1.0（推荐）",
		LabelEN:     "8-step Turbo v1.0 (recommended)",
		Steps:       8,
		Shift:       "6/3",
		Knots:       knots8Step,
		Sampler:     "euler",
		Weight:      ":1.0",
		Recommended: true,
		NoteZH:      "首尾帧 / 文生视频专用；8 步出片。",
		NoteEN:      "For first/last-frame and text-to-video; 8 steps.",
	},
	{
		Match:   "anyflow2_h3_t2va_33b_4step",
		Mode:    modeFL,
		LabelZH: "AnyFlow 2.0 · 4 步",
		LabelEN: "AnyFlow 2.0 · 4-step",
		Steps:   4,
		Shift:   "12/3",
		Sampler: "euler",
		Weight:  ":1.0",
		NoteZH:  "首尾帧 / 文生视频专用的 4 步蒸馏 LoRA。",
		NoteEN:  "4-step distiller for first/last-frame and text-to-video.",
	},
}

// loraDirs returns the model roots scanned for LoRAs, work dir first.
func loraDirs(s Settings) []string {
	dirs := []string{filepath.Join(s.WorkDir, "models", "loras")}
	if strings.TrimSpace(s.ComfyModelsDir) != "" {
		dirs = append(dirs, filepath.Join(s.ComfyModelsDir, "loras"))
	}
	return dirs
}

// availableLoras lists acceleration LoRAs that are (a) present on disk and
// (b) made for the given mode. A "no acceleration" entry is always appended.
func availableLoras(s Settings, mode string) []loraOption {
	var out []loraOption
	seen := map[string]bool{}
	for _, dir := range loraDirs(s) {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(strings.ToLower(e.Name()), ".safetensors") {
				continue
			}
			key := strings.ToLower(e.Name())
			if seen[key] {
				continue
			}
			prof, ok := matchLoraProfile(key, mode)
			if !ok {
				continue
			}
			seen[key] = true
			out = append(out, loraOption{
				File:        e.Name(),
				Label:       L(prof.LabelZH, prof.LabelEN),
				Steps:       prof.Steps,
				Shift:       prof.Shift,
				Knots:       prof.Knots,
				Sampler:     prof.Sampler,
				Weight:      prof.Weight,
				Recommended: prof.Recommended,
				Note:        L(prof.NoteZH, prof.NoteEN),
			})
		}
	}
	// Include LoRAs discovered in arbitrary nested ComfyUI subfolders.
	// Sort ModelPaths values first so equal-basename dedupe is deterministic.
	mpPaths := make([]string, 0, len(s.ModelPaths))
	for _, p := range s.ModelPaths {
		mpPaths = append(mpPaths, p)
	}
	sort.Slice(mpPaths, func(i, j int) bool {
		return strings.ToLower(mpPaths[i]) < strings.ToLower(mpPaths[j])
	})
	for _, p := range mpPaths {
		if !fileExists(p) {
			continue
		}
		name := filepath.Base(p)
		key := strings.ToLower(name)
		if seen[key] {
			continue
		}
		prof, ok := matchLoraProfile(key, mode)
		if !ok {
			continue
		}
		seen[key] = true
		out = append(out, loraOption{
			File:        p,
			Label:       L(prof.LabelZH, prof.LabelEN),
			Steps:       prof.Steps,
			Shift:       prof.Shift,
			Knots:       prof.Knots,
			Sampler:     prof.Sampler,
			Weight:      prof.Weight,
			Recommended: prof.Recommended,
			Note:        L(prof.NoteZH, prof.NoteEN),
		})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Recommended != out[j].Recommended {
			return out[i].Recommended
		}
		if out[i].Steps != out[j].Steps {
			return out[i].Steps < out[j].Steps
		}
		return strings.ToLower(out[i].File) < strings.ToLower(out[j].File)
	})
	out = append(out, loraOption{
		File:    "",
		Label:   L("不使用加速 LoRA（25 步原生）", "No acceleration LoRA (native 25 steps)"),
		Steps:   25,
		Shift:   "6/3",
		Sampler: "euler",
		Native:  true,
		Note:    L("关闭蒸馏加速，按原生 25 步采样；更慢，但保留完整细节。", "Disables distillation and samples 25 native steps; slower, but keeps full detail."),
	})
	return out
}

func matchLoraProfile(name, mode string) (loraProfile, bool) {
	for _, p := range h3LoraProfiles {
		// Still images run on the FL2VA checkpoint, so the FL2V distillers
		// accelerate them exactly like ComfyUI's text-to-image graph does.
		if (p.Mode == mode || (mode == modeImg && p.Mode == modeFL)) && strings.Contains(name, p.Match) {
			return p, true
		}
	}
	return loraProfile{}, false
}

// resolveLora maps a persisted selection to an available option. An empty
// selection means "recommended"; a stale file name falls back safely.
func resolveLora(s Settings, mode, want string) loraOption {
	opts := availableLoras(s, mode)
	want = strings.TrimSpace(want)
	if strings.EqualFold(want, "none") {
		return opts[len(opts)-1]
	}
	for _, o := range opts {
		if o.File != "" && strings.EqualFold(o.File, want) {
			return o
		}
	}
	for _, o := range opts {
		if o.File != "" && o.Recommended {
			return o
		}
	}
	for _, o := range opts {
		if o.File != "" {
			return o
		}
	}
	return opts[len(opts)-1]
}

func loraShortName(o loraOption) string {
	if o.File == "" {
		return "none"
	}
	return o.File
}

// loraScheduleLine is the one-line summary shown under the picker.
func loraScheduleLine(o loraOption) string {
	if o.File == "" {
		return L("25 步原生 · shift 6/3 · euler · 最慢", "25 native steps · shift 6/3 · euler · slowest")
	}
	steps := fmt.Sprintf(L("%d 步", "%d steps"), o.Steps)
	return fmt.Sprintf("%s · shift %s · %s", steps, o.Shift, o.Sampler)
}

func (a *App) loraSelection(mode string) string {
	if mode == modeFL {
		return a.cfg.UI.FLLora
	}
	return a.cfg.UI.RefLora
}

// selectedLora resolves the persisted choice for the active mode.
func (a *App) selectedLora() loraOption {
	mode := a.mode()
	return resolveLora(a.cfg.Settings, mode, a.loraSelection(mode))
}

// rebuildLoraCombo repopulates the picker when the mode tab changes so only
// LoRAs that are both installed and compatible with that mode are listed.
func (a *App) rebuildLoraCombo() {
	if a.loraCombo == nil {
		return
	}
	mode := a.mode()
	opts := availableLoras(a.cfg.Settings, mode)
	sel := resolveLora(a.cfg.Settings, mode, a.loraSelection(mode))

	labels := make([]string, len(opts))
	cur := 0
	for i, o := range opts {
		labels[i] = o.Label
		if o.File == sel.File {
			cur = i
		}
	}
	a.loraOpts = opts
	a.syncingUI = true
	_ = a.loraCombo.SetModel(labels)
	a.loraCombo.SetCurrentIndex(cur)
	a.syncingUI = false
	a.updateLoraHint()
}

func (a *App) updateLoraHint() {
	if a.loraHint == nil {
		return
	}
	i := a.loraCombo.CurrentIndex()
	if i < 0 || i >= len(a.loraOpts) {
		return
	}
	o := a.loraOpts[i]
	text := loraScheduleLine(o)
	if o.Note != "" {
		text += " · " + o.Note
	}
	_ = a.loraHint.SetText(text)
	_ = a.loraHint.SetToolTipText(text)
	if o.File != "" {
		_ = a.loraCombo.SetToolTipText(o.File + "\n" + o.Note)
	} else {
		_ = a.loraCombo.SetToolTipText(o.Note)
	}
}

func (a *App) onLoraChanged() {
	if a.syncingUI || a.loraCombo == nil {
		return
	}
	i := a.loraCombo.CurrentIndex()
	if i < 0 || i >= len(a.loraOpts) {
		return
	}
	o := a.loraOpts[i]
	if a.mode() == modeFL {
		a.cfg.UI.FLLora = loraShortName(o)
	} else {
		a.cfg.UI.RefLora = loraShortName(o)
	}
	a.updateLoraHint()
}
