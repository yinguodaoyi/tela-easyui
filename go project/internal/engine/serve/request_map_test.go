package serve

import (
	"reflect"
	"testing"

	"telah3/internal/engine"
)

func TestBuildVideoMultipartProvenFields(t *testing.T) {
	req := engine.Request{
		Kind:       engine.TaskKindFL2VA,
		Prompt:     "p",
		Size:       "320x192",
		Frames:     22,
		Seed:       1,
		Images:     []string{"i1.png", "i2.png"},
		Videos:     []string{"v.mp4"},
		Audios:     []string{"track.wav"},
		FirstFrame: "f.png",
		LastFrame:  "l.png",
		AudioMode:  "track",
	}
	fields, files := buildVideoMultipart(req, "ckpt.safetensors")
	wantFields := map[string]string{
		"model":   "ckpt.safetensors",
		"prompt":  "p",
		"size":    "320x192",
		"frames":  "22",
		"seed":    "1",
		"options": `["audio=forced"]`,
	}
	if !reflect.DeepEqual(fields, wantFields) {
		t.Fatalf("fields=%+v want %+v", fields, wantFields)
	}
	got := map[string][]string{}
	for _, f := range files {
		got[f.Field] = append(got[f.Field], f.Path)
	}
	wantFiles := map[string][]string{
		"ref":         {"i1.png", "i2.png"},
		"video":       {"v.mp4"},
		"audios":      {"track.wav"},
		"first-frame": {"f.png"},
		"last-frame":  {"l.png"},
	}
	if !reflect.DeepEqual(got, wantFiles) {
		t.Fatalf("file fields=%+v want %+v", got, wantFiles)
	}
}

func TestAudioOptionsFollowOneshotSemantics(t *testing.T) {
	tests := []struct {
		name string
		req  engine.Request
		want string
	}{
		{name: "default none", req: engine.Request{}, want: "audio=none"},
		{name: "legacy audio checkbox", req: engine.Request{Audio: true}, want: "audio=generate"},
		{name: "explicit generate", req: engine.Request{AudioMode: "generate"}, want: "audio=generate"},
		{name: "voice reference", req: engine.Request{AudioMode: "voiceRef"}, want: "audio=generate"},
		{name: "track with file", req: engine.Request{AudioMode: "track", Audios: []string{"a.wav"}}, want: "audio=forced"},
		{name: "track without file falls back", req: engine.Request{AudioMode: "track"}, want: "audio=generate"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := audioOptions(tt.req)
			if len(got) != 1 || got[0] != tt.want {
				t.Fatalf("options=%v want [%s]", got, tt.want)
			}
		})
	}
}

func TestTrackModeUploadsOnlyFirstAudio(t *testing.T) {
	req := engine.Request{Kind: engine.TaskKindRef2V, Audios: []string{"", "one.wav", "two.wav"}, AudioMode: "track"}
	_, files := buildVideoMultipart(req, "ckpt")
	var audios []string
	for _, f := range files {
		if f.Field == "audios" {
			audios = append(audios, f.Path)
		}
	}
	if !reflect.DeepEqual(audios, []string{"one.wav"}) {
		t.Fatalf("track audios=%v want [one.wav]", audios)
	}
}

func TestNoneModeDoesNotUploadAudioRef(t *testing.T) {
	req := engine.Request{Kind: engine.TaskKindRef2V, Audios: []string{"voice.wav"}, AudioMode: "none"}
	fields, files := buildVideoMultipart(req, "ckpt")
	if fields["options"] != `["audio=none"]` {
		t.Fatalf("options=%s", fields["options"])
	}
	for _, f := range files {
		if f.Field == "audios" {
			t.Fatalf("audio=none must not upload audios: %+v", files)
		}
	}
}

func TestBuildImageEditMultipart(t *testing.T) {
	req := engine.Request{Kind: engine.TaskKindImage, Prompt: "p", Size: "320x192", Seed: 7,
		Images: []string{"first.png", "second.png"}}
	fields, files := buildImageEditMultipart(req, "ckpt")
	if fields["response_format"] != "b64_json" || fields["output_format"] != "png" || fields["seed"] != "7" {
		t.Fatalf("fields=%+v", fields)
	}
	want := []MultipartFile{
		{Field: "image", Path: "first.png"},
		{Field: "ref", Path: "second.png"},
	}
	if !reflect.DeepEqual(files, want) {
		t.Fatalf("files=%+v want %+v", files, want)
	}
}

func TestServeLoraArgs(t *testing.T) {
	if got := serveLoraArgs(Options{}); !reflect.DeepEqual(got, []string{"--lora", "none"}) {
		t.Fatalf("base checkpoint must pass --lora none to suppress default preset: %v", got)
	}
	knots := Options{
		LoraFile: "turbo.safetensors", LoraWeight: "1.0", LoraSampler: "", LoraShift: "6/3",
		LoraKnots: "1.0,0.0",
	}
	wantKnots := []string{"--lora", "turbo.safetensors:1.0", "--spark", "on", "--sampler", "euler",
		"--cfg", "1.0", "--shift", "6/3", "--knots", "1.0,0.0"}
	if got := serveLoraArgs(knots); !reflect.DeepEqual(got, wantKnots) {
		t.Fatalf("knots args=%v want %v", got, wantKnots)
	}
	steps := Options{LoraFile: "turbo.safetensors", LoraWeight: ":0.8", LoraShift: "6/3", LoraSteps: 8}
	got := serveLoraArgs(steps)
	if !reflect.DeepEqual(got, []string{"--lora", "turbo.safetensors:0.8", "--spark", "on", "--sampler", "euler",
		"--cfg", "1.0", "--shift", "6/3", "--steps", "8"}) {
		t.Fatalf("steps args=%v", got)
	}
}
