package core

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

const (
	CheckpointRef2VA = "minimax_h3_ref2va_pruned_int8_convrot.safetensors"
	CheckpointFL2VA  = "minimax_h3_fl2va_pruned_int8_convrot.safetensors"
	Lora8Step        = "minimax_h3_fl2v_turbo_8step_v1.0_comfyui_bf16.safetensors"
	Lora4Step        = "minimax_h3_ref2v_turbo_4step_v0.1_comfyui_bf16.safetensors"
	Lora4StepFL768   = "minimax_h3_fl2v_turbo_4step_v1.0_768p_comfyui_bf16.safetensors"
	Int4Encoder      = "qwen3vl_32b_minimax_h3_int4.safetensors"
	NVFP4Encoder     = "qwen3vl_32b_minimax_h3_nvfp4_awq.safetensors"
	VideoVAE         = "minimax_h3_video_vae_int8_convrot.safetensors"
	AudioVAE         = "minimax_h3_audio_vae_fp32.safetensors"
)

type ModelAsset struct {
	Kind, Name string
	Size       int64
	LabelZH    string
	LabelEN    string
	Optional   bool
	Upscaler   bool
	HFRepo     string
	HFPath     string
	MSRepo     string
	MSPath     string
}

func ModelCatalog(china bool) []ModelAsset {
	enc := ModelAsset{Kind: "text_encoders", Name: Int4Encoder, Size: 14725124160,
		LabelZH: "文本编码器（INT4，最省显存）", LabelEN: "Text encoder (INT4, lowest VRAM)",
		HFRepo: "sfumato-ai/MiniMax-H3-INT4", HFPath: "text_encoders/" + Int4Encoder,
		MSRepo: "Comfy-Org/MiniMax-H3", MSPath: "text_encoders/" + NVFP4Encoder}
	if china {
		enc.Name, enc.Size = NVFP4Encoder, 15687142551
		enc.LabelZH, enc.LabelEN = "文本编码器（NVFP4 AWQ，官方）", "Text encoder (NVFP4 AWQ, official)"
	}
	return []ModelAsset{
		{Kind: "diffusion_models", Name: CheckpointRef2VA, Size: 20970379616, LabelZH: "Ref2V 主模型（INT8，约 19.5 GB）", LabelEN: "Ref2V checkpoint (INT8, ~19.5 GB)", HFRepo: "Comfy-Org/MiniMax-H3", HFPath: "diffusion_models/" + CheckpointRef2VA, MSRepo: "Comfy-Org/MiniMax-H3", MSPath: "diffusion_models/" + CheckpointRef2VA},
		{Kind: "diffusion_models", Name: CheckpointFL2VA, Size: 20970379616, LabelZH: "FL2VA 主模型（INT8，约 19.5 GB）", LabelEN: "FL2VA checkpoint (INT8, ~19.5 GB)", HFRepo: "Comfy-Org/MiniMax-H3", HFPath: "diffusion_models/" + CheckpointFL2VA, MSRepo: "Comfy-Org/MiniMax-H3", MSPath: "diffusion_models/" + CheckpointFL2VA},
		enc,
		{Kind: "vae", Name: VideoVAE, Size: 2811065184, LabelZH: "视频 VAE（INT8）", LabelEN: "Video VAE (INT8)", HFRepo: "Comfy-Org/MiniMax-H3", HFPath: "vae/" + VideoVAE, MSRepo: "Comfy-Org/MiniMax-H3", MSPath: "vae/" + VideoVAE},
		{Kind: "vae", Name: AudioVAE, Size: 605254808, LabelZH: "音频 VAE（FP32）", LabelEN: "Audio VAE (FP32)", HFRepo: "Comfy-Org/MiniMax-H3", HFPath: "vae/" + AudioVAE, MSRepo: "Comfy-Org/MiniMax-H3", MSPath: "vae/" + AudioVAE},
		{Kind: "loras", Name: Lora4Step, Size: 1956193000, Optional: true, LabelZH: "Ref2V 4 步加速 LoRA", LabelEN: "Ref2V 4-step acceleration LoRA", HFRepo: "Comfy-Org/MiniMax-H3", HFPath: "loras/" + Lora4Step, MSRepo: "Comfy-Org/MiniMax-H3", MSPath: "loras/" + Lora4Step},
		{Kind: "loras", Name: Lora8Step, Size: 1956193000, Optional: true, LabelZH: "FL2V 8 步加速 LoRA", LabelEN: "FL2V 8-step acceleration LoRA", HFRepo: "Comfy-Org/MiniMax-H3", HFPath: "loras/" + Lora8Step, MSRepo: "Comfy-Org/MiniMax-H3", MSPath: "loras/" + Lora8Step},
		{Kind: "loras", Name: Lora4StepFL768, Size: 1956192992, Optional: true, LabelZH: "FL2V 4 步加速 LoRA（768p）", LabelEN: "FL2V 4-step acceleration LoRA (768p)", HFRepo: "Comfy-Org/MiniMax-H3", HFPath: "loras/" + Lora4StepFL768, MSRepo: "Comfy-Org/MiniMax-H3", MSPath: "loras/" + Lora4StepFL768},
	}
}

