package serve

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestClientImageAndVideoFlow(t *testing.T) {
	// minimal PNG header bytes (not a full image, but SaveImageB64PNG should decode/write bytes)
	pngBytes := []byte{137, 80, 78, 71, 13, 10, 26, 10, 0, 0, 0, 13, 73, 72, 68, 82}
	pngB64 := base64.StdEncoding.EncodeToString(pngBytes)

	var gotImageReq ImageGenerationRequest
	var gotVideoReq VideoCreateRequest
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/health":
			_ = json.NewEncoder(w).Encode(Health{OK: true, Ready: true, Status: "ok", Stage: "ready", VRAMFreeMB: 1234})
		case r.Method == http.MethodGet && r.URL.Path == "/v1/models":
			_ = json.NewEncoder(w).Encode(ModelsResponse{Data: []Model{{ID: "m1", Object: "model"}}})
		case r.Method == http.MethodPost && r.URL.Path == "/v1/images/generations":
			if err := json.NewDecoder(r.Body).Decode(&gotImageReq); err != nil {
				t.Fatalf("decode image req: %v", err)
			}
			_ = json.NewEncoder(w).Encode(ImageGenerationResponse{Data: []ImageData{{B64JSON: pngB64}}})
		case r.Method == http.MethodPost && r.URL.Path == "/v1/videos":
			if err := json.NewDecoder(r.Body).Decode(&gotVideoReq); err != nil {
				t.Fatalf("decode video req: %v", err)
			}
			_ = json.NewEncoder(w).Encode(VideoJob{ID: "job1", Status: "queued"})
		case r.Method == http.MethodGet && r.URL.Path == "/v1/videos/job1":
			_ = json.NewEncoder(w).Encode(VideoJob{ID: "job1", Status: "completed"})
		case r.Method == http.MethodGet && r.URL.Path == "/v1/videos/job1/content":
			w.Header().Set("Content-Type", "video/mp4")
			_, _ = w.Write([]byte("mp4data"))
		case r.Method == http.MethodDelete && r.URL.Path == "/v1/videos/job1":
			_ = json.NewEncoder(w).Encode(DeleteResponse{Deleted: true, ID: "job1", Object: "video.deleted"})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	c := NewClient(srv.URL)
	ctx := context.Background()
	h, err := c.Health(ctx)
	if err != nil || !h.Ready || h.VRAMFreeMB != 1234 {
		t.Fatalf("health=%+v err=%v", h, err)
	}
	models, err := c.ListModels(ctx)
	if err != nil || len(models.Data) != 1 || models.Data[0].ID != "m1" {
		t.Fatalf("models=%+v err=%v", models, err)
	}

	imgResp, err := c.CreateImage(ctx, ImageGenerationRequest{Model: "m1", Prompt: "p", Size: "640x384", Seed: 1, ResponseFormat: "b64_json"})
	if err != nil {
		t.Fatal(err)
	}
	if gotImageReq.ResponseFormat != "b64_json" || gotImageReq.Size != "640x384" {
		t.Fatalf("image req=%+v", gotImageReq)
	}
	outImg := filepath.Join(t.TempDir(), "img.png")
	if err := c.SaveImageB64PNG(imgResp.Data[0].B64JSON, outImg); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(outImg)
	if err != nil || len(b) == 0 {
		t.Fatalf("saved image err=%v len=%d", err, len(b))
	}

	job, err := c.CreateVideo(ctx, VideoCreateRequest{Model: "m1", Prompt: "p", Size: "640x384", Frames: 22, Seed: 1})
	if err != nil || job.ID != "job1" {
		t.Fatalf("job=%+v err=%v", job, err)
	}
	if gotVideoReq.Frames != 22 || gotVideoReq.Seed != 1 {
		t.Fatalf("video req=%+v", gotVideoReq)
	}
	st, err := c.GetVideo(ctx, "job1")
	if err != nil || st.Status != "completed" {
		t.Fatalf("status=%+v err=%v", st, err)
	}
	outVid := filepath.Join(t.TempDir(), "v.mp4")
	if err := c.DownloadVideoContent(ctx, "job1", outVid); err != nil {
		t.Fatal(err)
	}
	vb, err := os.ReadFile(outVid)
	if err != nil || string(vb) != "mp4data" {
		t.Fatalf("video bytes=%q err=%v", string(vb), err)
	}
	del, err := c.DeleteVideo(ctx, "job1")
	if err != nil || !del.Deleted {
		t.Fatalf("delete=%+v err=%v", del, err)
	}
}

func TestClientCreateVideoMultipartKeepsRepeatedRefs(t *testing.T) {
	dir := t.TempDir()
	ref1 := filepath.Join(dir, "one.png")
	ref2 := filepath.Join(dir, "two.png")
	audio := filepath.Join(dir, "track.wav")
	for _, p := range []string{ref1, ref2, audio} {
		if err := os.WriteFile(p, []byte("asset"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	var values map[string][]string
	var fileFields map[string][]string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v1/videos" {
			http.NotFound(w, r)
			return
		}
		if err := r.ParseMultipartForm(8 << 20); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		values = r.MultipartForm.Value
		fileFields = map[string][]string{}
		for field, headers := range r.MultipartForm.File {
			for _, h := range headers {
				fileFields[field] = append(fileFields[field], h.Filename)
			}
		}
		_ = json.NewEncoder(w).Encode(VideoJob{ID: "job1", Status: "queued"})
	}))
	defer srv.Close()

	job, err := NewClient(srv.URL).CreateVideoMultipart(context.Background(),
		map[string]string{
			"model":   "m1",
			"prompt":  "p",
			"size":    "320x192",
			"frames":  "22",
			"seed":    "1",
			"options": `["audio=forced"]`,
		},
		[]MultipartFile{
			{Field: "ref", Path: ref1},
			{Field: "ref", Path: ref2},
			{Field: "audios", Path: audio},
		})
	if err != nil || job.ID != "job1" {
		t.Fatalf("job=%+v err=%v", job, err)
	}
	if len(values["options"]) != 1 || values["options"][0] != `["audio=forced"]` {
		t.Fatalf("options=%v", values["options"])
	}
	if len(fileFields["ref"]) != 2 || fileFields["ref"][0] != "one.png" || fileFields["ref"][1] != "two.png" {
		t.Fatalf("ref files=%v", fileFields["ref"])
	}
	if len(fileFields["audios"]) != 1 || fileFields["audios"][0] != "track.wav" {
		t.Fatalf("audio files=%v", fileFields["audios"])
	}
}
