// Package router implements the queue execution router (Phase 5.5). It decides
// per task whether the local serve session can run it or the task must fall
// back to a one-shot render, and manages serve session lifecycles:
//
//   - same session key (checkpoint + image/video) → reuse the serve session
//   - different session key → close the old serve, start a new one
//   - oneshot-only task → close serve first to free VRAM, run one-shot
//   - queue stop/pause/finish → Close() shuts the current session down
//
// The router implements engine.Backend, so the queue scheduler needs no change.
package router

import (
	"context"
	"fmt"
	"strings"
	"sync"

	"telah3/internal/core"
	"telah3/internal/engine"
)

// Checkpoint file names (kept as plain strings so the package stays UI-free).
const (
	CheckpointFL2VA = "minimax_h3_fl2va_pruned_int8_convrot.safetensors"
	CheckpointRef2V = "minimax_h3_ref2va_pruned_int8_convrot.safetensors"
)

// ledgerGateErrMarker is tela 0.6.1's serve GateGuard failure
// (sfumato-ai/tela #562/#567/#586/#591, fixed upstream in v0.6.2 via PR #595).
// On affected 0.6.1 runtimes image/video refs (and on tight host RAM any video
// job) fail with it; one-shot renders are not affected.
const ledgerGateErrMarker = "cannot upgrade shared ledger gate"

func isLedgerGateError(err error) bool {
	return err != nil && strings.Contains(err.Error(), ledgerGateErrMarker)
}

// SessionKind distinguishes serve sessions by the generation type they load.
type SessionKind string

const (
	SessionImage SessionKind = "image"
	SessionVideo SessionKind = "video"
)

// SessionKey identifies a serve session: same key → reuse, no weight reload.
// LoRA and schedule fields are part of the key because serve loads them at
// startup; a different LoRA/schedule needs a fresh process.
type SessionKey struct {
	Kind        SessionKind
	Checkpoint  string
	LoraFile    string
	LoraWeight  string
	LoraSampler string
	LoraShift   string
	LoraKnots   string
	LoraSteps   int
	// ComponentSig fingerprints resolved TE/VAE/tokenizer/ModelPaths so a new
	// scan or settings path change restarts serve with fresh component weights.
	ComponentSig string
}

func (k SessionKey) String() string {
	base := fmt.Sprintf("%s/%s", k.Kind, k.Checkpoint)
	var out string
	if strings.TrimSpace(k.LoraFile) == "" {
		out = base
	} else {
		schedule := k.LoraKnots
		if schedule == "" && k.LoraSteps > 0 {
			schedule = fmt.Sprintf("steps=%d", k.LoraSteps)
		}
		out = fmt.Sprintf("%s+%s:%s:%s", base, k.LoraFile, k.LoraWeight, schedule)
	}
	if k.ComponentSig != "" {
		out += "+sig=" + k.ComponentSig
	}
	return out
}

// Decision is the routing result for one task.
type Decision struct {
	UseServe bool
	Key      SessionKey // serve session the task needs
	Reason   string     // human-readable explanation (for logs)
}

// serveAudioMode follows the oneshot rules so queue tasks render the same way
// whether they run in serve or one-shot mode.
func serveAudioMode(req engine.Request) string {
	switch strings.ToLower(strings.TrimSpace(req.AudioMode)) {
	case "none", "generate", "voiceref", "track":
		return strings.ToLower(strings.TrimSpace(req.AudioMode))
	}
	if req.Audio {
		return "generate"
	}
	return "none"
}

func hasAudioFile(req engine.Request) bool {
	for _, p := range req.Audios {
		if strings.TrimSpace(p) != "" {
			return true
		}
	}
	return false
}

// loraScheduleReady avoids starting serve with an under-specified distiller.
// The UI always supplies shift plus knots/steps; hand-built requests fall back
// to one-shot instead of guessing a schedule.
func loraScheduleReady(req engine.Request) bool {
	if strings.TrimSpace(req.LoraFile) == "" || strings.TrimSpace(req.LoraShift) == "" {
		return false
	}
	return strings.TrimSpace(req.LoraKnots) != "" || req.LoraSteps > 0
}

func sessionKeyFor(kind SessionKind, checkpoint string, req engine.Request) SessionKey {
	key := SessionKey{Kind: kind, Checkpoint: checkpoint}
	if strings.TrimSpace(req.LoraFile) == "" {
		return key
	}
	key.LoraFile = strings.TrimSpace(req.LoraFile)
	key.LoraWeight = strings.TrimSpace(req.LoraWeight)
	key.LoraSampler = strings.TrimSpace(req.LoraSampler)
	key.LoraShift = strings.TrimSpace(req.LoraShift)
	key.LoraKnots = strings.TrimSpace(req.LoraKnots)
	key.LoraSteps = req.LoraSteps
	return key
}

