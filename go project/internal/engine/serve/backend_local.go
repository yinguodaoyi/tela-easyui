package serve

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"telah3/internal/core"
	"telah3/internal/engine"
)

// LocalBackend is a minimal local `tela serve` adapter for queue execution.
// Phase 3 scope: start/stop + health + image generation + video create/poll/download/delete.
// Unsupported capabilities (refs/lora/upscale/edits params) fail explicitly.
type LocalBackend struct {
	opt Options

	lc     *LocalServeLifecycle
	client *Client
}

type Options struct {
	Settings   core.Settings
	Listen     string
	Checkpoint string
	MaxQueue   int
	JobTTL     time.Duration
	OnLine     func(string)

	// LoRA is loaded once per serve session, not per request. The router must
	// include these fields in SessionKey so a different schedule restarts serve.
	LoraFile    string
	LoraWeight  string
	LoraSampler string
	LoraShift   string
	LoraKnots   string
	LoraSteps   int
}

func NewLocalBackend(opt Options) *LocalBackend {
	return &LocalBackend{opt: opt}
}

// serveLoraArgs mirrors the oneshot schedule flags when a distiller LoRA is
// loaded into serve. For a base checkpoint it passes "--lora none" so tela does
// not auto-load presets/default.txt (Singularity + pika LoRA). It never forces
// --steps on serve startup so per-request sampling stays flexible.
func serveLoraArgs(o Options) []string {
	file := strings.TrimSpace(o.LoraFile)
	if file == "" {
		return []string{"--lora", "none"}
	}
	sampler := strings.TrimSpace(o.LoraSampler)
	if sampler == "" {
		sampler = "euler"
	}
	shift := strings.TrimSpace(o.LoraShift)
	if shift == "" {
		shift = "6/3"
	}
	args := []string{"--lora", loraSpec(file, o.LoraWeight), "--spark", "on",
		"--sampler", sampler, "--cfg", "1.0", "--shift", shift}
	if knots := strings.TrimSpace(o.LoraKnots); knots != "" {
		args = append(args, "--knots", knots)
	} else if o.LoraSteps > 0 {
		args = append(args, "--steps", strconv.Itoa(o.LoraSteps))
	}
	return args
}

