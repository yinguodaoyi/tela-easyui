package main

import (
	"strings"
	"testing"
)

func TestSizePresets(t *testing.T) {
	auto := sizePresets("auto")
	if len(auto) < 5 {
		t.Fatalf("expected several presets, got %d", len(auto))
	}
	seen := map[string]bool{}
	for _, p := range auto {
		if seen[p.Value] {
			t.Fatalf("duplicate preset value %q", p.Value)
		}
		seen[p.Value] = true
		if err := validateSize(p.Value); err != nil {
			t.Fatalf("preset %q fails validation: %v", p.Value, err)
		}
		if p.ZH == "" || p.EN == "" {
			t.Fatalf("preset %q lacks a label", p.Value)
		}
	}
	if !seen["0.92mp"] {
		t.Fatal("0.92mp preset missing")
	}
	for _, orient := range []string{"16:9", "9:16", "1:1"} {
		ps := sizePresets(orient)
		if len(ps) < 4 {
			t.Fatalf("orientation %s has too few presets: %d", orient, len(ps))
		}
		for _, p := range ps {
			if err := validateSize(p.Value); err != nil {
				t.Fatalf("preset %q (%s) fails validation: %v", p.Value, orient, err)
			}
		}
	}
}

func TestSizeLabelRoundTrip(t *testing.T) {
	defer func(l langCode) { appLang = l }(appLang)
	for _, lang := range []langCode{langEN, langZH} {
		appLang = lang
		for _, orient := range []string{"auto", "16:9", "9:16", "1:1"} {
			for _, p := range sizePresets(orient) {
				if got := resolveSizeValue(p.Label()); got != p.Value {
					t.Errorf("[%s/%s] resolveSizeValue(label %q) = %q, want %q", lang, orient, p.Label(), got, p.Value)
				}
				if got := sizeLabelForValue(p.Value, orient); got != p.Label() {
					t.Errorf("[%s/%s] sizeLabelForValue(%q) = %q, want label %q", lang, orient, p.Value, got, p.Label())
				}
			}
		}
		if got := resolveSizeValue(" 1200X704 "); got != "1200X704" {
			t.Errorf("custom size should pass through, got %q", got)
		}
	}
}

func TestDescribeSize(t *testing.T) {
	defer func(l langCode) { appLang = l }(appLang)
	appLang = langEN
	if got := describeSize("0.92mp"); !strings.Contains(got, "0.92MP") || !strings.Contains(got, "16:9") {
		t.Errorf("describeSize(0.92mp) = %q", got)
	}
	if got := describeSize("640x384"); got != "0.25MP" {
		t.Errorf("describeSize(640x384) = %q, want 0.25MP", got)
	}
}

func TestApplyOrientation(t *testing.T) {
	cases := []struct{ in, orient, want string }{
		{"0.92mp", "auto", "0.92mp"},
		{"0.92mp", "", "0.92mp"},
		{"1280x704", "16:9", "1280x704"}, // already landscape
		{"640x384", "16:9", "640x384"},
		{"1280x704", "9:16", "704x1280"}, // flip keeps the pixel area
		{"960x544", "9:16", "544x960"},
		{"736x1312", "16:9", "1312x736"},
		{"0.92mp", "16:9", "1280x704"},
		{"0.92mp", "9:16", "704x1280"},
		{"0.92mp", "1:1", "960x960"},
		{"960x960", "16:9", "1280x736"}, // square reshapes, area kept
		{"nonsense", "9:16", "nonsense"},
	}
	for _, c := range cases {
		got := applyOrientation(c.in, c.orient)
		if got != c.want {
			t.Errorf("applyOrientation(%q, %q) = %q, want %q", c.in, c.orient, got, c.want)
		}
	}
}

func TestApplyOrientationAlwaysValid(t *testing.T) {
	for _, size := range []string{"0.92mp", "1280x704", "960x544", "736x1312", "640x384"} {
		for _, o := range orientations() {
			got := applyOrientation(size, o.Value)
			if err := validateSize(got); err != nil {
				t.Errorf("applyOrientation(%q, %q) = %q fails validation: %v", size, o.Value, got, err)
			}
		}
	}
}

func TestOrientationRoundTrip(t *testing.T) {
	defer func(l langCode) { appLang = l }(appLang)
	for _, lang := range []langCode{langEN, langZH} {
		appLang = lang
		for _, o := range orientations() {
			if got := orientationValue(orientationLabel(o.Value)); got != o.Value {
				t.Errorf("[%s] orientation round trip %q -> %q", lang, o.Value, got)
			}
			if got := orientationValue(L(o.ZH, o.EN)); got != o.Value {
				t.Errorf("[%s] orientation label %q -> %q", lang, L(o.ZH, o.EN), got)
			}
		}
		if got := orientationValue(""); got != "auto" {
			t.Errorf("empty orientation = %q, want auto", got)
		}
	}
}

func TestVramArgs(t *testing.T) {
	if got := vramArgs("auto"); got != nil {
		t.Errorf("auto should pass no flag, got %v", got)
	}
	if got := vramArgs(""); got != nil {
		t.Errorf("empty should pass no flag, got %v", got)
	}
	got := vramArgs("8gb")
	if len(got) != 2 || got[0] != "--vram-budget" || got[1] != "8gb" {
		t.Errorf("vramArgs(8gb) = %v", got)
	}
	defer func(l langCode) { appLang = l }(appLang)
	for _, lang := range []langCode{langEN, langZH} {
		appLang = lang
		for _, b := range vramBudgets {
			if v := vramValueForLabel(vramLabelForValue(b.Value)); v != b.Value {
				t.Errorf("[%s] vram round trip %q -> %q", lang, b.Value, v)
			}
		}
	}
}

func TestSecondsTextBothLanguages(t *testing.T) {
	defer func(l langCode) { appLang = l }(appLang)
	for _, lang := range []langCode{langEN, langZH} {
		appLang = lang
		for _, in := range []string{"3", "3s", "3 秒", " 4.5 S "} {
			if _, err := parseSecondsText(in); err != nil {
				t.Errorf("[%s] parseSecondsText(%q): %v", lang, in, err)
			}
		}
		text := formatSeconds(2.5)
		if v, err := parseSecondsText(text); err != nil || v != 2.5 {
			t.Errorf("[%s] round trip %q -> %v, %v", lang, text, v, err)
		}
	}
}