// Route decides how a task should run. Pure function; no side effects.
//
// Real 0.5.25 smokes proved: image edits with refs, video refs, first/last
// frames, LoRA loaded at serve startup, and audio modes none/generate/voiceRef/
// track. Upscale has no serve endpoint; image+LoRA and non-FL2VA frame inputs
// remain one-shot until separately proven.
func Route(kind engine.TaskKind, req engine.Request) Decision {
	ckpt := CheckpointFL2VA
	if kind == engine.TaskKindRef2V {
		ckpt = CheckpointRef2V
	}
	hasRefs := len(req.Images) > 0 || len(req.Videos) > 0 || len(req.Audios) > 0
	imageRefs := len(req.Images) > 0
	hasFrames := strings.TrimSpace(req.FirstFrame) != "" || strings.TrimSpace(req.LastFrame) != ""
	hasLora := strings.TrimSpace(req.LoraFile) != ""
	mode := serveAudioMode(req)

	switch kind {
	case engine.TaskKindUpscale:
		return Decision{UseServe: false, Reason: "upscale: serve has no upscale endpoint (Phase 0)"}
	case engine.TaskKindImage:
		if hasLora {
			return Decision{UseServe: false, Reason: "image with acceleration LoRA: image+LoRA not proven via serve"}
		}
		if mode != "none" {
			return Decision{UseServe: false, Reason: "image with audio mode: image generation forces no audio"}
		}
		if len(req.Videos) > 0 || len(req.Audios) > 0 {
			return Decision{UseServe: false, Reason: "image with video/audio input: /v1/images/edits only accepts images"}
		}
		key := sessionKeyFor(SessionImage, ckpt, req)
		if imageRefs {
			return Decision{UseServe: true, Key: key, Reason: "image with refs via serve /v1/images/edits multipart"}
		}
		return Decision{UseServe: true, Key: key, Reason: "plain image generation via serve"}
	case engine.TaskKindRef2V, engine.TaskKindFL2VA:
		if hasLora && !loraScheduleReady(req) {
			return Decision{UseServe: false, Reason: "video with incomplete LoRA schedule: need shift plus knots/steps"}
		}
		if hasFrames && kind != engine.TaskKindFL2VA {
			return Decision{UseServe: false, Reason: "first/last frame only proven on FL2VA checkpoint"}
		}
		if mode == "none" && hasAudioFile(req) {
			return Decision{UseServe: false, Reason: "audio file with audio=none: one-shot keeps its --ref semantics"}
		}
		if (mode == "voiceref" || mode == "track") && !hasAudioFile(req) {
			return Decision{UseServe: false, Reason: mode + " audio mode needs an uploaded audio file"}
		}
		key := sessionKeyFor(SessionVideo, ckpt, req)
		reasons := []string{}
		if hasRefs {
			reasons = append(reasons, "refs via serve multipart")
		}
		if hasFrames {
			reasons = append(reasons, "first/last frame via serve multipart")
		}
		if hasLora {
			reasons = append(reasons, "LoRA loaded at serve startup")
		}
		if mode != "none" {
			reasons = append(reasons, "audio="+mode+" via serve options")
		}
		if len(reasons) == 0 {
			return Decision{UseServe: true, Key: key, Reason: "text-to-video via serve"}
		}
		return Decision{UseServe: true, Key: key, Reason: "video via serve (" + strings.Join(reasons, "; ") + ")"}
	default:
		return Decision{UseServe: false, Reason: fmt.Sprintf("unknown task kind %q", kind)}
	}
}

// ServeFactory builds one local-serve backend for a session.
type ServeFactory func(checkpoint string) (engine.Backend, error)

// OneshotFactory builds the one-shot backend used for fallback tasks.
type OneshotFactory func() engine.Backend

type Options struct {
	// Serve keeps the original checkpoint-only factory for simple callers.
	// ServeForSession is preferred when the caller must pass LoRA/settings from
	// SessionKey into the serve process; it wins when both are set.
	Serve           ServeFactory
	ServeForSession func(SessionKey) (engine.Backend, error)
	Oneshot         OneshotFactory
	// BuildOneshotPlan lazily fills spec.Plan (exe/args/prompt file) when a task
	// that was routed to serve must fall back to one-shot after Submit/Wait.
	// Queue specs for serve-routed tasks only carry Plan.OutPath, so without this
	// hook one-shot retry would fail with "empty execution plan".
	BuildOneshotPlan func(spec engine.JobSpec) (core.RenderPlan, error)
	// ComponentSig returns the current resolved component fingerprint; when it
	// changes between submits, the active serve session is restarted.
	ComponentSig func() string
	OnLog        func(string)
}

