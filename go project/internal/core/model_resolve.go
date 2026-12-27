package core

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
)

// This file holds the single deterministic model/component resolver shared by:
//   - recursive model scan + ModelPaths persistence + hard links
//   - ModelPresent / MissingAssets ("Download missing models")
//   - FindModelFile / FindTextEncoder / HasModelMatching
//   - buildPlan (one-shot) and LocalBackend (serve) component CLI flags
//
// Invariant: whatever ModelPresent / MissingAssets treats as present must also
// resolve to explicit absolute paths for both render and serve, cross-drive
// included.

func normModelName(name string) string {
	base := strings.ToLower(filepath.Base(strings.TrimSpace(name)))
	return strings.ReplaceAll(base, "-", "_")
}

func cleanAbsPath(p string) string {
	p = filepath.Clean(strings.TrimSpace(p))
	if abs, err := filepath.Abs(p); err == nil {
		return abs
	}
	return p
}

// ---------------------------------------------------------------------------
// Filename predicates (normalized basename only, .safetensors required)
// ---------------------------------------------------------------------------

func isTextEncoderName(name string) bool {
	n := normModelName(name)
	if !strings.HasSuffix(n, ".safetensors") {
		return false
	}
	if !strings.Contains(n, "qwen3vl") || !strings.Contains(n, "minimax") {
		return false
	}
	for _, bad := range []string{"vae", "lora", "diffusion", "checkpoint", "image_vae"} {
		if strings.Contains(n, bad) {
			return false
		}
	}
	return true
}

func isVideoVAEName(name string) bool {
	n := normModelName(name)
	return strings.HasSuffix(n, ".safetensors") &&
		strings.HasPrefix(n, "minimax_h3_video_vae") &&
		!strings.Contains(n, "lora")
}

func isAudioVAEName(name string) bool {
	n := normModelName(name)
	return strings.HasSuffix(n, ".safetensors") &&
		strings.HasPrefix(n, "minimax_h3_audio_vae") &&
		!strings.Contains(n, "lora")
}

func isImageVAEName(name string) bool {
	n := normModelName(name)
	if !strings.HasSuffix(n, ".safetensors") {
		return false
	}
	return strings.Contains(n, "minimax_h3_image_vae") ||
		strings.Contains(n, "ostris_h3_image_vae") ||
		strings.HasPrefix(n, "h3_image_vae")
}

// h3DiTFamily classifies H3 DiT diffusion checkpoints into the Ref2VA or FL2VA
// model family. Acceleration LoRAs, distillers, VAEs and adapters are excluded.
func h3DiTFamily(name string) (string, bool) {
	n := normModelName(name)
	if !strings.HasSuffix(n, ".safetensors") || !strings.Contains(n, "minimax_h3") {
		return "", false
	}
	for _, bad := range []string{
		"lora", "turbo", "4step", "8step", "anyflow", "pika", "dial",
		"vae", "relayvsr", "seedvr2", "lightx2v", "text_encoder",
	} {
		if strings.Contains(n, bad) {
			return "", false
		}
	}
	if strings.Contains(n, "ref2va") || strings.Contains(n, "ref2v") {
		return CheckpointRef2VA, true
	}
	if strings.Contains(n, "fl2va") || strings.Contains(n, "fl2v") || strings.Contains(n, "t2va") {
		return CheckpointFL2VA, true
	}
	if strings.Contains(n, "singularity") {
		return CheckpointRef2VA, true
	}
	return "", false
}

func isH3DiTName(name string) bool {
	_, ok := h3DiTFamily(name)
	return ok
}

var h3LoraMatchTokens = []string{
	"minimax_h3_ref2v_turbo_4step",
	"anyflow2_h3_ref2va_33b_4step",
	"pika_h3_flex_ref2va",
	"minimax_h3_fl2v_turbo_4step_v1.0_768p",
	"minimax_h3_fl2v_turbo_8step",
	"anyflow2_h3_t2va_33b_4step",
}

