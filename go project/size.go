package main

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// sizePreset keeps the real tela value separate from the friendly label.
// "0.92mp" is special: tela inherits the aspect ratio (from <Video 1> on Ref2V,
// otherwise 16:9) and targets ~0.92 megapixels, so it cannot be replaced by a
// fixed WxH value without changing behaviour.
type sizePreset struct {
	Value string
	ZH    string
	EN    string
}

func (p sizePreset) Label() string { return L(p.ZH, p.EN) }

// sizePresets returns the resolution list for the given orientation. When an
// explicit orientation is selected the sizes are shown already shaped for it, so
// switching orientation keeps the same pixel-budget choices in the matching shape.
func sizePresets(orient string) []sizePreset {
	switch normalizeOrientation(orient) {
	case "16:9":
		return []sizePreset{
			{"640x384", "640x384 · 0.25MP 快速预览", "640x384 · 0.25MP fast preview"},
			{"960x544", "960x544 · 0.52MP", "960x544 · 0.52MP"},
			{"1024x576", "1024x576 · 0.59MP 576p", "1024x576 · 0.59MP 576p"},
			{"1280x704", "1280x704 · 0.90MP 720p", "1280x704 · 0.90MP 720p"},
			{"1536x864", "1536x864 · 1.33MP（高显存）", "1536x864 · 1.33MP (high VRAM)"},
			{"1920x1088", "1920x1088 · 2.09MP 1080p（高显存）", "1920x1088 · 2.09MP 1080p (high VRAM)"},
			{"2048x1152", "2048x1152 · 2.36MP 2K（高显存）", "2048x1152 · 2.36MP 2K (high VRAM)"},
		}
	case "9:16":
		return []sizePreset{
			{"384x640", "384x640 · 0.25MP 快速预览", "384x640 · 0.25MP fast preview"},
			{"544x960", "544x960 · 0.52MP", "544x960 · 0.52MP"},
			{"576x1024", "576x1024 · 0.59MP 576p", "576x1024 · 0.59MP 576p"},
			{"704x1280", "704x1280 · 0.90MP 720p", "704x1280 · 0.90MP 720p"},
			{"864x1536", "864x1536 · 1.33MP（高显存）", "864x1536 · 1.33MP (high VRAM)"},
			{"1088x1920", "1088x1920 · 2.09MP 1080p（高显存）", "1088x1920 · 2.09MP 1080p (high VRAM)"},
			{"1152x2048", "1152x2048 · 2.36MP 2K（高显存）", "1152x2048 · 2.36MP 2K (high VRAM)"},
		}
	case "1:1":
		return []sizePreset{
			{"704x704", "704x704 · 0.50MP", "704x704 · 0.50MP"},
			{"960x960", "960x960 · 0.92MP", "960x960 · 0.92MP"},
			{"1024x1024", "1024x1024 · 1.05MP", "1024x1024 · 1.05MP"},
			{"1280x1280", "1280x1280 · 1.64MP（高显存）", "1280x1280 · 1.64MP (high VRAM)"},
			{"1536x1536", "1536x1536 · 2.36MP 2K（高显存）", "1536x1536 · 2.36MP 2K (high VRAM)"},
		}
	default: // auto
		return []sizePreset{
			{"0.92mp", "≈1280x704（0.92MP，随参考比例）", "≈1280x704 (0.92MP, follows ref)"},
			{"640x384", "640x384 · 0.25MP 快速预览", "640x384 · 0.25MP fast preview"},
			{"960x544", "960x544 · 0.52MP 16:9", "960x544 · 0.52MP 16:9"},
			{"1024x576", "1024x576 · 0.59MP 16:9", "1024x576 · 0.59MP 16:9"},
			{"1280x704", "1280x704 · 0.90MP 16:9 720p", "1280x704 · 0.90MP 16:9 720p"},
			{"1536x864", "1536x864 · 1.33MP 16:9（高显存）", "1536x864 · 1.33MP 16:9 (high VRAM)"},
			{"1920x1088", "1920x1088 · 2.09MP 16:9 1080p（高显存）", "1920x1088 · 2.09MP 16:9 1080p (high VRAM)"},
			{"2048x1152", "2048x1152 · 2.36MP 16:9 2K（高显存）", "2048x1152 · 2.36MP 16:9 2K (high VRAM)"},
		}
	}
}

