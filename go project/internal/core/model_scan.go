package core

import (
	"os"
	"path/filepath"
	"strings"
	"time"
)

// ModelKey returns the normalized lookup key for a model filename.
func ModelKey(name string) string {
	return strings.ToLower(filepath.Base(strings.TrimSpace(name)))
}

type modelKind struct {
	subdir    string
	canonical string
}

func catalogKinds() map[string]modelKind {
	kinds := make(map[string]modelKind)
	add := func(subdir, name string) {
		kinds[ModelKey(name)] = modelKind{subdir: subdir, canonical: name}
	}
	for _, m := range append(ModelCatalog(false), ModelCatalog(true)...) {
		add(m.Kind, m.Name)
	}
	for _, m := range UpscaleModelCatalog("") {
		add(m.Kind, m.Name)
	}
	return kinds
}

// classifyCandidate recognizes known model files (and common ComfyUI variants
// of text encoders / VAEs / acceleration LoRAs) by filename alone, since a
// scattered ComfyUI install may put them in arbitrary nested folders.
func classifyCandidate(name string, kinds map[string]modelKind) (key string, info modelKind, ok bool) {
	key = ModelKey(name)
	if info, ok = kinds[key]; ok {
		return key, info, true
	}
	if !isModelExt(key) {
		return "", modelKind{}, false
	}
	switch {
	case strings.HasPrefix(key, "qwen3vl_32b_minimax_h3") || (strings.Contains(key, "minimax_h3") && strings.Contains(key, "text")):
		return key, modelKind{subdir: "text_encoders"}, true
	case strings.HasPrefix(key, "minimax_h3_video_vae"):
		return key, modelKind{subdir: "vae", canonical: VideoVAE}, true
	case strings.HasPrefix(key, "minimax_h3_audio_vae"):
		return key, modelKind{subdir: "vae", canonical: AudioVAE}, true
	case strings.Contains(key, "minimax_h3") && strings.Contains(key, "turbo") && strings.Contains(key, "lora"):
		return key, modelKind{subdir: "loras"}, true
	case strings.Contains(key, "minimax_h3") && (strings.Contains(key, "4step") || strings.Contains(key, "8step")):
		return key, modelKind{subdir: "loras"}, true
	}
	return "", modelKind{}, false
}

func isModelExt(name string) bool {
	for _, ext := range []string{".safetensors", ".ckpt", ".bin", ".gguf"} {
		if strings.HasSuffix(name, ext) {
			return true
		}
	}
	return false
}

var skipScanDirs = map[string]bool{
	"$recycle.bin":              true,
	"system volume information": true,
	"windows":                   true,
	"program files":             true,
	"program files (x86)":       true,
	"node_modules":              true,
	".git":                      true,
	"temp":                      true,
	"cache":                     true,
	"__pycache__":               true,
}

// ModelScanResult holds the outcome of a recursive model search.
type ModelScanResult struct {
	Found     map[string]string
	Dirs      int
	Truncated bool
}

// ScanModelRoots walks all subdirectories under roots and locates known model
// files by filename. It deliberately avoids following symlinks and skips system
// / cache directories, and stops after a generous budget so pointing at a drive
// root cannot hang the UI forever.
func ScanModelRoots(roots []string, onProgress func(dirs int)) ModelScanResult {
	res := ModelScanResult{Found: make(map[string]string)}
	kinds := catalogKinds()
	deadline := time.Now().Add(2 * time.Minute)
	const maxDirs = 200000

	for _, root := range roots {
		root = strings.TrimSpace(root)
		if root == "" || !DirExists(root) {
			continue
		}
		if absRoot, err := filepath.Abs(root); err == nil {
			root = absRoot
		}
		_ = filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			res.Dirs++
			if onProgress != nil && res.Dirs%200 == 0 {
				onProgress(res.Dirs)
			}
			if res.Dirs >= maxDirs || time.Now().After(deadline) {
				res.Truncated = true
				return filepath.SkipAll
			}
			if d.IsDir() {
				if path != root {
					low := strings.ToLower(d.Name())
					if skipScanDirs[low] || d.Type()&os.ModeSymlink != 0 {
						return filepath.SkipDir
					}
				}
				return nil
			}
			if d.Type()&os.ModeSymlink != 0 || !isModelExt(strings.ToLower(d.Name())) {
				return nil
			}
			key, _, ok := classifyCandidate(d.Name(), kinds)
			if !ok {
				return nil
			}
			abs, err := filepath.Abs(path)
			if err != nil {
				abs = path
			}
			if existing, dup := res.Found[key]; dup && depth(existing) <= depth(abs) {
				return nil
			}
			res.Found[key] = abs
			return nil
		})
	}
	return res
}

func depth(p string) int {
	return strings.Count(filepath.ToSlash(p), "/")
}

// MergeModelPaths merges newly discovered paths into dst, dropping entries
// whose files no longer exist.
func MergeModelPaths(dst, src map[string]string) map[string]string {
	out := make(map[string]string)
	for k, v := range dst {
		if FileExists(v) {
			out[ModelKey(k)] = v
		}
	}
	for k, v := range src {
		if FileExists(v) {
			out[ModelKey(k)] = v
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// LinkDiscoveredModels creates zero-extra-space NTFS hard links under
// <workDir>/models/<subdir>/ so that the unmodified tela engine (doctor,
// oneshot render, serve) can resolve scattered weights by their canonical bare
// names. The source folders are never modified. Cross-volume or unsupported
// links are skipped; ModelPaths + absolute CLI args cover those cases.
func LinkDiscoveredModels(s Settings, found map[string]string) (linked, skipped []string) {
	kinds := catalogKinds()
	for _, src := range found {
		if !FileExists(src) {
			continue
		}
		_, info, ok := classifyCandidate(filepath.Base(src), kinds)
		if !ok || info.subdir == "" {
			continue
		}
		name := info.canonical
		if name == "" {
			name = filepath.Base(src)
		}
		target := filepath.Join(s.ModelsDir(), info.subdir, name)
		if samePath(target, src) || FileExists(target) {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			skipped = append(skipped, src)
			continue
		}
		if err := os.Link(src, target); err != nil {
			skipped = append(skipped, src)
			continue
		}
		linked = append(linked, target)
	}
	return linked, skipped
}
