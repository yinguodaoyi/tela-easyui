package serve

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"telah3/internal/core"
)

// TestProbeServeOpenAPI starts a real local serve session (GPU model load) and
// dumps its OpenAPI document so we can see EXACTLY which request fields and
// endpoints the server exposes. It does not submit any render job. Run it alone.
//
//	TELA_PROBE_SERVE=1 go test ./internal/engine/serve -run TestProbeServeOpenAPI -count=1 -v
func TestProbeServeOpenAPI(t *testing.T) {
	if os.Getenv("TELA_PROBE_SERVE") != "1" {
		t.Skip("set TELA_PROBE_SERVE=1 to probe the real serve OpenAPI schema")
	}

	exe := `D:\tela\bin\tela.exe`
	modelsDir := `D:\Comfy-Desktop\ComfyUI-Shared\models`
	ckpt := "minimax_h3_fl2va_pruned_int8_convrot.safetensors"
	for _, p := range []string{exe, filepath.Join(modelsDir, "diffusion_models", ckpt)} {
		if _, err := os.Stat(p); err != nil {
			t.Skipf("required file missing: %s: %v", p, err)
		}
	}

	settings := core.DefaultSettings()
	settings.WorkDir = `D:\tela`
	settings.ComfyModelsDir = modelsDir
	settings.OutputDir = `D:\tela\outputs`
	settings.TelaExe = exe

	b := NewLocalBackend(Options{
		Settings:   settings,
		Listen:     "127.0.0.1:18769",
		Checkpoint: ckpt,
		MaxQueue:   1,
		JobTTL:     time.Minute,
	})
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	defer cancel()
	if err := b.Start(ctx); err != nil {
		t.Fatalf("start serve: %v", err)
	}
	defer func() { _ = b.Close() }()

	// Try the usual FastAPI/OpenAPI locations.
	for _, path := range []string{"/openapi.json", "/docs", "/api-docs"} {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, b.client.BaseURL+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("GET %s: %v", path, err)
		}
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 8*1024*1024))
		resp.Body.Close()

		ext := ".json"
		if path == "/docs" || path == "/api-docs" {
			ext = ".html"
		}
		name := "_agent_serve_probe" + strings.ReplaceAll(path, "/", "_") + ext
		dst := filepath.Join(`D:\tela\outputs`, name)
		if err := os.WriteFile(dst, body, 0o644); err != nil {
			t.Fatalf("save %s: %v", dst, err)
		}
		t.Logf("GET %s -> %d, %d bytes saved to %s", path, resp.StatusCode, len(body), dst)

		if path != "/openapi.json" || resp.StatusCode != http.StatusOK {
			continue
		}

		// Summarize paths + every request schema property so we can see refs support.
		var doc struct {
			Paths map[string]map[string]struct {
				RequestBody *struct {
					Content map[string]struct {
						Schema struct {
							Ref string `json:"$ref"`
						} `json:"schema"`
					} `json:"content"`
				} `json:"requestBody"`
			} `json:"paths"`
			Components struct {
				Schemas map[string]struct {
					Type       string                     `json:"type"`
					Properties map[string]json.RawMessage `json:"properties"`
					Required   []string                   `json:"required"`
				} `json:"schemas"`
			} `json:"components"`
		}
		if err := json.Unmarshal(body, &doc); err != nil {
			t.Fatalf("parse openapi: %v", err)
		}
		var paths []string
		for p := range doc.Paths {
			paths = append(paths, p)
		}
		sort.Strings(paths)
		for _, p := range paths {
			var methods []string
			for m := range doc.Paths[p] {
				methods = append(methods, m)
			}
			sort.Strings(methods)
			t.Logf("PATH %s methods=%v", p, methods)
		}
		var names []string
		for name := range doc.Components.Schemas {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			s := doc.Components.Schemas[name]
			var props []string
			for k := range s.Properties {
				props = append(props, k)
			}
			sort.Strings(props)
			t.Logf("SCHEMA %s type=%s required=%v props=%v", name, s.Type, s.Required, props)
		}
	}
}
