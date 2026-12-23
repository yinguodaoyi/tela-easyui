package serve

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

type APIError struct {
	StatusCode int
	Message    string
	Body       string
}

func (e *APIError) Error() string {
	if e.Message != "" {
		return fmt.Sprintf("serve http %d: %s", e.StatusCode, e.Message)
	}
	return fmt.Sprintf("serve http %d: %s", e.StatusCode, strings.TrimSpace(e.Body))
}

type Client struct {
	BaseURL string
	HTTP    *http.Client
}

func NewClient(baseURL string) *Client {
	return &Client{
		BaseURL: strings.TrimRight(baseURL, "/"),
		HTTP:    &http.Client{Timeout: 10 * time.Minute},
	}
}

func (c *Client) Health(ctx context.Context) (Health, error) {
	var h Health
	if err := c.doJSON(ctx, http.MethodGet, "/health", nil, &h); err != nil {
		return Health{}, err
	}
	return h, nil
}

func (c *Client) ListModels(ctx context.Context) (ModelsResponse, error) {
	var out ModelsResponse
	if err := c.doJSON(ctx, http.MethodGet, "/v1/models", nil, &out); err != nil {
		return ModelsResponse{}, err
	}
	return out, nil
}

func (c *Client) CreateImage(ctx context.Context, req ImageGenerationRequest) (ImageGenerationResponse, error) {
	var out ImageGenerationResponse
	if err := c.doJSON(ctx, http.MethodPost, "/v1/images/generations", req, &out); err != nil {
		return ImageGenerationResponse{}, err
	}
	return out, nil
}

func (c *Client) CreateVideo(ctx context.Context, req VideoCreateRequest) (VideoJob, error) {
	var out VideoJob
	if err := c.doJSON(ctx, http.MethodPost, "/v1/videos", req, &out); err != nil {
		return VideoJob{}, err
	}
	return out, nil
}

// CreateVideoMultipart submits the proven 0.5.25 multipart form used for refs,
// first/last frames and audio modes. Fields are text controls; files are
// uploaded as repeated multipart parts so multiple refs keep their own field.
func (c *Client) CreateVideoMultipart(ctx context.Context, fields map[string]string, files []MultipartFile) (VideoJob, error) {
	var out VideoJob
	if err := c.postMultipart(ctx, "/v1/videos", fields, files, &out); err != nil {
		return VideoJob{}, err
	}
	return out, nil
}

// CreateImageEditMultipart submits reference-image requests to /v1/images/edits.
func (c *Client) CreateImageEditMultipart(ctx context.Context, fields map[string]string, files []MultipartFile) (ImageGenerationResponse, error) {
	var out ImageGenerationResponse
	if err := c.postMultipart(ctx, "/v1/images/edits", fields, files, &out); err != nil {
		return ImageGenerationResponse{}, err
	}
	return out, nil
}

func (c *Client) postMultipart(ctx context.Context, path string, fields map[string]string, files []MultipartFile, out any) error {
	contentType, body, err := EncodeMultipartParts(fields, files)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL+path, body)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", contentType)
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
	if err := json.Unmarshal(respBody, out); err != nil {
		return fmt.Errorf("decode POST %s: %w", path, err)
	}
	return nil
}

func (c *Client) GetVideo(ctx context.Context, id string) (VideoJob, error) {
	var out VideoJob
	if err := c.doJSON(ctx, http.MethodGet, "/v1/videos/"+urlPathEscape(id), nil, &out); err != nil {
		return VideoJob{}, err
	}
	return out, nil
}

func (c *Client) DeleteVideo(ctx context.Context, id string) (DeleteResponse, error) {
	var out DeleteResponse
	if err := c.doJSON(ctx, http.MethodDelete, "/v1/videos/"+urlPathEscape(id), nil, &out); err != nil {
		return DeleteResponse{}, err
	}
	return out, nil
}