func UpscaleModelCatalog(selected string) []ModelAsset {
	assets := []ModelAsset{
		{Kind: "diffusion_models", Name: RelayVSRX2, Size: 5160000000, LabelZH: "RelayVSR x2 主模型", LabelEN: "RelayVSR x2 model", Upscaler: true, HFRepo: "Comfy-Org/RelayVSR", HFPath: "diffusion_models/" + RelayVSRX2, MSRepo: "Comfy-Org/RelayVSR", MSPath: "diffusion_models/" + RelayVSRX2},
		{Kind: "vae", Name: RelayVAEX2, Size: 128000000, LabelZH: "RelayVSR x2 VAE", LabelEN: "RelayVSR x2 VAE", Upscaler: true, HFRepo: "Comfy-Org/RelayVSR", HFPath: "vae/" + RelayVAEX2, MSRepo: "Comfy-Org/RelayVSR", MSPath: "vae/" + RelayVAEX2},
		{Kind: "diffusion_models", Name: RelayVSRX4, Size: 5160000000, LabelZH: "RelayVSR x4 主模型", LabelEN: "RelayVSR x4 model", Upscaler: true, HFRepo: "Comfy-Org/RelayVSR", HFPath: "diffusion_models/" + RelayVSRX4, MSRepo: "Comfy-Org/RelayVSR", MSPath: "diffusion_models/" + RelayVSRX4},
		{Kind: "vae", Name: RelayVAEX4, Size: 128000000, LabelZH: "RelayVSR x4 VAE", LabelEN: "RelayVSR x4 VAE", Upscaler: true, HFRepo: "Comfy-Org/RelayVSR", HFPath: "vae/" + RelayVAEX4, MSRepo: "Comfy-Org/RelayVSR", MSPath: "vae/" + RelayVAEX4},
		{Kind: "diffusion_models", Name: SeedVR2Int8, Size: 3220000000, LabelZH: "SeedVR2 3B INT8 主模型", LabelEN: "SeedVR2 3B INT8 model", Upscaler: true, HFRepo: "Comfy-Org/SeedVR2", HFPath: "diffusion_models/" + SeedVR2Int8, MSRepo: "Comfy-Org/SeedVR2", MSPath: "diffusion_models/" + SeedVR2Int8},
		{Kind: "vae", Name: SeedVR2VAE, Size: 478100000, LabelZH: "SeedVR2 VAE", LabelEN: "SeedVR2 VAE", Upscaler: true, HFRepo: "Comfy-Org/SeedVR2", HFPath: "vae/" + SeedVR2VAE, MSRepo: "Comfy-Org/SeedVR2", MSPath: "vae/" + SeedVR2VAE},
	}
	if selected == "" {
		return assets
	}
	var want []string
	switch selected {
	case "relayvsr-x2":
		want = []string{RelayVSRX2, RelayVAEX2}
	case "relayvsr-x4":
		want = []string{RelayVSRX4, RelayVAEX4}
	case "seedvr2-x2", "seedvr2-x4":
		want = []string{SeedVR2Int8, SeedVR2VAE}
	}
	out := make([]ModelAsset, 0, 2)
	for _, a := range assets {
		for _, n := range want {
			if a.Name == n {
				out = append(out, a)
				break
			}
		}
	}
	return out
}

func MissingAssets(s Settings, china, includeLoras, includeUpscalers bool, upscaleMode string, upscaleOnly, includeSelfTest bool) []ModelAsset {
	return missingAssetsBy(s, china, includeLoras, includeUpscalers, upscaleMode, upscaleOnly, includeSelfTest, false)
}

