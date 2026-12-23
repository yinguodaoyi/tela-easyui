// Package fake provides a deterministic engine.Backend for scheduler tests.
package fake

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"telah3/internal/core"
	"telah3/internal/engine"
)

type Stats struct {
	Submitted  int
	Closed     int
	Canceled   int
	MaxActive  int
	ActiveJobs int
}

// Backend implements engine.Backend without invoking tela. Each Submit starts
// one job; the scheduler is expected to keep at most one active.
type Backend struct {
	mu sync.Mutex

	delay      time.Duration
	failSubmit map[int]error
	failWait   map[int]error
	submitted  int
	closed     int
	canceled   int
	active     int
	maxActive  int
	listen     string
	pid        int
}

func New() *Backend {
	return &Backend{delay: time.Millisecond}
}

func (b *Backend) Name() string { return "fake" }

func (b *Backend) Capabilities() engine.Capabilities {
	return engine.Capabilities{SupportsQueue: true, SupportsImage: true, SupportsVideo: true, SupportsUpscale: true}
}

func (b *Backend) SetDelay(d time.Duration) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.delay = d
}

func (b *Backend) FailSubmit(n int, err error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.failSubmit == nil {
		b.failSubmit = map[int]error{}
	}
	b.failSubmit[n] = err
}

func (b *Backend) FailWait(n int, err error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.failWait == nil {
		b.failWait = map[int]error{}
	}
	b.failWait[n] = err
}

// SetServerInfo lets tests verify optional server-info persistence.
func (b *Backend) SetServerInfo(listen string, pid int) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.listen = listen
	b.pid = pid
}

func (b *Backend) ServerInfo() (string, int) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.listen, b.pid
}

func (b *Backend) Stats() Stats {
	b.mu.Lock()
	defer b.mu.Unlock()
	return Stats{Submitted: b.submitted, Closed: b.closed, Canceled: b.canceled, MaxActive: b.maxActive, ActiveJobs: b.active}
}

func (b *Backend) Close() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.closed++
	return nil
}

func (b *Backend) Submit(ctx context.Context, spec engine.JobSpec) (engine.Job, error) {
	b.mu.Lock()
	b.submitted++
	n := b.submitted
	if err := b.failSubmit[n]; err != nil {
		b.mu.Unlock()
		return nil, err
	}
	if b.active > 0 {
		b.mu.Unlock()
		return nil, fmt.Errorf("fake backend detected concurrent submit")
	}
	b.active++
	if b.active > b.maxActive {
		b.maxActive = b.active
	}
	delay := b.delay
	waitErr := b.failWait[n]
	b.mu.Unlock()

	jobCtx, cancel := context.WithCancel(ctx)
	j := &Job{
		id:      fmt.Sprintf("fake-%d", n),
		plan:    spec.Plan,
		backend: b,
		ctx:     jobCtx,
		cancel:  cancel,
		delay:   delay,
		waitErr: waitErr,
		done:    make(chan struct{}),
	}
	go j.run()
	return j, nil
}

type Job struct {
	id      string
	plan    core.RenderPlan
	backend *Backend
	ctx     context.Context
	cancel  context.CancelFunc
	delay   time.Duration
	waitErr error
	done    chan struct{}

	mu     sync.Mutex
	result engine.Result
	err    error
}

func (j *Job) ID() string { return j.id }

func (j *Job) run() {
	defer close(j.done)
	defer func() {
		j.backend.mu.Lock()
		j.backend.active--
		j.backend.mu.Unlock()
	}()

	if j.waitErr != nil {
		j.mu.Lock()
		j.err = j.waitErr
		j.result = engine.Result{OutPath: j.plan.OutPath, TempPath: j.plan.TempOutPath}
		j.mu.Unlock()
		return
	}
	if j.delay > 0 {
		timer := time.NewTimer(j.delay)
		select {
		case <-j.ctx.Done():
			if !timer.Stop() {
				<-timer.C
			}
			j.mu.Lock()
			j.err = j.ctx.Err()
			j.result = engine.Result{OutPath: j.plan.OutPath, TempPath: j.plan.TempOutPath}
			j.mu.Unlock()
			return
		case <-timer.C:
		}
	}
	if err := WriteOutput(j.plan.OutPath); err != nil {
		j.mu.Lock()
		j.err = err
		j.result = engine.Result{OutPath: j.plan.OutPath, TempPath: j.plan.TempOutPath}
		j.mu.Unlock()
		return
	}
	j.mu.Lock()
	j.result = engine.Result{OutPath: j.plan.OutPath, TempPath: j.plan.TempOutPath}
	j.mu.Unlock()
}

func (j *Job) Wait(ctx context.Context) (engine.Result, error) {
	select {
	case <-j.done:
		j.mu.Lock()
		defer j.mu.Unlock()
		return j.result, j.err
	case <-ctx.Done():
		return engine.Result{OutPath: j.plan.OutPath, TempPath: j.plan.TempOutPath}, ctx.Err()
	}
}

func (j *Job) Cancel() error {
	j.backend.mu.Lock()
	j.backend.canceled++
	j.backend.mu.Unlock()
	j.cancel()
	return nil
}

var (
	_ engine.Backend = (*Backend)(nil)
	_ engine.Job     = (*Job)(nil)
)

// WriteOutput writes a tiny placeholder so tests can assert real file output.
func WriteOutput(path string) error {
	if stringsTrim(path) == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, []byte("fake output"), 0o644)
}

func stringsTrim(s string) string {
	for len(s) > 0 && (s[0] == ' ' || s[0] == '\t' || s[0] == '\r' || s[0] == '\n') {
		s = s[1:]
	}
	for len(s) > 0 && (s[len(s)-1] == ' ' || s[len(s)-1] == '\t' || s[len(s)-1] == '\r' || s[len(s)-1] == '\n') {
		s = s[:len(s)-1]
	}
	return s
}