// H3LoraMatchTokens returns the LoRA filename tokens recognized by the scanner
// and download checks. A root-package test asserts parity with h3LoraProfiles.
func H3LoraMatchTokens() []string {
	return append([]string(nil), h3LoraMatchTokens...)
}

func loraTokenFor(name string) string {
	n := normModelName(name)
	for _, tok := range h3LoraMatchTokens {
		if strings.Contains(n, tok) {
			return tok
		}
	}
	return ""
}

func isH3LoraName(name string) bool {
	n := normModelName(name)
	if !strings.HasSuffix(n, ".safetensors") {
		return false
	}
	if loraTokenFor(n) != "" {
		return true
	}
	if !strings.Contains(n, "minimax_h3") || isH3DiTName(n) {
		return false
	}
	return strings.Contains(n, "turbo") || strings.Contains(n, "4step") || strings.Contains(n, "8step")
}

// ---------------------------------------------------------------------------
// Precision ranking
// ---------------------------------------------------------------------------

// tePrecisionRank ranks text encoders on the basename ONLY: int4/w4a8 (non-nvfp4)
// > int8/w8a8 > nvfp4 > other.
func tePrecisionRank(name string) int {
	base := normModelName(filepath.Base(name))
	switch {
	case strings.Contains(base, "nvfp4"):
		return 2
	case strings.Contains(base, "int4") || strings.Contains(base, "w4a8"):
		return 0
	case strings.Contains(base, "int8") || strings.Contains(base, "w8a8"):
		return 1
	default:
		return 3
	}
}

// ditPrecisionRank: int8 (non-int4) > int4/w4a8 > bf16/fp16/fp8 > nvfp4.
func ditPrecisionRank(name string) int {
	base := normModelName(filepath.Base(name))
	switch {
	case strings.Contains(base, "nvfp4"):
		return 3
	case strings.Contains(base, "int8") || strings.Contains(base, "w8a8"):
		return 0
	case strings.Contains(base, "w4a8") || strings.Contains(base, "int4") || strings.Contains(base, "w4a4"):
		return 1
	case strings.Contains(base, "bf16") || strings.Contains(base, "fp16") || strings.Contains(base, "fp8") ||
		strings.Contains(base, "f16") || strings.Contains(base, "fp32") || strings.Contains(base, "f32"):
		return 2
	default:
		return 2
	}
}

func audioVAERank(name string) int {
	base := normModelName(filepath.Base(name))
	if strings.Contains(base, "fp32") || (!strings.Contains(base, "int8") && !strings.Contains(base, "fp16") && !strings.Contains(base, "bf16")) {
		return 0
	}
	return 1
}

// ---------------------------------------------------------------------------
// Minimal safetensors header reader (8-byte LE length + JSON dtypes/keys)
// Cached by path+size+mtime; falls back gracefully for text stub files.
// ---------------------------------------------------------------------------

type stHeaderSummary struct {
	ok         bool
	tensors    int
	i8         int
	hasQWeight bool
}

type stHeaderCacheEntry struct {
	size    int64
	mtimeNs int64
	sum     stHeaderSummary
}

var stHeaderCache = struct {
	sync.Mutex
	m map[string]stHeaderCacheEntry
}{m: make(map[string]stHeaderCacheEntry)}

func readSTHeader(path string) stHeaderSummary {
	abs := cleanAbsPath(path)
	key := strings.ToLower(abs)
	st, err := os.Stat(abs)
	if err != nil || st.IsDir() {
		return stHeaderSummary{}
	}
	stHeaderCache.Lock()
	if e, hit := stHeaderCache.m[key]; hit && e.size == st.Size() && e.mtimeNs == st.ModTime().UnixNano() {
		stHeaderCache.Unlock()
		return e.sum
	}
	stHeaderCache.Unlock()

	sum := computeSTHeader(abs, st.Size())
	stHeaderCache.Lock()
	if len(stHeaderCache.m) > 4096 {
		stHeaderCache.m = make(map[string]stHeaderCacheEntry)
	}
	stHeaderCache.m[key] = stHeaderCacheEntry{size: st.Size(), mtimeNs: st.ModTime().UnixNano(), sum: sum}
	stHeaderCache.Unlock()
	return sum
}

