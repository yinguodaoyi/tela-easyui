package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAppVersion(t *testing.T) {
	if appVersion == "" {
		t.Fatal("appVersion must not be empty")
	}
}

// withFakeSystemRoot hides the real Windows DLLs so the search only sees the
// files inside the temporary folder.
func withFakeSystemRoot(t *testing.T, dir string) {
	t.Helper()
	t.Setenv("SystemRoot", dir)
}

func TestMissingVCRuntimeResolvesShippedFiles(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	withFakeSystemRoot(t, dir)
	// A green package ships the runtime next to the engine.
	for _, dll := range vcRedistDLLs {
		if err := os.WriteFile(filepath.Join(bin, dll), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	s := Settings{WorkDir: dir, TelaExe: filepath.Join(bin, "tela.exe")}
	if miss := missingVCRuntime(s); len(miss) != 0 {
		t.Fatalf("expected no missing runtime, got %v", miss)
	}
	if hint := vcRuntimeHint(nil); hint != "" {
		t.Fatalf("no hint expected when nothing is missing, got %q", hint)
	}
}

func TestMissingVCRuntimeReportsAbsentFiles(t *testing.T) {
	dir := t.TempDir()
	withFakeSystemRoot(t, dir)
	s := Settings{WorkDir: dir, TelaExe: filepath.Join(dir, "bin", "tela.exe")}
	miss := missingVCRuntime(s)
	if len(miss) != len(vcRedistDLLs) {
		t.Fatalf("expected %d missing files, got %v", len(vcRedistDLLs), miss)
	}
	hint := vcRuntimeHint(miss)
	if hint == "" {
		t.Fatal("a hint must be shown when the runtime is missing")
	}
	for _, dll := range vcRedistDLLs {
		if !strings.Contains(hint, dll) {
			t.Errorf("hint %q does not mention %s", hint, dll)
		}
	}
}
