package main

import (
	"math"
	"strconv"
	"sync"
	"syscall"

	"github.com/lxn/walk"
	"github.com/lxn/win"
)

const (
	// referenceDPI is the 96 DPI baseline used by Walk's 96-DPI layout units.
	referenceDPI = 96
	// textScaleExponent follows Windows' sublinear text scaling curve: as the
	// display scale grows, text grows more slowly than controls and fixed-size
	// layout boxes (and larger text grows less than small text). Walk's NewFont
	// scales linearly with DPI, so we pre-compensate the point size to avoid
	// oversized/clipped text at 150% and 200%.
	textScaleExponent = 0.75
	minCalibratedPt   = 6
)

var (
	fontInitOnce  sync.Once
	cachedFontDPI int
)

var procGetDpiForSystem = syscall.NewLazyDLL("user32.dll").NewProc("GetDpiForSystem")

// initFontScale captures the system DPI after the process has been marked
// DPI-aware. All UI fonts are calibrated from this value.
func initFontScale() {
	fontInitOnce.Do(func() {
		cachedFontDPI = detectFontDPI()
	})
}

func detectFontDPI() int {
	if err := procGetDpiForSystem.Find(); err == nil {
		dpi, _, _ := procGetDpiForSystem.Call()
		if dpi >= 72 && dpi <= 1000 {
			return int(dpi)
		}
	}
	hdc := win.GetDC(0)
	if hdc != 0 {
		defer win.ReleaseDC(0, hdc)
		if dpi := int(win.GetDeviceCaps(hdc, win.LOGPIXELSY)); dpi >= 72 && dpi <= 1000 {
			return dpi
		}
	}
	return referenceDPI
}

func currentFontDPI() int {
	initFontScale()
	if cachedFontDPI <= 0 {
		return referenceDPI
	}
	return cachedFontDPI
}

// CalibratedFontPoint maps a 96-DPI point size to the integer point size that
// Walk should create at dpi so the resulting pixel height follows the Windows
// text scaling curve instead of linear DPI scaling.
//
// At 150% (144 dpi), 9pt maps to 8pt (16 px vs 18 px linear); at 200%
// (192 dpi), 9pt maps to 8pt (21 px vs 24 px linear). In 96-DPI layout units
// this keeps the font near 10.7 DIP instead of inflating to 12 DIP, preserving
// the proportion between text and fixed-width buttons/labels/cards.
func CalibratedFontPoint(basePt, dpi int) int {
	if basePt <= 0 {
		basePt = 9
	}
	if dpi <= 0 {
		dpi = referenceDPI
	}
	s := float64(dpi) / referenceDPI
	basePixels := float64(basePt) * referenceDPI / 72.0
	targetPixels := basePixels * math.Pow(s, textScaleExponent)
	point := int(math.Round(targetPixels * 72.0 / float64(dpi)))
	if point < minCalibratedPt {
		point = minCalibratedPt
	}
	return point
}

// CalibratedFontPixels returns the pixel height Walk's NewFont produces for
// basePt at dpi, i.e. round(CalibratedFontPoint * dpi / 72).
func CalibratedFontPixels(basePt, dpi int) int {
	if dpi <= 0 {
		dpi = referenceDPI
	}
	return int(math.Round(float64(CalibratedFontPoint(basePt, dpi)) * float64(dpi) / 72.0))
}

// preferredUIFontFamily returns a single CJK+Latin UI family so Chinese and
// ASCII text share identical metrics across all controls. Mixing Segoe UI
// Variable (Latin) with a CJK fallback produces inconsistent baseline/height
// jumps on high-DPI displays.
func preferredUIFontFamily() string {
	return "Microsoft YaHei UI"
}

// uiFont creates a cached, DPI-calibrated UI font. Walk caches Font instances
// globally, so these are process-owned and deliberately not disposed by
// individual forms (disposing a shared font would invalidate other windows).
func uiFont(basePt int, style walk.FontStyle) *walk.Font {
	f, err := walk.NewFont(preferredUIFontFamily(), CalibratedFontPoint(basePt, currentFontDPI()), style)
	if err != nil {
		return nil
	}
	return f
}

// uiMonoFont creates a DPI-calibrated monospace font for logs and path lists.
func uiMonoFont() *walk.Font {
	f, err := walk.NewFont("Consolas", CalibratedFontPoint(9, currentFontDPI()), 0)
	if err != nil {
		return nil
	}
	return f
}

// fontCalibrationInfo is logged at startup for diagnostics.
func fontCalibrationInfo() string {
	return "DPI=" + strconv.Itoa(currentFontDPI()) +
		" 9pt->" + strconv.Itoa(CalibratedFontPoint(9, currentFontDPI())) + "pt"
}