// resolveServeModelPath resolves a model filename (or relative/abs path) to a
// clean absolute path on disk so serve can load weights regardless of which
// drive or nested folder they live on. Missing names are returned unchanged so
// the caller can report a clear error.
func resolveServeModelPath(settings core.Settings, modelsDir, subdir, name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return ""
	}
	toAbs := func(p string) string {
		if abs, err := filepath.Abs(p); err == nil {
			return filepath.Clean(abs)
		}
		return filepath.Clean(p)
	}
	if filepath.IsAbs(name) {
		if core.FileExists(name) {
			return toAbs(name)
		}
		return name
	}
	if strings.TrimSpace(modelsDir) != "" {
		p := filepath.Join(modelsDir, subdir, name)
		if core.FileExists(p) {
			return toAbs(p)
		}
	}
	if p := core.FindModelFile(settings, subdir, name); p != "" {
		return toAbs(p)
	}
	if strings.ContainsAny(name, `/\`) && core.FileExists(name) {
		return toAbs(name)
	}
	return name
}

// checkpointModelID is the HTTP "model" field sent to serve: /v1/models exposes
// the bare filename of --checkpoint (absolute paths get 400 invalid_value).
func checkpointModelID(checkpoint string) string {
	checkpoint = strings.TrimSpace(checkpoint)
	if checkpoint == "" {
		return "minimax_h3_fl2va_pruned_int8_convrot.safetensors"
	}
	return filepath.Base(checkpoint)
}

// buildServeExtraArgs assembles serve startup flags: --start-free + --offline so
// serve binds immediately without preloading weights or touching the network
// (weights load on the first request from our explicit absolute paths), then
// LoRA/schedule flags plus explicit absolute component paths (--text-encoder,
// --video-vae, --video-vae-decode, --audio-vae, --tokenizer, repeated --quant)
// resolved by the shared core resolver so serve matches "Download missing
// models" and scan.
func buildServeExtraArgs(opt Options, checkpoint, loraPath string) ([]string, error) {
	opt.Checkpoint = checkpoint
	opt.LoraFile = loraPath
	args := []string{"--start-free", "--offline"}
	args = append(args, serveLoraArgs(opt)...)
	compArgs, err := core.BuildComponentArgs(opt.Settings, core.ComponentOptions{
		CheckpointPath: checkpoint,
		NeedAudio:      true,
	})
	if err != nil {
		return nil, err
	}
	args = append(args, compArgs...)
	return args, nil
}

func loraSpec(file, weight string) string {
	file = strings.TrimSpace(file)
	weight = strings.TrimSpace(weight)
	if weight == "" {
		return file + ":1.0"
	}
	if !strings.HasPrefix(weight, ":") {
		return file + ":" + weight
	}
	return file + weight
}

// normalizeServeAudioMode follows the oneshot rules: an explicit mode wins;
// the legacy Audio checkbox means generate; everything else is none.
func normalizeServeAudioMode(req engine.Request) string {
	switch strings.ToLower(strings.TrimSpace(req.AudioMode)) {
	case "none", "generate", "voiceref", "track":
		return strings.ToLower(strings.TrimSpace(req.AudioMode))
	}
	if req.Audio {
		return "generate"
	}
	return "none"
}

func optionsJSON(entries []string) string {
	b, _ := json.Marshal(entries)
	return string(b)
}

func appendFiles(files []MultipartFile, field string, paths ...string) []MultipartFile {
	for _, p := range paths {
		p = strings.TrimSpace(p)
		if p != "" {
			files = append(files, MultipartFile{Field: field, Path: p})
		}
	}
	return files
}

func firstNonEmpty(paths []string) string {
	for _, p := range paths {
		if p = strings.TrimSpace(p); p != "" {
			return p
		}
	}
	return ""
}

// buildVideoMultipart maps an engine.Request to the multipart fields proved on
// tela 0.5.25. Audio is always expressed through options; files are uploads.
func buildVideoMultipart(req engine.Request, model string) (map[string]string, []MultipartFile) {
	fields := map[string]string{
		"model":   model,
		"prompt":  req.Prompt,
		"size":    req.Size,
		"frames":  strconv.Itoa(req.Frames),
		"seed":    strconv.Itoa(req.Seed),
		"options": optionsJSON(audioOptions(req)),
	}
	var files []MultipartFile
	files = appendFiles(files, "ref", req.Images...)
	files = appendFiles(files, "video", req.Videos...)
	switch normalizeServeAudioMode(req) {
	case "generate", "voiceref":
		files = appendFiles(files, "audios", req.Audios...)
	case "track":
		if track := firstNonEmpty(req.Audios); track != "" {
			files = appendFiles(files, "audios", track)
		}
	case "none":
		// audio=none means no audio processing; route keeps such tasks oneshot
		// so the old --ref <audio> behavior is not silently changed.
	}
	if req.Kind == engine.TaskKindFL2VA {
		files = appendFiles(files, "first-frame", req.FirstFrame)
		files = appendFiles(files, "last-frame", req.LastFrame)
	}
	return fields, files
}

// audioOptions returns the option array for the request's audio mode. A track
// request without a file falls back to generate, matching oneshot behavior.
func audioOptions(req engine.Request) []string {
	mode := normalizeServeAudioMode(req)
	switch mode {
	case "voiceref":
		// A timbre reference is uploaded as `audios`; speech is still generated.
		return []string{"audio=generate"}
	case "track":
		if firstNonEmpty(req.Audios) == "" {
			return []string{"audio=generate"}
		}
		return []string{"audio=forced"}
	default:
		return []string{"audio=" + mode}
	}
}

// buildImageEditMultipart maps reference-image requests to /v1/images/edits.
func buildImageEditMultipart(req engine.Request, model string) (map[string]string, []MultipartFile) {
	fields := map[string]string{
		"model":           model,
		"prompt":          req.Prompt,
		"size":            req.Size,
		"seed":            strconv.Itoa(req.Seed),
		"response_format": "b64_json",
		"output_format":   "png",
	}
	var files []MultipartFile
	for i, p := range req.Images {
		field := "ref"
		if i == 0 {
			field = "image"
		}
		files = appendFiles(files, field, p)
	}
	return fields, files
}

func (b *LocalBackend) Name() string { return "local-serve" }

func (b *LocalBackend) Capabilities() engine.Capabilities {
	// Conservative: upscale not supported via serve in tela 0.5.22 (Phase 0 probe).
	return engine.Capabilities{SupportsQueue: true, SupportsImage: true, SupportsVideo: true, SupportsUpscale: false}
}

func (b *LocalBackend) Start(ctx context.Context) error {
	if b.lc != nil && b.client != nil {
		return nil
	}
	opt := b.opt
	if strings.TrimSpace(opt.Listen) == "" {
		opt.Listen = "127.0.0.1:8765"
	}
	if strings.TrimSpace(opt.Checkpoint) == "" {
		opt.Checkpoint = "minimax_h3_fl2va_pruned_int8_convrot.safetensors"
	}
	// Use the configured model root (ComfyUI models dir by default); fall back to
	// the portable bundle's models dir only if no external root is configured.
	// Phase 0 serve probe used --models D:\Comfy-Desktop\ComfyUI-Shared\models.
	modelsDir := strings.TrimSpace(opt.Settings.ComfyModelsDir)
	if modelsDir == "" || !core.DirExists(modelsDir) {
		// Only ever create directories under our own work dir, never in a
		// user's ComfyUI-Shared folder.
		modelsDir = opt.Settings.ModelsDir()
		if err := os.MkdirAll(modelsDir, 0o755); err != nil {
			return err
		}
	}
	// Resolve checkpoint/LoRA like oneshot to absolute paths (works for
	// cross-drive ModelPaths entries and non-standard nested layouts).
	checkpoint := resolveServeModelPath(opt.Settings, modelsDir, "diffusion_models", opt.Checkpoint)
	if !core.FileExists(checkpoint) {
		return fmt.Errorf("serve checkpoint not found: %s (run Recursive Model Scan in Settings or Download missing models)", opt.Checkpoint)
	}
	loraPath := ""
	if strings.TrimSpace(opt.LoraFile) != "" {
		loraPath = resolveServeModelPath(opt.Settings, modelsDir, "loras", opt.LoraFile)
		if !core.FileExists(loraPath) {
			return fmt.Errorf("serve LoRA not found: %s", opt.LoraFile)
		}
	}
	// With --start-free, lazy first-job loading re-resolves the bare HTTP model
	// name strictly under <--models>/diffusion_models/<bare>. Make sure that exact
	// path resolves to our resolved checkpoint (cross-drive/messy layouts use a
	// junction view under <WorkDir>/.serve_models, never touching ComfyUI dirs).
	serveModelsDir, err := serveModelsDirForCheckpoint(opt.Settings, modelsDir, checkpoint)
	if err != nil {
		return err
	}
	extraArgs, err := buildServeExtraArgs(opt, checkpoint, loraPath)
	if err != nil {
		return err
	}
	b.opt.Checkpoint = checkpoint
	b.opt.LoraFile = loraPath
	lc := NewLocalServeLifecycle(opt.OnLine)
	env := core.SetEnv(opt.Settings.Env(), "TELA_MODELS", serveModelsDir)
	ep, err := lc.Start(ctx, StartOptions{
		Exe:        opt.Settings.ExePath(),
		WorkDir:    opt.Settings.WorkDir,
		Env:        env,
		Listen:     opt.Listen,
		ModelsDir:  serveModelsDir,
		Checkpoint: checkpoint,
		MaxQueue:   opt.MaxQueue,
		JobTTL:     opt.JobTTL,
		ExtraArgs:  extraArgs,
	})
	if err != nil {
		return err
	}
	b.lc = lc
	b.client = NewClient(ep.BaseURL)
	return nil
}

// ServerInfo implements queue.ServerInfoProvider so the persisted queue file
// can record which local serve endpoint/process owns the current session.
func (b *LocalBackend) ServerInfo() (string, int) {
	listen := strings.TrimSpace(b.opt.Listen)
	if listen == "" {
		listen = "127.0.0.1:8765"
	}
	if b.lc == nil {
		return listen, 0
	}
	if base := strings.TrimSpace(b.lc.Endpoint().BaseURL); base != "" {
		listen = strings.TrimPrefix(strings.TrimPrefix(base, "http://"), "https://")
	}
	return listen, b.lc.PID()
}

func (b *LocalBackend) Close() error {
	if b.lc == nil {
		return nil
	}
	err := b.lc.Stop(context.Background())
	b.lc = nil
	b.client = nil
	return err
}

func (b *LocalBackend) Submit(ctx context.Context, spec engine.JobSpec) (engine.Job, error) {
	if err := b.Start(ctx); err != nil {
		return nil, err
	}
	req := spec.Request
	// Upscale has no serve endpoint. Other guards were removed after the
	// 0.5.25 smokes proved refs, first/last frames, LoRA loading and audio modes.
	if strings.TrimSpace(req.UpscaleMode) != "" || strings.TrimSpace(req.VideoPath) != "" {
		return nil, fmt.Errorf("local serve backend does not support upscale inputs (use oneshot)")
	}
	switch req.Kind {
	case engine.TaskKindImage:
		return b.submitImage(ctx, spec)
	case engine.TaskKindRef2V, engine.TaskKindFL2VA:
		return b.submitVideo(ctx, spec)
	case engine.TaskKindUpscale:
		return nil, fmt.Errorf("upscale is not supported by local serve backend (use oneshot)")
	default:
		return nil, fmt.Errorf("unsupported task kind for serve: %s", req.Kind)
	}
}

type imageJob struct {
	id  string
	out string
	err error
}

func (j *imageJob) ID() string { return j.id }
func (j *imageJob) Wait(ctx context.Context) (engine.Result, error) {
	if j.err != nil {
		return engine.Result{OutPath: j.out}, j.err
	}
	return engine.Result{OutPath: j.out}, nil
}
func (j *imageJob) Cancel() error { return nil } // synchronous request; nothing to cancel

func (b *LocalBackend) submitImage(ctx context.Context, spec engine.JobSpec) (engine.Job, error) {
	req := spec.Request
	model := checkpointModelID(b.opt.Checkpoint)
	var resp ImageGenerationResponse
	var err error
	if len(req.Images) > 0 {
		fields, files := buildImageEditMultipart(req, model)
		resp, err = b.client.CreateImageEditMultipart(ctx, fields, files)
	} else {
		resp, err = b.client.CreateImage(ctx, ImageGenerationRequest{
			Model:          model,
			Prompt:         req.Prompt,
			Size:           req.Size,
			Seed:           req.Seed,
			ResponseFormat: "b64_json",
		})
	}
	if err != nil {
		return &imageJob{id: "img-error", out: spec.Plan.OutPath, err: err}, nil
	}
	if len(resp.Data) == 0 || strings.TrimSpace(resp.Data[0].B64JSON) == "" {
		return &imageJob{id: "img-empty", out: spec.Plan.OutPath, err: fmt.Errorf("serve returned no image data")}, nil
	}
	if err := b.client.SaveImageB64PNG(resp.Data[0].B64JSON, spec.Plan.OutPath); err != nil {
		return &imageJob{id: "img-save", out: spec.Plan.OutPath, err: err}, nil
	}
	// Validate decode early for clearer errors (SaveImageB64PNG already decoded).
	if _, err := base64.StdEncoding.DecodeString(resp.Data[0].B64JSON); err != nil {
		// ignore; raw decode may have succeeded
		_ = err
	}
	return &imageJob{id: "img-sync", out: spec.Plan.OutPath}, nil
}

type videoJob struct {
	id     string
	out    string
	client *Client
}

func (j *videoJob) ID() string { return j.id }

func (j *videoJob) Wait(ctx context.Context) (engine.Result, error) {
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	for {
		st, err := j.client.GetVideo(ctx, j.id)
		if err != nil {
			return engine.Result{OutPath: j.out}, err
		}
		switch strings.ToLower(strings.TrimSpace(st.Status)) {
		case "completed", "succeeded", "done":
			if err := j.client.DownloadVideoContent(ctx, j.id, j.out); err != nil {
				return engine.Result{OutPath: j.out}, err
			}
			return engine.Result{OutPath: j.out}, nil
		case "failed", "error", "canceled", "cancelled":
			msg := st.Status
			if st.Error != nil && strings.TrimSpace(st.Error.Message) != "" {
				msg = st.Error.Message
			}
			return engine.Result{OutPath: j.out}, fmt.Errorf("serve video job %s: %s", st.Status, msg)
		}
		select {
		case <-ctx.Done():
			return engine.Result{OutPath: j.out}, ctx.Err()
		case <-ticker.C:
		}
	}
}

func (j *videoJob) Cancel() error {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	_, err := j.client.DeleteVideo(ctx, j.id)
	return err
}

func (b *LocalBackend) submitVideo(ctx context.Context, spec engine.JobSpec) (engine.Job, error) {
	req := spec.Request
	model := checkpointModelID(b.opt.Checkpoint)
	fields, files := buildVideoMultipart(req, model)
	job, err := b.client.CreateVideoMultipart(ctx, fields, files)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(job.ID) == "" {
		return nil, fmt.Errorf("serve returned empty video job id")
	}
	// Ensure output dir exists for later download.
	if err := os.MkdirAll(filepath.Dir(spec.Plan.OutPath), 0o755); err != nil {
		return nil, err
	}
	return &videoJob{id: job.ID, out: spec.Plan.OutPath, client: b.client}, nil
}

// Ensure unused imports are meaningful during phase growth.
var _ = base64.StdEncoding