func (c *Client) DownloadVideoContent(ctx context.Context, id string, dstPath string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.BaseURL+"/v1/videos/"+urlPathEscape(id)+"/content", nil)
	if err != nil {
		return err
	}
	resp, err := c.http().Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 8192))
		return &APIError{StatusCode: resp.StatusCode, Body: string(b)}
	}
	if err := os.MkdirAll(filepath.Dir(dstPath), 0o755); err != nil {
		return err
	}
	tmp := dstPath + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(f, resp.Body)
	closeErr := f.Close()
	if copyErr != nil {
		_ = os.Remove(tmp)
		return copyErr
	}
	if closeErr != nil {
		_ = os.Remove(tmp)
		return closeErr
	}
	return os.Rename(tmp, dstPath)
}

func (c *Client) SaveImageB64PNG(b64 string, dstPath string) error {
	data, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		// Some servers may return padded/unpadded variants; try RawStdEncoding.
		data, err = base64.RawStdEncoding.DecodeString(b64)
		if err != nil {
			return fmt.Errorf("decode image base64: %w", err)
		}
	}
	if err := os.MkdirAll(filepath.Dir(dstPath), 0o755); err != nil {
		return err
	}
	tmp := dstPath + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, dstPath)
}

func (c *Client) doJSON(ctx context.Context, method, path string, in any, out any) error {
	var body io.Reader
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.BaseURL+path, body)
	if err != nil {
		return err
	}
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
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
	if err := json.Unmarshal(respBody, out); err != nil {
		return fmt.Errorf("decode %s %s: %w", method, path, err)
	}
	return nil
}

func (c *Client) http() *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	return http.DefaultClient
}

func extractAPIMessage(b []byte) string {
	var v struct {
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
		Message string `json:"message"`
	}
	if err := json.Unmarshal(b, &v); err == nil {
		if strings.TrimSpace(v.Error.Message) != "" {
			return v.Error.Message
		}
		if strings.TrimSpace(v.Message) != "" {
			return v.Message
		}
	}
	return ""
}

func urlPathEscape(s string) string {
	// Minimal escape for IDs used in path segments.
	r := strings.NewReplacer("%", "%25", "/", "%2F", " ", "%20", "?", "%3F", "#", "%23")
	return r.Replace(s)
}

// MultipartFile is one uploaded part. Multiple parts may share a field name,
// which is how repeatable refs are sent to tela serve.
type MultipartFile struct {
	Field    string
	Path     string
	Filename string // optional; defaults to filepath.Base(Path)
}

// EncodeMultipart keeps the original single-file-per-field helper used by the
// opt-in smoke tests. New code should use EncodeMultipartParts so repeats work.
func EncodeMultipart(fields map[string]string, files map[string]string) (string, io.Reader, error) {
	keys := make([]string, 0, len(files))
	for k := range files {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]MultipartFile, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, MultipartFile{Field: k, Path: files[k]})
	}
	return EncodeMultipartParts(fields, parts)
}

// EncodeMultipartParts builds a deterministic multipart/form-data body. Fields
// are sorted by key; files keep their slice order so repeated fields are safe.
func EncodeMultipartParts(fields map[string]string, files []MultipartFile) (string, io.Reader, error) {
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	keys := make([]string, 0, len(fields))
	for k := range fields {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if err := w.WriteField(k, fields[k]); err != nil {
			_ = w.Close()
			return "", nil, err
		}
	}
	for _, part := range files {
		if strings.TrimSpace(part.Field) == "" || strings.TrimSpace(part.Path) == "" {
			continue
		}
		f, err := os.Open(part.Path)
		if err != nil {
			_ = w.Close()
			return "", nil, err
		}
		name := part.Filename
		if name == "" {
			name = filepath.Base(part.Path)
		}
		p, err := w.CreateFormFile(part.Field, name)
		if err != nil {
			_ = f.Close()
			_ = w.Close()
			return "", nil, err
		}
		if _, err := io.Copy(p, f); err != nil {
			_ = f.Close()
			_ = w.Close()
			return "", nil, err
		}
		_ = f.Close()
	}
	if err := w.Close(); err != nil {
		return "", nil, err
	}
	return w.FormDataContentType(), &buf, nil
}