func sizePresetLabels(orient string) []string {
	presets := sizePresets(orient)
	out := make([]string, len(presets))
	for i, p := range presets {
		out[i] = p.Label()
	}
	return out
}

// allSizePresets is used for label/value matching regardless of the active
// orientation (so a saved value still resolves after an orientation switch).
func allSizePresets() []sizePreset {
	var out []sizePreset
	for _, o := range []string{"auto", "16:9", "9:16", "1:1"} {
		out = append(out, sizePresets(o)...)
	}
	return out
}

// resolveSizeValue maps a friendly label back to the value handed to tela.
// Unknown text (a custom WxH typed by the user) is returned unchanged.
func resolveSizeValue(text string) string {
	t := strings.TrimSpace(text)
	for _, p := range allSizePresets() {
		if strings.EqualFold(t, p.Label()) || strings.EqualFold(t, p.Value) {
			return p.Value
		}
	}
	// Labels are formatted as "<value> · ..."; accept the value prefix too.
	head := t
	if i := strings.IndexAny(t, " \t"); i > 0 {
		head = t[:i]
	}
	for _, p := range allSizePresets() {
		if strings.EqualFold(head, p.Value) {
			return p.Value
		}
	}
	return t
}

// sizeLabelForValue converts a persisted value into its display label for the
// given orientation. Falls back to any matching preset label, then the raw value.
func sizeLabelForValue(value, orient string) string {
	v := strings.TrimSpace(value)
	for _, p := range sizePresets(orient) {
		if strings.EqualFold(v, p.Value) {
			return p.Label()
		}
	}
	for _, p := range allSizePresets() {
		if strings.EqualFold(v, p.Value) {
			return p.Label()
		}
	}
	return v
}

// describeSize is used in tooltips and the command preview.
func describeSize(value string) string {
	v := strings.TrimSpace(value)
	if strings.EqualFold(v, "0.92mp") {
		return L("0.92MP：约 1280x704，比例跟随参考视频（默认 16:9），宽高取 32 的倍数",
			"0.92MP: ~1280x704, aspect follows the reference video (16:9 by default), rounded to 32")
	}
	if w, h, ok := parseSizeWH(v); ok {
		mp := float64(w*h) / 1e6
		return strings.TrimSuffix(strconv.FormatFloat(mp, 'f', 2, 64), "0") + "MP"
	}
	return v
}

func parseSizeWH(v string) (int, int, bool) {
	parts := strings.Split(strings.ToLower(strings.TrimSpace(v)), "x")
	if len(parts) != 2 {
		return 0, 0, false
	}
	w, err1 := strconv.Atoi(strings.TrimSpace(parts[0]))
	h, err2 := strconv.Atoi(strings.TrimSpace(parts[1]))
	if err1 != nil || err2 != nil {
		return 0, 0, false
	}
	return w, h, true
}

// --- orientation (landscape / portrait / square) -------------------------
//
// The resolution presets only fix the pixel budget; the orientation combo
// decides the shape. "auto" keeps tela's own behaviour (follow the reference
// video, 16:9 by default) and is the default so existing configs stay valid.

type orientation struct {
	Value string
	ZH    string
	EN    string
}

func orientations() []orientation {
	return []orientation{
		{"auto", "自动（跟随参考图，默认 16:9）", "Auto (follows reference, 16:9 default)"},
		{"16:9", "16:9 横屏", "16:9 landscape"},
		{"9:16", "9:16 竖屏", "9:16 portrait"},
		{"1:1", "1:1 方形", "1:1 square"},
	}
}

func orientationLabels() []string {
	os := orientations()
	out := make([]string, len(os))
	for i, o := range os {
		out[i] = L(o.ZH, o.EN)
	}
	return out
}

// orientationLabel maps a persisted value back to its combo label.
func orientationLabel(value string) string {
	v := strings.ToLower(strings.TrimSpace(value))
	for _, o := range orientations() {
		if strings.EqualFold(v, o.Value) || strings.EqualFold(v, L(o.ZH, o.EN)) {
			return L(o.ZH, o.EN)
		}
	}
	if v == "" {
		return L(orientations()[0].ZH, orientations()[0].EN)
	}
	return strings.TrimSpace(value)
}

