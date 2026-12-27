package core

import (
	"os"
	"path/filepath"
	"sort"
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
// of H3 text encoders / VAEs / DiT checkpoints / acceleration LoRAs) by filename
// alone, since a scattered ComfyUI install may put them in arbitrary nested
// folders. Non-catalog heuristic matches are restricted to strict H3
// .safetensors predicates so unrelated models (Qwen-Image, Flux, Wan, GGUF)
// are never misclassified or linked as H3 components.
func classifyCandidate(name string, kinds map[string]modelKind) (key string, info modelKind, ok bool) {
	key = ModelKey(name)
	if info, ok = kinds[key]; ok {
		return key, info, true
	}
	norm := normModelName(name)
	if !strings.HasSuffix(norm, ".safetensors") {
		return "", modelKind{}, false
	}
	switch {
	case isTextEncoderName(norm):
		return key, modelKind{subdir: "text_encoders"}, true
	case isVideoVAEName(norm), isAudioVAEName(norm), isImageVAEName(norm):
		return key, modelKind{subdir: "vae"}, true
	case isH3LoraName(norm):
		return key, modelKind{subdir: "loras"}, true
	case isH3DiTName(norm):
		return key, modelKind{subdir: "diffusion_models"}, true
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
// root cannot hang the UI forever. Duplicate basenames across roots are resolved
// deterministically (precision rank, then shallower depth, then path).
func ScanModelRoots(roots []string, onProgress func(dirs int)) ModelScanResult {
	res := ModelScanResult{Found: make(map[string]string)}
	kinds := catalogKinds()
	deadline := time.Now().Add(2 * time.Minute)
	const maxDirs = 200000

	cleanRoots := make([]string, 0, len(roots))
	for _, root := range roots {
		root = strings.TrimSpace(root)
		if root == "" || !DirExists(root) {
			continue
		}
		if absRoot, err := filepath.Abs(root); err == nil {
			root = absRoot
		}
		cleanRoots = append(cleanRoots, root)
	}
	sort.Strings(cleanRoots)

	for _, root := range cleanRoots {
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
			abs = filepath.Clean(abs)
			if existing, dup := res.Found[key]; dup {
				res.Found[key] = betterModelPath(existing, abs, false)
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
// whose files no longer exist. Keys are normalized via ModelKey and competing
// values for the same key are chosen deterministically by precision rank, then
// shallower path depth (src wins only an exact rank+depth tie).
func MergeModelPaths(dst, src map[string]string) map[string]string {
	fold := func(m map[string]string, into map[string]string) {
		for k, v := range m {
			v = strings.TrimSpace(v)
			if !FileExists(v) {
				continue
			}
			v = cleanAbsPath(v)
			nk := ModelKey(k)
			if prev, ok := into[nk]; ok {
				into[nk] = betterModelPath(prev, v, false)
			} else {
				into[nk] = v
			}
		}
	}
	dstBest := make(map[string]string, len(dst))
	fold(dst, dstBest)
	srcBest := make(map[string]string, len(src))
	fold(src, srcBest)

	out := make(map[string]string, len(dstBest)+len(srcBest))
	for k, v := range dstBest {
		out[k] = v
	}
	for k, sv := range srcBest {
		if dv, ok := out[k]; ok {
			out[k] = betterModelPath(dv, sv, true)
		} else {
			out[k] = sv
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// canonicalAliasFor returns a precision-compatible canonical link name for src
// ("" when no canonical alias is safe). Never labels FP16 VAEs as int8_convrot,
// NVFP4 encoders as int4, or Ref2VA weights as FL2VA.
func canonicalAliasFor(src string, info modelKind) string {
	base := filepath.Base(src)
	if info.canonical != "" {
		switch info.canonical {
		case VideoVAE, AudioVAE, Int4Encoder, NVFP4Encoder, CheckpointRef2VA, CheckpointFL2VA:
			// handled by precision-aware rules below
		default:
			return info.canonical
		}
	}
	switch {
	case isVideoVAEName(base) && videoVAERank(src) == 0:
		return VideoVAE
	case isAudioVAEName(base) && audioVAERank(src) == 0:
		return AudioVAE
	case isTextEncoderName(base) && tePrecisionRank(base) == 0:
		return Int4Encoder
	case isTextEncoderName(base) && tePrecisionRank(base) == 2:
		return NVFP4Encoder
	case isH3DiTName(base) && ditPrecisionRank(base) == 0:
		if fam, ok := h3DiTFamily(base); ok {
			return fam
		}
	}
	return ""
}

// LinkDiscoveredModels creates zero-extra-space NTFS hard links under
// <workDir>/models/<subdir>/ so that tela doctor (and bare-name lookups) can
// also find discovered weights by familiar filenames. It NEVER links into
// ComfyModelsDir and never copies weights: cross-volume or unsupported links
// are skipped, and ModelPaths + absolute CLI args cover those cases.
// Already-existing targets (including prior links) are left alone silently so
// re-running is idempotent.
func LinkDiscoveredModels(s Settings, found map[string]string) (linked, skipped []string) {
	if strings.TrimSpace(s.WorkDir) == "" || len(found) == 0 {
		return nil, nil
	}
	kinds := catalogKinds()
	keys := make([]string, 0, len(found))
	for k := range found {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	seenSrc := make(map[string]bool)
	seenLinked := make(map[string]bool)
	seenSkipped := make(map[string]bool)

	for _, k := range keys {
		src := strings.TrimSpace(found[k])
		if src == "" || !FileExists(src) {
			continue
		}
		src = cleanAbsPath(src)
		srcKey := strings.ToLower(src)
		if seenSrc[srcKey] {
			continue
		}
		seenSrc[srcKey] = true

		_, info, ok := classifyCandidate(filepath.Base(src), kinds)
		if !ok || info.subdir == "" || filepath.Base(info.subdir) != info.subdir {
			continue
		}
		dir := filepath.Join(s.ModelsDir(), info.subdir)
		base := filepath.Base(src)

		var names []string
		addName := func(n string) {
			n = strings.TrimSpace(n)
			if n == "" || filepath.Base(n) != n {
				return
			}
			for _, existing := range names {
				if strings.EqualFold(existing, n) {
					return
				}
			}
			names = append(names, n)
		}
		addName(base)
		if alias := canonicalAliasFor(src, info); alias != "" {
			addName(alias)
		}

		anyFailed := false
		for _, name := range names {
			target := filepath.Join(dir, name)
			if samePath(target, src) || FileExists(target) {
				continue
			}
			if err := os.MkdirAll(dir, 0o755); err != nil {
				anyFailed = true
				break
			}
			if err := os.Link(src, target); err != nil {
				anyFailed = true
				continue
			}
			if !seenLinked[target] {
				seenLinked[target] = true
				linked = append(linked, target)
			}
		}
		if anyFailed && !seenSkipped[src] {
			seenSkipped[src] = true
			skipped = append(skipped, src)
		}
	}
	sort.Strings(linked)
	sort.Strings(skipped)
	return linked, skipped
}