func computeSTHeader(path string, fileSize int64) stHeaderSummary {
	if fileSize < 16 {
		return stHeaderSummary{}
	}
	f, err := os.Open(path)
	if err != nil {
		return stHeaderSummary{}
	}
	defer f.Close()

	var lenBuf [8]byte
	if _, err := f.ReadAt(lenBuf[:], 0); err != nil {
		return stHeaderSummary{}
	}
	hlen := binary.LittleEndian.Uint64(lenBuf[:])
	if hlen == 0 || hlen > 64<<20 || int64(hlen)+8 > fileSize {
		return stHeaderSummary{}
	}
	buf := make([]byte, hlen)
	if _, err := f.ReadAt(buf, 8); err != nil {
		return stHeaderSummary{}
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(buf, &raw); err != nil {
		return stHeaderSummary{}
	}
	sum := stHeaderSummary{}
	for k, v := range raw {
		if k == "__metadata__" {
			continue
		}
		var meta struct {
			Dtype string `json:"dtype"`
		}
		if err := json.Unmarshal(v, &meta); err != nil || meta.Dtype == "" {
			continue
		}
		sum.tensors++
		if meta.Dtype == "I8" {
			sum.i8++
		}
		if strings.HasSuffix(strings.ToLower(k), ".q_weight") {
			sum.hasQWeight = true
		}
	}
	sum.ok = sum.tensors > 0
	return sum
}

func videoVAEFP(path string) bool {
	if sum := readSTHeader(path); sum.ok {
		return sum.i8 == 0
	}
	n := normModelName(filepath.Base(path))
	if strings.Contains(n, "int8") {
		return false
	}
	for _, tag := range []string{"fp16", "bf16", "fp32", "fp8", "f16", "f32"} {
		if strings.Contains(n, tag) {
			return true
		}
	}
	return false
}

func videoVAERank(path string) int {
	if videoVAEFP(path) {
		return 1
	}
	return 0
}

func ditQuantValue(path string) string {
	n := normModelName(filepath.Base(path))
	switch {
	case strings.Contains(n, "nvfp4"):
		return "nvfp4"
	case strings.Contains(n, "w4a8") || strings.Contains(n, "int4") || strings.Contains(n, "w4a4"):
		return "w4a8"
	}
	if readSTHeader(path).hasQWeight {
		return "w4a8"
	}
	return ""
}

// ---------------------------------------------------------------------------
// Candidate enumeration over flat roots + ModelPaths values
// ---------------------------------------------------------------------------

func flatSubdirDirs(s Settings, subdir string) []string {
	var dirs []string
	if strings.TrimSpace(s.WorkDir) != "" {
		dirs = append(dirs, filepath.Join(s.ModelsDir(), subdir))
	}
	if strings.TrimSpace(s.ComfyModelsDir) != "" {
		dirs = append(dirs, filepath.Join(s.ComfyModelsDir, subdir))
	}
	return dirs
}

func modelSearchRootsText(s Settings) string {
	var dirs []string
	seen := make(map[string]bool)
	for _, sub := range []string{"text_encoders", "vae", "diffusion_models", "loras"} {
		for _, d := range flatSubdirDirs(s, sub) {
			k := strings.ToLower(filepath.Clean(d))
			if seen[k] {
				continue
			}
			seen[k] = true
			dirs = append(dirs, d)
		}
	}
	dirs = append(dirs, fmt.Sprintf("ModelPaths(%d entries)", len(s.ModelPaths)))
	return strings.Join(dirs, "; ")
}

type modelCandidate struct {
	path   string // clean abs path
	key    string // lower slash path (tie-break)
	base   string // normalized lowercase basename
	isFlat bool
}

func collectModelCandidates(s Settings, subdir string) []modelCandidate {
	byKey := make(map[string]modelCandidate)
	add := func(p string, flat bool) {
		if strings.TrimSpace(p) == "" || !FileExists(p) {
			return
		}
		abs := cleanAbsPath(p)
		k := strings.ToLower(filepath.ToSlash(abs))
		if existing, dup := byKey[k]; dup {
			if flat && !existing.isFlat {
				existing.isFlat = true
				byKey[k] = existing
			}
			return
		}
		byKey[k] = modelCandidate{path: abs, key: k, base: normModelName(abs), isFlat: flat}
	}
	for _, dir := range flatSubdirDirs(s, subdir) {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if e.IsDir() {
				continue
			}
			add(filepath.Join(dir, e.Name()), true)
		}
	}
	for _, p := range s.ModelPaths {
		add(p, false)
	}
	out := make([]modelCandidate, 0, len(byKey))
	for _, c := range byKey {
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].key < out[j].key })
	return out
}

