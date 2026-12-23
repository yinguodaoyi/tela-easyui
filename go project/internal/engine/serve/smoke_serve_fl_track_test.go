package serve

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// These opt-in smokes submit REAL jobs to a local `tela serve` and prove the
// two remaining serve capabilities: first/last frame conditioning and track
// audio dubbing. They bypass the GUI router and LocalBackend guards so a
// failure points at the serve API itself. Run ONE at a time, with no other
// render/serve task active:
//
//	TELA_SMOKE_SERVE_FIRSTFRAME=1 go test ./internal/engine/serve -run TestSmokeServeFirstLastFrame -count=1 -v
//	TELA_SMOKE_SERVE_TRACKAUDIO=1 go test ./internal/engine/serve -run TestSmokeServeTrackAudio -count=1 -v
const (
	smokeFLFirst     = `D:\download\数学小讲堂\math-L6-ex-_00025.png`
	smokeFLLast      = `D:\download\数学小讲堂\math-L6-ex-_00007.png`
	smokeFLRefImage  = `D:\download\数学小讲堂\ComfyUI-close_up_00002_.png`
	smokeTrackAudio  = `D:\tela\outputs\_agent_test_tone.wav`
	smokeTrackRefImg = `D:\download\数学小讲堂\ComfyUI-close_up_00002_.png`
	smokeFFmpeg      = `D:\tela\bin\ffmpeg.exe`
)

// smokeOptionsJSON builds the JSON array expected by the multipart "options"
// field. Using encoding/json keeps Windows path backslashes correctly escaped.
func smokeOptionsJSON(entries ...string) string {
	b, _ := json.Marshal(entries)
	return string(b)
}

// TestSmokeServeFirstLastFrame proves that tela serve accepts first-frame and
// last-frame uploads through /v1/videos multipart fields.
func TestSmokeServeFirstLastFrame(t *testing.T) {
	if os.Getenv("TELA_SMOKE_SERVE_FIRSTFRAME") != "1" {
		t.Skip("set TELA_SMOKE_SERVE_FIRSTFRAME=1 to submit a real first/last-frame serve job")
	}
	out := filepath.Join(smokeRefsOutputs, "_agent_serve_firstlast.mp4")
	smokeRefsPrereqs(t, smokeFLFirst, smokeFLLast, smokeFLRefImage)

	c, lc := startSmokeServeRefs(t, "127.0.0.1:18773", smokeRefsFL2VA, smokeRefsLora8,
		"--shift 6/3 --knots "+smokeRefsKnots8+" --steps 8")
	defer func() { _ = lc.Stop(context.Background()) }()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()
	if h, err := c.Health(ctx); err != nil || !h.Ready {
		t.Fatalf("health: %+v err=%v", h, err)
	}

	var job VideoJob
	err := postMultipartJSONRefs(ctx, c, "/v1/videos",
		map[string]string{
			"model":   smokeRefsFL2VA,
			"prompt":  "the same subject moves naturally from the first frame to the last frame",
			"size":    "320x192",
			"frames":  "22",
			"seed":    "1",
			"options": smokeOptionsJSON("audio=none"),
		},
		map[string]string{
			"ref":         smokeFLRefImage,
			"first-frame": smokeFLFirst,
			"last-frame":  smokeFLLast,
		}, &job)
	if err != nil {
		t.Fatalf("POST /v1/videos with first/last frame: %v\nlogs:\n%s", err, strings.Join(lc.Logs(), "\n"))
	}
	if strings.TrimSpace(job.ID) == "" {
		t.Fatalf("serve returned empty video job id: %+v", job)
	}
	if err := waitServeVideoRefs(ctx, c, job.ID, out); err != nil {
		t.Fatalf("wait first/last-frame job %s: %v\nlogs:\n%s", job.ID, err, strings.Join(lc.Logs(), "\n"))
	}
	st, err := os.Stat(out)
	if err != nil || st.Size() == 0 {
		t.Fatalf("output missing/empty: %v stat=%+v", err, st)
	}
	t.Logf("first/last-frame smoke PASS: %s (%d bytes)", out, st.Size())
}

// TestSmokeServeTrackAudio proves that an uploaded `audios` file plus the
// `audio=forced` option is accepted as the target soundtrack (the serve
// equivalent of CLI --audio <file>) and produces a video with an audio stream.
// A plain `audio=<path>` text/option value is rejected by 0.5.25 over HTTP;
// voice-reference generation uses `audio=generate` and is covered by
// TestSmokeServeReferenceVoice.
func TestSmokeServeTrackAudio(t *testing.T) {
	if os.Getenv("TELA_SMOKE_SERVE_TRACKAUDIO") != "1" {
		t.Skip("set TELA_SMOKE_SERVE_TRACKAUDIO=1 to submit a real track-audio serve job")
	}
	out := filepath.Join(smokeRefsOutputs, "_agent_serve_track.mp4")
	smokeRefsPrereqs(t, smokeTrackAudio, smokeTrackRefImg, smokeFFmpeg)

	c, lc := startSmokeServeRefs(t, "127.0.0.1:18774", smokeRefsRef2VA, smokeRefsLora4Ref, "--shift 12/3 --steps 4")
	defer func() { _ = lc.Stop(context.Background()) }()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()
	if h, err := c.Health(ctx); err != nil || !h.Ready {
		t.Fatalf("health: %+v err=%v", h, err)
	}

	var job VideoJob
	err := postMultipartJSONRefs(ctx, c, "/v1/videos",
		map[string]string{
			"model":   smokeRefsRef2VA,
			"prompt":  "a person speaks while the supplied soundtrack plays",
			"size":    "320x192",
			"frames":  "22",
			"seed":    "1",
			"options": smokeOptionsJSON("audio=forced"),
		},
		map[string]string{
			"ref":    smokeTrackRefImg,
			"audios": smokeTrackAudio,
		}, &job)
	if err != nil {
		t.Fatalf("POST /v1/videos with track audio: %v\nlogs:\n%s", err, strings.Join(lc.Logs(), "\n"))
	}
	if strings.TrimSpace(job.ID) == "" {
		t.Fatalf("serve returned empty video job id: %+v", job)
	}
	if err := waitServeVideoRefs(ctx, c, job.ID, out); err != nil {
		t.Fatalf("wait track-audio job %s: %v\nlogs:\n%s", job.ID, err, strings.Join(lc.Logs(), "\n"))
	}
	st, err := os.Stat(out)
	if err != nil || st.Size() == 0 {
		t.Fatalf("output missing/empty: %v stat=%+v", err, st)
	}

	// ffmpeg exits non-zero when no output is requested; its stderr still lists
	// the demuxed streams. Require an audio stream so a silent video cannot pass.
	probe := exec.Command(smokeFFmpeg, "-hide_banner", "-i", out)
	probeOutput, _ := probe.CombinedOutput()
	probeText := string(probeOutput)
	if !strings.Contains(probeText, "Audio:") {
		t.Fatalf("output has no audio stream: %s\nffmpeg output:\n%s", out, probeText)
	}
	t.Logf("track-audio smoke PASS: %s (%d bytes, audio stream present)", out, st.Size())
}
