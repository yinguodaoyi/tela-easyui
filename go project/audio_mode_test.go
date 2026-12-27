package main

import (
	"os"
	"strings"
	"testing"
)

func TestBuildPlanAudioModes(t *testing.T) {
	tests := []struct {
		name      string
		audioMode string
		audios    []string
		isImage   bool
		wantAudio string // expected --audio value substring
		wantRef   bool   // expected --ref for audio
	}{
		{"none", "none", nil, false, "none", false},
		{"generate", "generate", nil, false, "generate", false},
		{"voiceRef", "voiceRef", []string{"v.wav"}, false, "generate", true},
		{"track", "track", []string{"t.wav"}, false, "t.wav", false},
		{"image forces none", "generate", nil, true, "none", false},
		{"track empty audios falls back generate", "track", nil, false, "generate", false},
		{"legacy audio=true maps generate", "", nil, false, "generate", false},
	}
	// We need a Settings with existing exe/workdir for buildPlan validation.
	// Use a temp dir with a fake tela.exe.
	dir := t.TempDir()
	binDir := dir + `\bin`
	_ = mkdirAll(binDir)
	_ = writeFile(binDir+`\tela.exe`, "fake")
	_ = mkdirAll(dir + `\outputs`)
	_ = mkdirAll(dir + `\models\diffusion_models`)
	_ = mkdirAll(dir + `\models\text_encoders`)
	_ = mkdirAll(dir + `\models\vae`)
	_ = mkdirAll(dir + `\assets\qwen2-tokenizer`)
	_ = writeFile(dir+`\models\diffusion_models\minimax_h3_fl2va_pruned_int8_convrot.safetensors`, "fake")
	_ = writeFile(dir+`\models\diffusion_models\minimax_h3_ref2va_pruned_int8_convrot.safetensors`, "fake")
	_ = writeFile(dir+`\models\text_encoders\qwen3vl_32b_minimax_h3_int4.safetensors`, "fake")
	_ = writeFile(dir+`\models\vae\minimax_h3_video_vae_int8_convrot.safetensors`, "fake")
	_ = writeFile(dir+`\models\vae\minimax_h3_audio_vae_fp32.safetensors`, "fake")
	_ = writeFile(dir+`\assets\qwen2-tokenizer\vocab.json`, "{}")

	s := Settings{WorkDir: dir, OutputDir: dir + `\outputs`, ComfyModelsDir: dir + `\models`}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Create fake audio files for ref validation.
			in := planInput{
				mode:        "ref2v",
				prompt:      "test prompt",
				size:        "640x384",
				orientation: "auto",
				vram:        "auto",
				frames:      22,
				seed:        1,
				audio:       tt.audioMode == "" && tt.wantAudio == "generate",
				audioMode:   tt.audioMode,
				audios:      tt.audios,
				prefix:      "test",
			}
			for _, a := range in.audios {
				_ = os.MkdirAll(dir+`\refs`, 0o755)
				_ = os.WriteFile(dir+`\refs\`+strings.ReplaceAll(a, `\`, `_`), []byte("fake"), 0o644)
				in.audios = replaceFirst(in.audios, a, dir+`\refs\`+strings.ReplaceAll(a, `\`, `_`))
			}
			if tt.isImage {
				in.mode = "image"
				in.frames = 1
			}
			p, err := buildPlan(s, in)
			if err != nil {
				t.Fatalf("buildPlan: %v", err)
			}
			cmd := strings.Join(p.Args, " ")
			// Check --audio presence.
			found := false
			for i, a := range p.Args {
				if a == "--audio" && i+1 < len(p.Args) {
					val := p.Args[i+1]
					if val == tt.wantAudio || strings.Contains(val, tt.wantAudio) || strings.HasSuffix(val, tt.wantAudio) {
						found = true
					}
				}
			}
			if !found {
				t.Errorf("--audio %q not found in args: %s", tt.wantAudio, cmd)
			}
			// Check --ref for audio files.
			if tt.wantRef {
				hasRef := false
				for _, a := range p.Args {
					if strings.Contains(a, "v.wav") {
						hasRef = true
					}
				}
				if !hasRef {
					t.Errorf("audio --ref not found: %s", cmd)
				}
			}
			if !tt.wantRef && tt.audioMode == "track" {
				// audio should NOT be in --ref
				for _, a := range p.Args {
					if a == "--ref" {
						// check next arg
						idx := -1
						for j, b := range p.Args {
							if b == a {
								idx = j
								break
							}
						}
						if idx >= 0 && idx+1 < len(p.Args) && strings.Contains(p.Args[idx+1], "t.wav") {
							t.Errorf("track audio should not be --ref: %s", cmd)
						}
					}
				}
			}
		})
	}
}

func mkdirAll(p string) error     { return os.MkdirAll(p, 0o755) }
func writeFile(p, c string) error { return os.WriteFile(p, []byte(c), 0o644) }

func replaceFirst(slice []string, old, new string) []string {
	out := make([]string, len(slice))
	copy(out, slice)
	for i, s := range out {
		if s == old {
			out[i] = new
			break
		}
	}
	return out
}