func betterByOrder(cands []modelCandidate, less func(a, b modelCandidate) bool) string {
	if len(cands) == 0 {
		return ""
	}
	best := cands[0]
	for _, c := range cands[1:] {
		if less(c, best) {
			best = c
		}
	}
	return best.path
}

func tieLess(a, b modelCandidate) bool {
	if a.isFlat != b.isFlat {
		return a.isFlat
	}
	if da, db := depth(a.path), depth(b.path); da != db {
		return da < db
	}
	return a.key < b.key
}

// ---------------------------------------------------------------------------
// Component resolvers (used identically by presence checks and CLI builders)
// ---------------------------------------------------------------------------

func FindTextEncoder(s Settings) string {
	cands := collectModelCandidates(s, "text_encoders")
	filtered := cands[:0]
	for _, c := range cands {
		if isTextEncoderName(c.base) {
			filtered = append(filtered, c)
		}
	}
	return betterByOrder(filtered, func(a, b modelCandidate) bool {
		if ra, rb := tePrecisionRank(a.base), tePrecisionRank(b.base); ra != rb {
			return ra < rb
		}
		return tieLess(a, b)
	})
}

func findBestVideoVAE(s Settings) string {
	cands := collectModelCandidates(s, "vae")
	type rankedVAE struct {
		c   modelCandidate
		rnk int
	}
	var items []rankedVAE
	for _, c := range cands {
		if isVideoVAEName(c.base) {
			items = append(items, rankedVAE{c: c, rnk: videoVAERank(c.path)})
		}
	}
	bestIdx := -1
	for i := range items {
		if bestIdx == -1 {
			bestIdx = i
			continue
		}
		a, b := items[i], items[bestIdx]
		if a.rnk != b.rnk {
			if a.rnk < b.rnk {
				bestIdx = i
			}
			continue
		}
		if tieLess(a.c, b.c) {
			bestIdx = i
		}
	}
	if bestIdx >= 0 {
		return items[bestIdx].c.path
	}
	return ""
}

func FindVideoVAEDecode(s Settings) (string, bool) {
	p := findBestVideoVAE(s)
	return p, p != ""
}

func FindVideoVAEEnc(s Settings) (string, bool) {
	p := findBestVideoVAE(s)
	return p, p != ""
}

func FindAudioVAE(s Settings) string {
	cands := collectModelCandidates(s, "vae")
	filtered := cands[:0]
	for _, c := range cands {
		if isAudioVAEName(c.base) {
			filtered = append(filtered, c)
		}
	}
	return betterByOrder(filtered, func(a, b modelCandidate) bool {
		if ra, rb := audioVAERank(a.base), audioVAERank(b.base); ra != rb {
			return ra < rb
		}
		return tieLess(a, b)
	})
}

