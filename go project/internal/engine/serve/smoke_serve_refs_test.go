package serve

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"telah3/internal/core"
)

// These opt-in smokes submit REAL jobs to a local `tela serve` and prove that
// the server accepts reference assets. They intentionally bypass the GUI
// router and LocalBackend guards so a failure points at the serve API itself.
// Run ONE at a time, with no other render/serve task active:
//
//	TELA_SMOKE_SERVE_IREF=1 go test ./internal/engine/serve -run TestSmokeServeReferenceImage -count=1 -v
//	TELA_SMOKE_SERVE_AREF=1 go test ./internal/engine/serve -run TestSmokeServeReferenceVoice -count=1 -v
//	TELA_SMOKE_SERVE_VREF=1 go test ./internal/engine/serve -run TestSmokeServeReferenceVideo -count=1 -v
const (
	smokeRefsExe      = `D:\tela\bin\tela.exe`
	smokeRefsModels   = `D:\Comfy-Desktop\ComfyUI-Shared\models`
	smokeRefsOutputs  = `D:\tela\outputs`
	smokeRefsFL2VA    = "minimax_h3_fl2va_pruned_int8_convrot.safetensors"
	smokeRefsRef2VA   = "minimax_h3_ref2va_pruned_int8_convrot.safetensors"
	smokeRefsLora8    = "minimax_h3_fl2v_turbo_8step_v1.0_comfyui_bf16.safetensors"
	smokeRefsLora4Ref = "minimax_h3_ref2v_turbo_4step_v0.1_comfyui_bf16.safetensors"
	smokeRefsKnots8   = "1.0,0.976744,0.947368,0.909091,0.857143,0.782609,0.666667,0.461538,0.0"
	smokeRefsRefVoice = "_agent_smoke_voice_ref.wav"
	smokeRefsRefVideo = "_agent_test_t2v_none.mp4"
	smokeRefsRefImage = "_agent_smoke_first.png"
)

func smokeRefsPrereqs(t *testing.T, files ...string) {
	t.Helper()
	for _, p := range files {
		if _, err := os.Stat(p); err != nil {
			t.Skipf("required file missing: %s: %v", p, err)
		}
	}
}

// startSmokeServeRefs starts a real serve with the same schedule flags the GUI
// uses for the chosen checkpoint/LoRA. Returned lifecycle must be closed by caller.
func startSmokeServeRefs(t *testing.T, listen, checkpoint, lora, schedule string) (*Client, *LocalServeLifecycle) {
	t.Helper()
	smokeRefsPrereqs(t, smokeRefsExe, filepath.Join(smokeRefsModels, "diffusion_models", checkpoint),
		filepath.Join(smokeRefsModels, "loras", lora))

	settings := core.DefaultSettings()
	settings.WorkDir = `D:\tela`
	settings.ComfyModelsDir = smokeRefsModels
	settings.OutputDir = smokeRefsOutputs
	settings.TelaExe = smokeRefsExe

	extra := []string{"--lora", filepath.Join(smokeRefsModels, "loras", lora), "--spark", "on", "--sampler", "euler", "--cfg", "1.0"}
	extra = append(extra, strings.Fields(schedule)...)
	lc := NewLocalServeLifecycle(func(line string) { t.Logf("serve: %s", line) })
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	defer cancel()
	if _, err := lc.Start(ctx, StartOptions{
		Exe:        smokeRefsExe,
		WorkDir:    `D:\tela`,
		Env:        settings.Env(),
		Listen:     listen,
		ModelsDir:  smokeRefsModels,
		Checkpoint: checkpoint,
		MaxQueue:   1,
		JobTTL:     15 * time.Minute,
		ExtraArgs:  extra,
	}); err != nil {
		_ = lc.Stop(context.Background())
		t.Fatalf("start serve: %v\nlogs:\n%s", err, strings.Join(lc.Logs(), "\n"))
	}
	return NewClient("http://" + listen), lc
}

func postMultipartJSONRefs(ctx context.Context, c *Client, path string, fields, files map[string]string, out any) error {
	ct, body, err := EncodeMultipart(fields, files)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL+path, body)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", ct)
	resp, err := c.http().Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 8*1024*1024))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return &APIError{StatusCode: resp.StatusCode, Body: string(respBody), Message: extractAPIMessage(respBody)}
	}
	if out == nil || len(respBody) == 0 {
		return nil
	}
	return json.Unmarshal(respBody, out)
}

func waitServeVideoRefs(ctx context.Context, c *Client, id, outPath string) error {
	j := &videoJob{id: id, out: outPath, client: c}
	_, err := j.Wait(ctx)
	return err
}