// Router routes each Submit to a serve session or the one-shot backend.
type Router struct {
	mu           sync.Mutex
	opt          Options
	serve        engine.Backend // current serve session (nil = none running)
	key          SessionKey     // key of the current serve session
	closed       bool
	ledgerBroken bool // serve hit the tela 0.6.1 ledger gate bug; use one-shot for this session
	sessions     int  // total serve sessions started (diagnostics)
}

func New(opt Options) *Router {
	return &Router{opt: opt}
}

func (r *Router) Name() string { return "router" }

func (r *Router) Capabilities() engine.Capabilities {
	return engine.Capabilities{SupportsQueue: true, SupportsImage: true, SupportsVideo: true, SupportsUpscale: true}
}

func (r *Router) logf(format string, args ...any) {
	fn := r.opt.OnLog
	if fn == nil {
		return
	}
	// Keep routing logs ordered with queue/backend logs. Callers use
	// non-blocking sinks (the UI enqueues to a channel), so this cannot stall
	// the scheduler.
	fn(fmt.Sprintf(format, args...))
}

// ensureServe returns the serve session for key, restarting it when the key
// changes. The caller must hold r.mu (the factory callback may take time; the
// scheduler is strictly serial so blocking here is fine).
func (r *Router) ensureServe(ctx context.Context, key SessionKey) (engine.Backend, error) {
	if r.serve != nil && r.key == key {
		return r.serve, nil
	}
	if r.serve != nil {
		r.logf("router: session switch %s → %s; stopping old serve", r.key, key)
		_ = r.serve.Close()
		r.serve = nil
	}
	var b engine.Backend
	var err error
	switch {
	case r.opt.ServeForSession != nil:
		b, err = r.opt.ServeForSession(key)
	case r.opt.Serve != nil:
		b, err = r.opt.Serve(key.Checkpoint)
	default:
		return nil, fmt.Errorf("router serve factory is not configured")
	}
	if err != nil {
		return nil, err
	}
	r.serve = b
	r.key = key
	r.sessions++
	r.logf("router: serve session started (%s)", key)
	return b, nil
}

// closeServeLocked stops the current serve session, freeing VRAM.
func (r *Router) closeServeLocked(reason string) {
	if r.serve == nil {
		return
	}
	r.logf("router: stopping serve session %s (%s)", r.key, reason)
	_ = r.serve.Close()
	r.serve = nil
	r.key = SessionKey{}
}

func (r *Router) Submit(ctx context.Context, spec engine.JobSpec) (engine.Job, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return nil, fmt.Errorf("router is closed")
	}
	d := Route(spec.Request.Kind, spec.Request)
	if d.UseServe && r.opt.ComponentSig != nil {
		d.Key.ComponentSig = r.opt.ComponentSig()
	}
	if d.UseServe && !r.ledgerBroken {
		b, err := r.ensureServe(ctx, d.Key)
		if err != nil {
			return nil, err
		}
		job, err := b.Submit(ctx, spec)
		if err != nil {
			if isLedgerGateError(err) && ctx.Err() == nil && r.opt.Oneshot != nil {
				r.ledgerBroken = true
				r.logf("router: serve submit reported %q (tela 0.6.1 bug, fixed in >=0.6.2); falling back to one-shot for this session", ledgerGateErrMarker)
				fb, fbErr := r.submitOneshotLocked(ctx, spec, "serve ledger gate failure")
				if fbErr != nil {
					return nil, fmt.Errorf("%w (oneshot fallback failed: %v)", err, fbErr)
				}
				return fb, nil
			}
			return nil, err
		}
		return &serveJob{r: r, cur: job, spec: spec}, nil
	}
	// Oneshot fallback: stop serve first so it does not compete for VRAM.
	if d.UseServe && r.ledgerBroken {
		d.Reason = "tela serve ledger gate unavailable earlier in this session (tela 0.6.1 runtime bug; upgrade engine to >=0.6.2); using one-shot"
	}
	r.logf("router: oneshot fallback (%s)", d.Reason)
	return r.submitOneshotLocked(ctx, spec, d.Reason)
}

// completeOneshotSpec returns spec with a runnable one-shot Plan, calling the
// configured lazy plan builder when the task originally routed to serve.
func (r *Router) completeOneshotSpec(spec engine.JobSpec) (engine.JobSpec, error) {
	if strings.TrimSpace(spec.Plan.Exe) != "" {
		return spec, nil
	}
	if r.opt.BuildOneshotPlan == nil {
		return spec, fmt.Errorf("one-shot plan is empty and router BuildOneshotPlan is not configured")
	}
	plan, err := r.opt.BuildOneshotPlan(spec)
	if err != nil {
		return spec, fmt.Errorf("build one-shot fallback plan: %w", err)
	}
	if strings.TrimSpace(plan.OutPath) == "" {
		plan.OutPath = spec.Plan.OutPath
	}
	spec.Plan = plan
	return spec, nil
}