func FindImageVAE(s Settings) string {
	cands := collectModelCandidates(s, "vae")
	filtered := cands[:0]
	for _, c := range cands {
		if isImageVAEName(c.base) {
			filtered = append(filtered, c)
		}
	}
	return betterByOrder(filtered, func(a, b modelCandidate) bool { return tieLess(a, b) })
}

func isTokenizerDir(dir string) bool {
	if strings.TrimSpace(dir) == "" || !DirExists(dir) {
		return false
	}
	return FileExists(filepath.Join(dir, "vocab.json")) || FileExists(filepath.Join(dir, "tokenizer.json"))
}

func FindTokenizerDir(s Settings) string {
	var dirs []string
	if strings.TrimSpace(s.WorkDir) != "" {
		dirs = append(dirs, filepath.Join(s.WorkDir, "assets", "qwen2-tokenizer"))
	}
	if exe := strings.TrimSpace(s.ExePath()); exe != "" {
		exeDir := filepath.Dir(exe)
		dirs = append(dirs,
			filepath.Join(exeDir, "assets", "qwen2-tokenizer"),
			filepath.Join(exeDir, "..", "assets", "qwen2-tokenizer"),
		)
	}
	if self, err := os.Executable(); err == nil {
		selfDir := filepath.Dir(self)
		dirs = append(dirs,
			filepath.Join(selfDir, "assets", "qwen2-tokenizer"),
			filepath.Join(selfDir, "..", "assets", "qwen2-tokenizer"),
		)
	}
	if cwd, err := os.Getwd(); err == nil {
		dirs = append(dirs, filepath.Join(cwd, "assets", "qwen2-tokenizer"))
	}
	for _, d := range dirs {
		if isTokenizerDir(d) {
			return cleanAbsPath(d)
		}
	}
	return ""
}

// ---------------------------------------------------------------------------
// FindModelFile + HasModelMatching
// ---------------------------------------------------------------------------