// Reference image via POST /v1/images/edits multipart upload.
func TestSmokeServeReferenceImage(t *testing.T) {
	if os.Getenv("TELA_SMOKE_SERVE_IREF") != "1" {
		t.Skip("set TELA_SMOKE_SERVE_IREF=1 to submit a real reference-image serve job")
	}
	ref := filepath.Join(smokeRefsOutputs, smokeRefsRefImage)
	out := filepath.Join(smokeRefsOutputs, "_agent_serve_iref.png")
	smokeRefsPrereqs(t, ref)

	c, lc := startSmokeServeRefs(t, "127.0.0.1:18770", smokeRefsFL2VA, smokeRefsLora8,
		"--shift 6/3 --knots "+smokeRefsKnots8+" --steps 8")
	defer func() { _ = lc.Stop(context.Background()) }()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()
	if h, err := c.Health(ctx); err != nil || !h.Ready {
		t.Fatalf("health: %+v err=%v", h, err)
	}

	var resp ImageGenerationResponse
	err := postMultipartJSONRefs(ctx, c, "/v1/images/edits",
		map[string]string{
			"model":           smokeRefsFL2VA,
			"prompt":          "the same object, from a slightly different angle",
			"size":            "320x192",
			"response_format": "b64_json",
			"output_format":   "png",
		},
		map[string]string{"image": ref}, &resp)
	if err != nil {
		t.Fatalf("POST /v1/images/edits with reference image: %v\nlogs:\n%s", err, strings.Join(lc.Logs(), "\n"))
	}
	if len(resp.Data) == 0 || strings.TrimSpace(resp.Data[0].B64JSON) == "" {
		t.Fatalf("serve returned no image data: %+v", resp)
	}
	if err := c.SaveImageB64PNG(resp.Data[0].B64JSON, out); err != nil {
		t.Fatalf("save %s: %v", out, err)
	}
	st, err := os.Stat(out)
	if err != nil || st.Size() == 0 {
		t.Fatalf("output missing/empty: %v stat=%+v", err, st)
	}
	t.Logf("reference image smoke PASS: %s (%d bytes)", out, st.Size())
}

// Reference voice via POST /v1/videos multipart upload + audio=generate option.
func TestSmokeServeReferenceVoice(t *testing.T) {
	if os.Getenv("TELA_SMOKE_SERVE_AREF") != "1" {
		t.Skip("set TELA_SMOKE_SERVE_AREF=1 to submit a real reference-voice serve job")
	}
	ref := filepath.Join(smokeRefsOutputs, smokeRefsRefVoice)
	out := filepath.Join(smokeRefsOutputs, "_agent_serve_aref.mp4")
	smokeRefsPrereqs(t, ref)

	c, lc := startSmokeServeRefs(t, "127.0.0.1:18771", smokeRefsRef2VA, smokeRefsLora4Ref, "--shift 12/3 --steps 4")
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
			"prompt":  "(S1) says: hello, this is a short reference voice test.",
			"size":    "320x192",
			"frames":  "22",
			"seed":    "1",
			"options": `["audio=generate"]`,
		},
		map[string]string{"audios": ref}, &job)
	if err != nil {
		t.Fatalf("POST /v1/videos with reference voice: %v\nlogs:\n%s", err, strings.Join(lc.Logs(), "\n"))
	}
	if strings.TrimSpace(job.ID) == "" {
		t.Fatalf("serve returned empty video job id: %+v", job)
	}
	if err := waitServeVideoRefs(ctx, c, job.ID, out); err != nil {
		t.Fatalf("wait reference voice job %s: %v\nlogs:\n%s", job.ID, err, strings.Join(lc.Logs(), "\n"))
	}
	st, err := os.Stat(out)
	if err != nil || st.Size() == 0 {
		t.Fatalf("output missing/empty: %v stat=%+v", err, st)
	}
	t.Logf("reference voice smoke PASS: %s (%d bytes)", out, st.Size())
}

// Reference video via POST /v1/videos multipart upload.
func TestSmokeServeReferenceVideo(t *testing.T) {
	if os.Getenv("TELA_SMOKE_SERVE_VREF") != "1" {
		t.Skip("set TELA_SMOKE_SERVE_VREF=1 to submit a real reference-video serve job")
	}
	ref := filepath.Join(smokeRefsOutputs, smokeRefsRefVideo)
	out := filepath.Join(smokeRefsOutputs, "_agent_serve_vref.mp4")
	smokeRefsPrereqs(t, ref)

	c, lc := startSmokeServeRefs(t, "127.0.0.1:18772", smokeRefsRef2VA, smokeRefsLora4Ref, "--shift 12/3 --steps 4")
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
			"prompt":  "the same subject, slowly turning around in place",
			"size":    "320x192",
			"frames":  "22",
			"seed":    "1",
			"options": `["audio=none"]`,
		},
		map[string]string{"videos": ref}, &job)
	if err != nil {
		t.Fatalf("POST /v1/videos with reference video: %v\nlogs:\n%s", err, strings.Join(lc.Logs(), "\n"))
	}
	if strings.TrimSpace(job.ID) == "" {
		t.Fatalf("serve returned empty video job id: %+v", job)
	}
	if err := waitServeVideoRefs(ctx, c, job.ID, out); err != nil {
		t.Fatalf("wait reference video job %s: %v\nlogs:\n%s", job.ID, err, strings.Join(lc.Logs(), "\n"))
	}
	st, err := os.Stat(out)
	if err != nil || st.Size() == 0 {
		t.Fatalf("output missing/empty: %v stat=%+v", err, st)
	}
	t.Logf("reference video smoke PASS: %s (%d bytes)", out, st.Size())
}