// DoctorUnrecognizedAssets returns required assets that are usable for generation
// (resolved via absolute/discovered paths) but not visible to tela doctor through
// normal model roots. This happens for cross-volume discovered models when a hard
// link could not be created.
func DoctorUnrecognizedAssets(s Settings, china, includeLoras, includeUpscalers bool, upscaleMode string, upscaleOnly, includeSelfTest bool) []ModelAsset {
	return missingAssetsBy(s, china, includeLoras, includeUpscalers, upscaleMode, upscaleOnly, includeSelfTest, true)
}

func missingAssetsBy(s Settings, china, includeLoras, includeUpscalers bool, upscaleMode string, upscaleOnly, includeSelfTest, doctorUnrecognized bool) []ModelAsset {
	var assets []ModelAsset
	if !upscaleOnly {
		assets = ModelCatalog(china)
	}
	if includeUpscalers {
		assets = append(assets, UpscaleModelCatalog(upscaleMode)...)
	}
	out := make([]ModelAsset, 0, len(assets)+1)
	for _, m := range assets {
		if m.Upscaler && !includeUpscalers || m.Optional && !includeLoras {
			continue
		}
		present := ModelPresent(s, m)
		if doctorUnrecognized {
			if present && !ModelDoctorVisible(s, m) {
				out = append(out, m)
			}
			continue
		}
		if !present {
			out = append(out, m)
		}
	}
	if includeSelfTest {
		t := ModelAsset{Kind: "test", Name: "h3-download-selftest.txt", Size: 12531, LabelZH: "下载器自检文件", LabelEN: "Downloader self-test file", HFRepo: "Comfy-Org/MiniMax-H3", HFPath: "README.md", MSRepo: "Comfy-Org/MiniMax-H3", MSPath: "README.md"}
		if doctorUnrecognized {
			// self-test file is not a generation model and not checked by doctor.
		} else if !FileExists(filepath.Join(s.WorkDir, "models", t.Kind, t.Name)) {
			out = append(out, t)
		}
	}
	return out
}

func ModelPresent(s Settings, m ModelAsset) bool {
	if m.Upscaler {
		return FindModelFile(s, m.Kind, m.Name) != ""
	}
	switch m.Kind {
	case "text_encoders":
		return FindTextEncoder(s) != ""
	case "vae":
		prefix := "minimax_h3_video_vae"
		if strings.Contains(strings.ToLower(m.Name), "audio") {
			prefix = "minimax_h3_audio_vae"
		}
		return HasModelMatching(s, "vae", prefix)
	}
	return FindModelFile(s, m.Kind, m.Name) != ""
}

// ModelDoctorVisible reports whether the asset is visible to tela doctor through
// the normal model roots (workDir/models and ComfyModelsDir). It intentionally
// ignores absolute ModelPaths discovered by recursive scans: those paths work for
// GUI generation, but doctor may not recognize them.
func ModelDoctorVisible(s Settings, m ModelAsset) bool {
	if m.Upscaler {
		return findModelFileInRoots(s, m.Kind, m.Name) != ""
	}
	switch m.Kind {
	case "text_encoders":
		return findTextEncoderInRoots(s) != ""
	case "vae":
		prefix := "minimax_h3_video_vae"
		if strings.Contains(strings.ToLower(m.Name), "audio") {
			prefix = "minimax_h3_audio_vae"
		}
		return hasModelMatchingInRoots(s, "vae", prefix)
	}
	return findModelFileInRoots(s, m.Kind, m.Name) != ""
}