// orientationValue maps a label (or a raw value) to the persisted value.
func orientationValue(text string) string {
	t := strings.ToLower(strings.TrimSpace(text))
	for _, o := range orientations() {
		if t == o.Value || t == strings.ToLower(L(o.ZH, o.EN)) {
			return o.Value
		}
	}
	return "auto"
}

func normalizeOrientation(value string) string {
	return orientationValue(value)
}

// orientationValueAt maps the combo index to the persisted value.
func orientationValueAt(i int) string {
	os := orientations()
	if i < 0 || i >= len(os) {
		return "auto"
	}
	return os[i].Value
}

// orientationIndex maps a persisted value back to its combo index.
func orientationIndex(value string) int {
	v := normalizeOrientation(value)
	for i, o := range orientations() {
		if o.Value == v {
			return i
		}
	}
	return 0
}

// aspectOf returns the width/height ratio of an orientation value.
func aspectOf(orient string) (float64, float64, bool) {
	switch strings.ToLower(strings.TrimSpace(orient)) {
	case "16:9":
		return 16, 9, true
	case "9:16":
		return 9, 16, true
	case "1:1":
		return 1, 1, true
	}
	return 0, 0, false
}

// shapeOf classifies a pixel size as landscape, portrait or square.
func shapeOf(w, h int) string {
	switch {
	case w > h:
		return "landscape"
	case w < h:
		return "portrait"
	default:
		return "square"
	}
}

func targetShape(orient string) string {
	aw, ah, ok := aspectOf(orient)
	if !ok {
		return ""
	}
	switch {
	case aw > ah:
		return "landscape"
	case aw < ah:
		return "portrait"
	default:
		return "square"
	}
}

func round32(n int) int {
	if n < 64 {
		n = 64
	}
	return int(math.Round(float64(n)/32)) * 32
}

// sizeForArea keeps the pixel budget of a preset and reshapes it to aw:ah.
func sizeForArea(area float64, aw, ah float64) string {
	if area <= 0 {
		return ""
	}
	w := math.Round(math.Sqrt(area * aw / ah))
	h := math.Round(math.Sqrt(area * ah / aw))
	return fmt.Sprintf("%dx%d", round32(int(w)), round32(int(h)))
}

func parseMegapixels(v string) (float64, bool) {
	s := strings.ToLower(strings.TrimSpace(v))
	if !strings.HasSuffix(s, "mp") {
		return 0, false
	}
	mp, err := strconv.ParseFloat(strings.TrimSuffix(s, "mp"), 64)
	if err != nil || mp <= 0 {
		return 0, false
	}
	return mp, true
}

// applyOrientation returns the size actually handed to tela: the preset keeps
// its pixel budget and is reshaped to the chosen orientation. A landscape
// preset flips to portrait (and back) instead of being recomputed, so
// "1280x704" + 9:16 becomes "704x1280" with exactly the same area.
func applyOrientation(value, orient string) string {
	v := strings.TrimSpace(value)
	o := normalizeOrientation(orient)
	aw, ah, ok := aspectOf(o)
	if !ok {
		return v
	}
	if w, h, ok := parseSizeWH(v); ok {
		shape := shapeOf(w, h)
		want := targetShape(o)
		switch shape {
		case want:
			return v // already the right shape: keep the exact preset
		case "landscape", "portrait":
			if (shape == "landscape" && want == "portrait") || (shape == "portrait" && want == "landscape") {
				return fmt.Sprintf("%dx%d", h, w) // same area, flipped
			}
		}
		return sizeForArea(float64(w*h), aw, ah)
	}
	if mp, ok := parseMegapixels(v); ok {
		return sizeForArea(mp*1e6, aw, ah)
	}
	return v
}

// effectiveSize resolves the combo text (label or raw value) plus the chosen
// orientation into the value passed to tela.
func effectiveSize(sizeText, orient string) string {
	return applyOrientation(resolveSizeValue(sizeText), orient)
}
