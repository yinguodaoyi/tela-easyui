package core

import "testing"

func TestDefaultLanguageAndOutputPrefix(t *testing.T) {
	if got := DefaultSettings().Language; got != "en" {
		t.Fatalf("default language = %q, want en", got)
	}
	ui := DefaultUI()
	if got := ui.OutputPrefix; got != "tela-easyui-" {
		t.Fatalf("default output prefix = %q, want tela-easyui-", got)
	}
	// First run should be quick/safe: low resolution and short duration.
	if ui.Size != "640x384" || ui.Seconds != "5" || ui.Frames != "121" {
		t.Fatalf("first-run defaults = size:%s seconds:%s frames:%s, want 640x384/5/121", ui.Size, ui.Seconds, ui.Frames)
	}
	// LoRA choice is intentionally not pinned in defaults; first run selects a
	// recommended local LoRA when one is present.
	if ui.RefLora != "" || ui.FLLora != "" {
		t.Fatalf("default LoRA choices should be empty, got ref=%q fl=%q", ui.RefLora, ui.FLLora)
	}
}

func TestLanguagePersistence(t *testing.T) {
	// A saved Chinese setting must survive config loading/merging.
	s := MergeSettings(Settings{Language: "zh-CN"})
	if got := s.Language; got != "zh" {
		t.Fatalf("merged language = %q, want zh", got)
	}
	// Missing or unknown values fall back to English.
	for _, v := range []string{"", "invalid"} {
		if got := NormalizeLanguage(v); got != "en" {
			t.Fatalf("NormalizeLanguage(%q) = %q, want en", v, got)
		}
	}
}

func TestOutputPrefixMerge(t *testing.T) {
	// Empty values get the new default; an explicitly saved prefix is preserved.
	if got := MergeUI(UIState{}).OutputPrefix; got != "tela-easyui-" {
		t.Fatalf("empty prefix merged to %q, want tela-easyui-", got)
	}
	const custom = "my-prefix-"
	if got := MergeUI(UIState{OutputPrefix: custom}).OutputPrefix; got != custom {
		t.Fatalf("saved prefix = %q, want %q", got, custom)
	}
}
