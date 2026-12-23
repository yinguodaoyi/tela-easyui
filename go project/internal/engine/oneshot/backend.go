package oneshot

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"telah3/internal/core"
	"telah3/internal/engine"
)

const (
	createNoWindow        = 0x08000000
	createNewProcessGroup = 0x00000200
)

type Options struct {
	WorkDir string
	Env     []string
	OnLine  func(string)
}

type Backend struct {
	opt Options
}

func New(opt Options) *Backend { return &Backend{opt: opt} }

func (b *Backend) Name() string { return "oneshot" }

func (b *Backend) Capabilities() engine.Capabilities {
	return engine.Capabilities{SupportsImage: true, SupportsVideo: true, SupportsUpscale: true}
}

func (b *Backend) Submit(ctx context.Context, spec engine.JobSpec) (engine.Job, error) {
	plan := spec.Plan
	if plan.Exe == "" {
		return nil, fmt.Errorf("empty execution plan")
	}
	if err := os.MkdirAll(filepath.Dir(plan.OutPath), 0o755); err != nil {
		return nil, err
	}
	workDir := b.opt.WorkDir
	if strings.TrimSpace(workDir) == "" {
		workDir = filepath.Dir(plan.Exe)
	}
	cmd := exec.Command(plan.Exe, plan.Args...)
	cmd.Dir = workDir
	if len(b.opt.Env) > 0 {
		cmd.Env = b.opt.Env
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow | createNewProcessGroup}

	pr, pw, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	cmd.Stdout = pw
	cmd.Stderr = pw
	if err := cmd.Start(); err != nil {
		_ = pr.Close()
		_ = pw.Close()
		return nil, err
	}
	// Parent no longer needs write end; child/process holds it.
	_ = pw.Close()

	j := &job{
		id:     fmt.Sprintf("oneshot-%d", time.Now().UnixNano()),
		plan:   plan,
		cmd:    cmd,
		pr:     pr,
		onLine: b.opt.OnLine,
		done:   make(chan struct{}),
	}
	go j.pump()
	go j.wait()
	return j, nil
}

func (b *Backend) Close() error { return nil }

type job struct {
	id     string
	plan   core.RenderPlan
	cmd    *exec.Cmd
	pr     *os.File
	onLine func(string)

	mu        sync.Mutex
	cancelled bool
	result    engine.Result
	err       error
	done      chan struct{}
}

func (j *job) ID() string { return j.id }

func (j *job) wait() {
	err := j.cmd.Wait()
	j.mu.Lock()
	j.err = err
	j.result = engine.Result{OutPath: j.plan.OutPath, TempPath: j.plan.TempOutPath}
	j.mu.Unlock()
	close(j.done)
}

func (j *job) pump() {
	defer j.pr.Close()
	br := bufio.NewReaderSize(j.pr, 64*1024)
	for {
		chunk, err := br.ReadString('\n')
		if chunk != "" {
			for _, line := range strings.FieldsFunc(chunk, func(c rune) bool { return c == '\r' || c == '\n' }) {
				line = cleanLine(line)
				if line == "" {
					continue
				}
				if j.onLine != nil {
					j.onLine(line)
				}
			}
		}
		if err != nil {
			return
		}
	}
}

func (j *job) Wait(ctx context.Context) (engine.Result, error) {
	select {
	case <-j.done:
		j.mu.Lock()
		res, err, cancelled := j.result, j.err, j.cancelled
		j.mu.Unlock()
		if cancelled {
			if err == nil {
				err = context.Canceled
			}
			return res, err
		}
		return res, err
	case <-ctx.Done():
		_ = j.Cancel()
		return engine.Result{OutPath: j.plan.OutPath, TempPath: j.plan.TempOutPath}, ctx.Err()
	}
}

func (j *job) Cancel() error {
	j.mu.Lock()
	if j.cancelled {
		j.mu.Unlock()
		return nil
	}
	j.cancelled = true
	cmd := j.cmd
	j.mu.Unlock()
	if cmd == nil || cmd.Process == nil {
		return nil
	}
	kill := exec.Command("taskkill", "/PID", fmt.Sprintf("%d", cmd.Process.Pid), "/T", "/F")
	kill.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow | createNewProcessGroup}
	if err := kill.Run(); err != nil {
		_ = cmd.Process.Kill()
	}
	return nil
}

func cleanLine(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	esc := false
	bracket := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if esc {
			if c == '[' {
				bracket = true
				continue
			}
			if bracket {
				if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') {
					esc = false
					bracket = false
				}
				continue
			}
			esc = false
			continue
		}
		if c == 0x1b {
			esc = true
			bracket = false
			continue
		}
		if c == '\t' {
			b.WriteString("    ")
			continue
		}
		b.WriteByte(c)
	}
	return strings.TrimRight(b.String(), " ")
}
