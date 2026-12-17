package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFramesForSeconds(t *testing.T) {
	cases := []struct {
		sec    float64
		frames int
	}{
		{0.1, 5},
		{1, 22},
		{3, 73},
		{60, maxFramesH3},
		{120, maxFramesH3},
	}
	for _, c := range cases {
		n, dur := framesForSeconds(c.sec)
		if n != c.frames {
			t.Errorf("framesForSeconds(%v) = %d frames, want %d", c.sec, n, c.frames)
		}
		if err := validateFrames(n); err != nil {
			t.Errorf("framesForSeconds(%v) produced illegal frame count %d: %v", c.sec, n, err)
		}
		if c.sec <= maxSecondsH3 && dur > maxSecondsH3 {
			t.Errorf("duration %v exceeds cap", dur)
		}
	}
}

func TestValidateFrames(t *testing.T) {
	for _, ok := range []int{5, 22, 39, 56, 73, 1433} {
		if err := validateFrames(ok); err != nil {
			t.Errorf("validateFrames(%d) = %v, want nil", ok, err)
		}
	}
	for _, bad := range []int{4, 17, 23, 1434, 0} {
		if err := validateFrames(bad); err == nil {
			t.Errorf("validateFrames(%d) = nil, want error", bad)
		}
	}
}

func TestNextOutputPath(t *testing.T) {
	dir := t.TempDir()
	p, err := nextOutputPath(dir, "h3", ".mp4")
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(p) != "h3_0001.mp4" {
		t.Fatalf("first output = %q, want h3_0001.mp4", filepath.Base(p))
	}
	for _, name := range []string{"h3_0001.mp4", "h3_0007.mp4", "h3_0003.mp4", "other_0099.mp4", "h3_0004.txt"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	p, err = nextOutputPath(dir, "h3", ".mp4")
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(p) != "h3_0008.mp4" {
		t.Fatalf("next output = %q, want h3_0008.mp4", filepath.Base(p))
	}
}

func TestNextOutputPathStill(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"shot_0002.png", "shot_0005.png", "shot_0001.mp4"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	p, err := nextOutputPath(dir, "shot", ".png")
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(p) != "shot_0006.png" {
		t.Fatalf("still output = %q, want shot_0006.png", filepath.Base(p))
	}
	// Videos and stills number independently.
	p, err = nextOutputPath(dir, "shot", ".mp4")
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(p) != "shot_0002.mp4" {
		t.Fatalf("video output = %q, want shot_0002.mp4", filepath.Base(p))
	}
	if got := outputExt(true); got != ".png" {
		t.Errorf("outputExt(true) = %q", got)
	}
	if got := outputExt(false); got != ".mp4" {
		t.Errorf("outputExt(false) = %q", got)
	}
}

func TestSanitizePrefix(t *testing.T) {
	cases := map[string]string{
		"":        "h3",
		"  ":      "h3",
		"a/b:c*d": "a_b_c_d",
		"  ok  ":  "ok",
		"视频 test": "视频 test",
	}
	for in, want := range cases {
		if got := sanitizePrefix(in); got != want {
			t.Errorf("sanitizePrefix(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSplitArgs(t *testing.T) {
	got, err := splitArgs(`--seed -1 --framewise "a b" c`)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"--seed", "-1", "--framewise", "a b", "c"}
	if len(got) != len(want) {
		t.Fatalf("splitArgs = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("splitArgs = %v, want %v", got, want)
		}
	}
}
