package main

import "testing"

func TestCalibratedFontPointWindowsCurve(t *testing.T) {
	cases := []struct {
		basePt, dpi, wantPt, wantPx int
	}{
		{9, 96, 9, 12},    // 100%: 12 px
		{9, 120, 9, 15},   // 125%: 15 px (linear would be 15)
		{9, 144, 8, 16},   // 150%: 16 px (linear would be 18)
		{9, 168, 8, 19},   // 175%: 19 px (linear would be 21)
		{9, 192, 8, 21},   // 200%: 21 px (linear would be 24)
		{8, 144, 7, 14},   // small hint text stays smaller than body text
		{13, 144, 12, 24}, // title stays larger than body text
		{13, 192, 11, 29}, // title at 200%
	}
	for _, tc := range cases {
		got := CalibratedFontPoint(tc.basePt, tc.dpi)
		if got != tc.wantPt {
			t.Errorf("CalibratedFontPoint(%d, %d) = %dpt, want %dpt", tc.basePt, tc.dpi, got, tc.wantPt)
		}
		if px := CalibratedFontPixels(tc.basePt, tc.dpi); px != tc.wantPx {
			t.Errorf("CalibratedFontPixels(%d, %d) = %dpx, want %dpx", tc.basePt, tc.dpi, px, tc.wantPx)
		}
	}
}

func TestCalibratedFontMonotonicAndSublinear(t *testing.T) {
	for _, basePt := range []int{8, 9, 10, 11, 12, 13} {
		prevPx := 0
		prevPt := 1 << 30
		for _, dpi := range []int{96, 120, 144, 168, 192, 240} {
			px := CalibratedFontPixels(basePt, dpi)
			if px < prevPx {
				t.Fatalf("base %dpt: pixel height shrank at %d dpi (%d < %d)", basePt, dpi, px, prevPx)
			}
			prevPx = px
			// Walk's layout uses 96-DPI units: the calibrated point size alone
			// determines text height in those units, so it must never grow as
			// display scaling increases.
			pt := CalibratedFontPoint(basePt, dpi)
			if pt > prevPt {
				t.Fatalf("base %dpt: DIP font grew at %d dpi (%dpt > %dpt)", basePt, dpi, pt, prevPt)
			}
			prevPt = pt
		}
	}
}

func TestCalibratedFontEdgeInputs(t *testing.T) {
	if got := CalibratedFontPoint(0, 0); got <= 0 {
		t.Fatalf("default point size = %d", got)
	}
	if got := CalibratedFontPoint(6, 0); got != 6 {
		t.Fatalf("96 DPI 6pt = %dpt, want 6pt", got)
	}
	if got := CalibratedFontPoint(6, 384); got < minCalibratedPt {
		t.Fatalf("400%% 6pt = %dpt, below min", got)
	}
}