// submitOneshotLocked stops any serve session and submits to one-shot. The
// caller must hold r.mu. One-shot jobs manage their own process lifetime via
// the job context / Cancel, so r.mu need not be held during Wait.
func (r *Router) submitOneshotLocked(ctx context.Context, spec engine.JobSpec, reason string) (engine.Job, error) {
	if r.serve != nil {
		r.closeServeLocked("oneshot task: " + reason)
	}
	if r.opt.Oneshot == nil {
		return nil, fmt.Errorf("router oneshot factory is not configured")
	}
	osSpec, err := r.completeOneshotSpec(spec)
	if err != nil {
		return nil, err
	}
	b := r.opt.Oneshot()
	return b.Submit(ctx, osSpec)
}

// serveJob wraps a serve job so the tela 0.6.1 ledger-gate failure (which for
// video jobs only surfaces asynchronously in Wait) transparently retries the
// same task via one-shot and stops further serve attempts on that runtime.
type serveJob struct {
	r    *Router
	spec engine.JobSpec

	mu  sync.Mutex
	cur engine.Job
}

func (j *serveJob) ID() string {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.cur.ID()
}

func (j *serveJob) Cancel() error {
	j.mu.Lock()
	cur := j.cur
	j.mu.Unlock()
	return cur.Cancel()
}

func (j *serveJob) Wait(ctx context.Context) (engine.Result, error) {
	j.mu.Lock()
	cur := j.cur
	j.mu.Unlock()
	res, err := cur.Wait(ctx)
	if err == nil || ctx.Err() != nil || !isLedgerGateError(err) {
		return res, err
	}
	// Serialize router state changes under r.mu, but release r.mu BEFORE
	// running/waiting on the one-shot process: UI status queries also take r.mu
	// and must not block for the duration of a render.
	j.r.mu.Lock()
	if j.r.closed || ctx.Err() != nil || j.r.opt.Oneshot == nil {
		j.r.mu.Unlock()
		return res, err
	}
	j.r.ledgerBroken = true
	j.r.logf("router: serve job failed with %q (tela 0.6.1 bug, fixed in >=0.6.2); retrying via one-shot and using one-shot for the rest of this session", ledgerGateErrMarker)
	j.r.closeServeLocked("ledger gate failure: " + ledgerGateErrMarker)
	var planBuilder func(engine.JobSpec) (core.RenderPlan, error)
	if j.r.opt.BuildOneshotPlan != nil {
		planBuilder = j.r.opt.BuildOneshotPlan
	}
	j.r.mu.Unlock()
	if ctx.Err() != nil {
		return res, err
	}
	osSpec := j.spec
	if strings.TrimSpace(osSpec.Plan.Exe) == "" {
		if planBuilder == nil {
			return res, fmt.Errorf("oneshot fallback after serve ledger gate failure failed: one-shot plan is empty and BuildOneshotPlan is not configured (original error: %v)", err)
		}
		plan, pErr := planBuilder(osSpec)
		if pErr != nil {
			return res, fmt.Errorf("oneshot fallback after serve ledger gate failure failed: build plan: %w (original error: %v)", pErr, err)
		}
		if strings.TrimSpace(plan.OutPath) == "" {
			plan.OutPath = osSpec.Plan.OutPath
		}
		osSpec.Plan = plan
	}
	if ctx.Err() != nil {
		return res, ctx.Err()
	}
	next, subErr := j.r.opt.Oneshot().Submit(ctx, osSpec)
	if subErr != nil {
		return res, fmt.Errorf("oneshot fallback after serve ledger gate failure failed: %w (original error: %v)", subErr, err)
	}
	j.mu.Lock()
	j.cur = next
	j.mu.Unlock()
	return next.Wait(ctx)
}

func (r *Router) Close() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.closed = true
	r.closeServeLocked("router close (queue stop/pause/finish)")
	return nil
}

// ServerInfo implements queue.ServerInfoProvider without importing the queue
// package, so the scheduler can persist the active serve endpoint/PID.
func (r *Router) ServerInfo() (listen string, pid int) { return r.ServeInfo() }

// ServeInfo reports the current serve session for the queue file (listen/PID),
// mirroring queue.ServerInfoProvider. Delegates to the active session backend.
func (r *Router) ServeInfo() (listen string, pid int) {
	r.mu.Lock()
	b := r.serve
	r.mu.Unlock()
	if b == nil {
		return "", 0
	}
	if sip, ok := b.(interface{ ServerInfo() (string, int) }); ok {
		return sip.ServerInfo()
	}
	return "", 0
}

// Session reports the active serve session key ("", none).
func (r *Router) Session() SessionKey {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.key
}

// SessionCount reports how many serve sessions were started (diagnostics).
func (r *Router) SessionCount() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.sessions
}

var (
	_ engine.Backend                          = (*Router)(nil)
	_ interface{ ServerInfo() (string, int) } = (*Router)(nil)
)