func FindModelFile(s Settings, subdir, name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return ""
	}
	// Explicit absolute or path-like reference: never substitute another file.
	if filepath.IsAbs(name) || strings.ContainsAny(name, `/\`) {
		if FileExists(name) {
			return cleanAbsPath(name)
		}
		return ""
	}

	// Exact file name in flat roots (canonical link / direct placement).
	for _, dir := range flatSubdirDirs(s, subdir) {
		p := filepath.Join(dir, name)
		if FileExists(p) {
			return cleanAbsPath(p)
		}
	}

	// Exact canonical key in ModelPaths.
	if p := s.ModelPaths[ModelKey(name)]; p != "" && FileExists(p) {
		return cleanAbsPath(p)
	}

	// All ModelPaths values whose basename matches requested name (handles
	// hand-built maps with custom keys and casing differences).
	reqKey := ModelKey(name)
	var exactPaths []string
	for _, p := range s.ModelPaths {
		if ModelKey(p) == reqKey && FileExists(p) {
			exactPaths = append(exactPaths, cleanAbsPath(p))
		}
	}
	if len(exactPaths) > 0 {
		sort.Slice(exactPaths, func(i, j int) bool {
			return strings.ToLower(exactPaths[i]) < strings.ToLower(exactPaths[j])
		})
		return exactPaths[0]
	}

	// Family / component / LoRA-token fallback over all candidate sources.
	switch subdir {
	case "text_encoders":
		return FindTextEncoder(s)
	case "vae":
		normReq := normModelName(name)
		switch {
		case isVideoVAEName(normReq) || normReq == normModelName(VideoVAE):
			return findBestVideoVAE(s)
		case isAudioVAEName(normReq) || normReq == normModelName(AudioVAE):
			return FindAudioVAE(s)
		case isImageVAEName(normReq):
			return FindImageVAE(s)
		}
		return ""
	case "diffusion_models":
		fam, ok := h3DiTFamily(name)
		if !ok {
			return ""
		}
		normReq := normModelName(name)
		cands := collectModelCandidates(s, subdir)
		filtered := cands[:0]
		for _, c := range cands {
			if f, ok := h3DiTFamily(c.base); ok && f == fam {
				filtered = append(filtered, c)
			}
		}
		return betterByOrder(filtered, func(a, b modelCandidate) bool {
			ea, eb := a.base == normReq, b.base == normReq
			if ea != eb {
				return ea
			}
			if ra, rb := ditPrecisionRank(a.base), ditPrecisionRank(b.base); ra != rb {
				return ra < rb
			}
			return tieLess(a, b)
		})
	case "loras":
		tok := loraTokenFor(name)
		normReq := normModelName(name)
		cands := collectModelCandidates(s, subdir)
		filtered := cands[:0]
		for _, c := range cands {
			if c.base == normReq || (tok != "" && loraTokenFor(c.base) == tok) {
				filtered = append(filtered, c)
			}
		}
		return betterByOrder(filtered, func(a, b modelCandidate) bool {
			ea, eb := a.base == normReq, b.base == normReq
			if ea != eb {
				return ea
			}
			return tieLess(a, b)
		})
	}
	return ""
}

func matchModelPrefix(name, prefix string) bool {
	n := normModelName(name)
	p := strings.ReplaceAll(strings.ToLower(strings.TrimSpace(prefix)), "-", "_")
	if !strings.HasSuffix(n, ".safetensors") || p == "" {
		return false
	}
	stem := strings.TrimSuffix(p, ".safetensors")
	if !strings.HasPrefix(n, stem) {
		return false
	}
	switch {
	case strings.HasPrefix(stem, "minimax_h3_video_vae"):
		return isVideoVAEName(n)
	case strings.HasPrefix(stem, "minimax_h3_audio_vae"):
		return isAudioVAEName(n)
	case strings.HasPrefix(stem, "qwen3vl"):
		return isTextEncoderName(n)
	default:
		return true
	}
}

func HasModelMatching(s Settings, subdir, prefix string) bool {
	if hasModelMatchingInRoots(s, subdir, prefix) {
		return true
	}
	for _, p := range s.ModelPaths {
		if FileExists(p) && matchModelPrefix(filepath.Base(p), prefix) {
			return true
		}
	}
	return false
}

// ---------------------------------------------------------------------------
// ModelPaths precision/depth scoring helpers (used by scan & merge)
// ---------------------------------------------------------------------------

func modelPrecisionScore(path string) int {
	switch {
	case isTextEncoderName(path):
		return tePrecisionRank(path)
	case isVideoVAEName(path):
		return videoVAERank(path)
	case isAudioVAEName(path):
		return audioVAERank(path)
	case isH3DiTName(path):
		return ditPrecisionRank(path)
	default:
		return 0
	}
}

// betterModelPath picks the deterministic winner between two existing files
// competing for the same ModelPaths key: precision rank, then shallower depth,
// then (unless srcWinsTie) lexicographically smaller normalized path.
func betterModelPath(dstPath, srcPath string, srcWinsTie bool) string {
	if dstPath == "" {
		return srcPath
	}
	if srcPath == "" {
		return dstPath
	}
	if rd, rs := modelPrecisionScore(dstPath), modelPrecisionScore(srcPath); rd != rs {
		if rs < rd {
			return srcPath
		}
		return dstPath
	}
	if dd, ds := depth(dstPath), depth(srcPath); dd != ds {
		if ds < dd {
			return srcPath
		}
		return dstPath
	}
	if srcWinsTie {
		return srcPath
	}
	if strings.ToLower(filepath.ToSlash(srcPath)) < strings.ToLower(filepath.ToSlash(dstPath)) {
		return srcPath
	}
	return dstPath
}

// ---------------------------------------------------------------------------
// Component CLI args + serve session fingerprint
// ---------------------------------------------------------------------------

type ComponentOptions struct {
	CheckpointPath string // resolved checkpoint (used for DiT quant detection)
	NeedAudio      bool   // true when audio generation/encoding is requested
}

// BuildComponentArgs emits explicit absolute component paths so the engine
// never depends on flat-directory defaults or network lookups for weights we
// already found via recursive scan (cross-drive included).
func BuildComponentArgs(s Settings, opts ComponentOptions) ([]string, error) {
	searched := modelSearchRootsText(s)
	hint := componentMissingHint()

	te := FindTextEncoder(s)
	if te == "" {
		return nil, fmt.Errorf("text encoder not found (missing qwen3vl_32b_minimax_h3*.safetensors); searched: %s. %s",
			searched, hint)
	}
	dec, okDec := FindVideoVAEDecode(s)
	enc, okEnc := FindVideoVAEEnc(s)
	if !okDec || !okEnc || dec == "" || enc == "" {
		return nil, fmt.Errorf("video VAE not found (missing minimax_h3_video_vae*.safetensors); searched: %s. %s",
			searched, hint)
	}
	aud := FindAudioVAE(s)
	if aud == "" && opts.NeedAudio {
		return nil, fmt.Errorf("audio VAE not found (missing minimax_h3_audio_vae*.safetensors) which is required for audio output; searched: %s. %s",
			searched, hint)
	}

	args := []string{
		"--text-encoder", te,
		"--video-vae", enc,
		"--video-vae-decode", dec,
	}
	if aud != "" {
		args = append(args, "--audio-vae", aud)
	}
	if imgVAE := FindImageVAE(s); imgVAE != "" {
		args = append(args, "--image-vae", imgVAE)
	}
	if tok := FindTokenizerDir(s); tok != "" {
		args = append(args, "--tokenizer", tok)
	}

	// Repeatable --quant flags MUST be passed separately (comma-joined fails).
	if videoVAEFP(enc) {
		args = append(args, "--quant", "vae-video-enc=fp16")
	}
	if videoVAEFP(dec) {
		args = append(args, "--quant", "vae-video-dec=fp16")
	}
	if cp := strings.TrimSpace(opts.CheckpointPath); cp != "" && FileExists(cp) {
		if q := ditQuantValue(cp); q != "" {
			args = append(args, "--quant", "dit="+q)
		}
	}
	return args, nil
}

func componentMissingHint() string {
	return "Run Recursive Model Scan in Settings (or Download missing models). / 请在设置中执行“递归扫描并链接”（或“下载缺失模型”）。"
}

// ComponentFingerprint hashes the resolved component paths, model roots and
// ModelPaths so serve sessions restart when scan/settings change the weights
// that would be loaded.
func ComponentFingerprint(s Settings) string {
	h := sha256.New()
	writePart := func(label, val string) {
		_, _ = h.Write([]byte(label + "=" + strings.ToLower(filepath.ToSlash(strings.TrimSpace(val))) + "\n"))
	}
	te := FindTextEncoder(s)
	dec, _ := FindVideoVAEDecode(s)
	enc, _ := FindVideoVAEEnc(s)
	writePart("te", te)
	writePart("vae_dec", dec)
	writePart("vae_enc", enc)
	writePart("vae_aud", FindAudioVAE(s))
	writePart("vae_img", FindImageVAE(s))
	writePart("tok", FindTokenizerDir(s))
	writePart("work_models", s.ModelsDir())
	writePart("comfy_models", s.ComfyModelsDir)

	keys := make([]string, 0, len(s.ModelPaths))
	for k := range s.ModelPaths {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		writePart("mp:"+k, s.ModelPaths[k])
	}
	sum := h.Sum(nil)
	return hex.EncodeToString(sum[:8])
}