func findModelFileInRoots(s Settings, subdir, name string) string {
	for _, root := range []string{s.ModelsDir(), s.ComfyModelsDir} {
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

func hasModelMatchingInRoots(s Settings, subdir, prefix string) bool {
	lowPrefix := strings.ToLower(prefix)
	for _, root := range []string{s.ModelsDir(), s.ComfyModelsDir} {
		entries, err := os.ReadDir(filepath.Join(root, subdir))
		if err != nil {
			continue
		}
		for _, e := range entries {
			if !e.IsDir() && strings.HasPrefix(strings.ToLower(e.Name()), lowPrefix) {
				return true
			}
		}
	}
	return false
}

func findTextEncoderInRoots(s Settings) string {
	for _, root := range []string{s.ModelsDir(), s.ComfyModelsDir} {
		entries, err := os.ReadDir(filepath.Join(root, "text_encoders"))
		if err != nil {
			continue
		}
		for _, e := range entries {
			n := strings.ToLower(e.Name())
			if !e.IsDir() && isTextEncoderName(n) {
				return filepath.Join(root, "text_encoders", e.Name())
			}
		}
	}
	return ""
}

func HasModelMatching(s Settings, subdir, prefix string) bool {
	lowPrefix := strings.ToLower(prefix)
	for _, root := range []string{s.ModelsDir(), s.ComfyModelsDir} {
		entries, err := os.ReadDir(filepath.Join(root, subdir))
		if err != nil {
			continue
		}
		for _, e := range entries {
			if !e.IsDir() && strings.HasPrefix(strings.ToLower(e.Name()), lowPrefix) {
				return true
			}
		}
	}
	for _, p := range s.ModelPaths {
		if strings.HasPrefix(strings.ToLower(filepath.Base(p)), lowPrefix) && FileExists(p) {
			return true
		}
	}
	return false
}

func FindModelFile(s Settings, subdir, name string) string {
	for _, root := range []string{s.ModelsDir(), s.ComfyModelsDir} {
		if strings.TrimSpace(root) == "" {
			continue
		}
		p := filepath.Join(root, subdir, name)
		if FileExists(p) {
			return p
		}
	}
	if p := s.ModelPaths[ModelKey(name)]; p != "" && FileExists(p) {
		return p
	}
	return ""
}

func isTextEncoderName(n string) bool {
	if !isModelExt(n) {
		return false
	}
	if !strings.Contains(n, "qwen3vl") && !strings.Contains(n, "text_encoder") && !strings.Contains(n, "text-encoder") {
		return false
	}
	for _, bad := range []string{"vae", "lora", "diffusion", "checkpoint"} {
		if strings.Contains(n, bad) {
			return false
		}
	}
	return true
}

func FindTextEncoder(s Settings) string {
	var candidates []string
	for _, root := range []string{s.ModelsDir(), s.ComfyModelsDir} {
		entries, err := os.ReadDir(filepath.Join(root, "text_encoders"))
		if err != nil {
			continue
		}
		for _, e := range entries {
			n := strings.ToLower(e.Name())
			if !e.IsDir() && isTextEncoderName(n) {
				candidates = append(candidates, filepath.Join(root, "text_encoders", e.Name()))
			}
		}
	}
	for _, p := range s.ModelPaths {
		n := strings.ToLower(filepath.Base(p))
		if isTextEncoderName(n) && FileExists(p) {
			candidates = append(candidates, p)
		}
	}
	rank := func(p string) int {
		n := strings.ToLower(p)
		switch {
		case strings.Contains(n, "int4"), strings.Contains(n, "w4a8"):
			return 0
		case strings.Contains(n, "int8"), strings.Contains(n, "w8a8"):
			return 1
		case strings.Contains(n, "nvfp4"):
			return 2
		}
		return 3
	}
	sort.SliceStable(candidates, func(i, j int) bool { return rank(candidates[i]) < rank(candidates[j]) })
	if len(candidates) > 0 {
		return candidates[0]
	}
	return ""
}

func AssetURL(m ModelAsset, china bool) string {
	if china {
		return "https://modelscope.cn/models/" + m.MSRepo + "/resolve/master/" + m.MSPath
	}
	return "https://huggingface.co/" + m.HFRepo + "/resolve/main/" + m.HFPath
}

func FindAria2(s Settings) string {
	var paths []string
	if exe, err := os.Executable(); err == nil {
		dir := filepath.Dir(exe)
		paths = append(paths, filepath.Join(dir, "aria2c.exe"), filepath.Join(dir, "bin", "aria2c.exe"))
	}
	paths = append(paths, filepath.Join(s.WorkDir, "bin", "aria2c.exe"))
	for _, p := range paths {
		if FileExists(p) {
			return p
		}
	}
	if p, err := exec.LookPath("aria2c"); err == nil {
		return p
	}
	return ""
}

func FindCurl() string {
	if p, err := exec.LookPath("curl"); err == nil {
		return p
	}
	root := os.Getenv("SystemRoot")
	if root == "" {
		root = `C:\Windows`
	}
	p := filepath.Join(root, "System32", "curl.exe")
	if FileExists(p) {
		return p
	}
	return ""
}

func HumanBytes(n int64) string {
	switch {
	case n >= 1<<30:
		return fmt.Sprintf("%.1f GB", float64(n)/(1<<30))
	case n >= 1<<20:
		return fmt.Sprintf("%.0f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.0f KB", float64(n)/(1<<10))
	}
	return fmt.Sprintf("%d B", n)
}
