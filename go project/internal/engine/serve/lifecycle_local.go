package serve

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"syscall"
	"time"
)

const (
	createNoWindow        = 0x08000000
	createNewProcessGroup = 0x00000200
)

type LocalServeLifecycle struct {
	mu      sync.Mutex
	cmd     *exec.Cmd
	logs    []string
	onLine  func(string)
	baseURL string
}

func NewLocalServeLifecycle(onLine func(string)) *LocalServeLifecycle {
	return &LocalServeLifecycle{onLine: onLine}
}

func (l *LocalServeLifecycle) Start(ctx context.Context, opt StartOptions) (Endpoint, error) {
	l.mu.Lock()
	if l.cmd != nil {
		ep := Endpoint{BaseURL: l.baseURL}
		l.mu.Unlock()
		return ep, nil
	}
	l.mu.Unlock()

	if strings.TrimSpace(opt.Exe) == "" {
		return Endpoint{}, fmt.Errorf("serve exe is empty")
	}
	if strings.TrimSpace(opt.Listen) == "" {
		opt.Listen = "127.0.0.1:8765"
	}
	if strings.TrimSpace(opt.ModelsDir) == "" {
		return Endpoint{}, fmt.Errorf("serve models dir is empty")
	}
	if strings.TrimSpace(opt.Checkpoint) == "" {
		return Endpoint{}, fmt.Errorf("serve checkpoint is empty")
	}
	if opt.MaxQueue <= 0 {
		opt.MaxQueue = 2
	}
	if opt.JobTTL <= 0 {
		opt.JobTTL = 600 * time.Second
	}

	args := []string{"serve", "--listen", opt.Listen, "--models", opt.ModelsDir, "--checkpoint", opt.Checkpoint,
		"--max-queue", fmt.Sprintf("%d", opt.MaxQueue), "--job-ttl-s", fmt.Sprintf("%d", int(opt.JobTTL.Seconds()))}
	args = append(args, opt.ExtraArgs...)

	cmd := exec.Command(opt.Exe, args...)
	cmd.Dir = opt.WorkDir
	if len(opt.Env) > 0 {
		cmd.Env = opt.Env
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow | createNewProcessGroup}

	pr, pw, err := os.Pipe()
	if err != nil {
		return Endpoint{}, err
	}
	cmd.Stdout = pw
	cmd.Stderr = pw
	if err := cmd.Start(); err != nil {
		_ = pr.Close()
		_ = pw.Close()
		return Endpoint{}, err
	}
	_ = pw.Close()

	baseURL := "http://" + opt.Listen
	l.mu.Lock()
	l.cmd = cmd
	l.baseURL = baseURL
	l.mu.Unlock()

	go l.pump(pr)
	go func() {
		_ = cmd.Wait()
		_ = pr.Close()
		l.mu.Lock()
		if l.cmd == cmd {
			l.cmd = nil
		}
		l.mu.Unlock()
	}()

	client := NewClient(baseURL)
	if err := waitReady(ctx, client, 12*time.Minute); err != nil {
		_ = l.Stop(context.Background())
		return Endpoint{}, err
	}
	return Endpoint{BaseURL: baseURL}, nil
}

func waitReady(ctx context.Context, client *Client, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	var lastErr error
	for time.Now().Before(deadline) {
		h, err := client.Health(ctx)
		if err == nil && h.Ready {
			return nil
		}
		if err != nil {
			lastErr = err
		} else {
			lastErr = fmt.Errorf("serve not ready: status=%s stage=%s", h.Status, h.Stage)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(2 * time.Second):
		}
	}
	if lastErr != nil {
		return fmt.Errorf("serve readiness timeout: %w", lastErr)
	}
	return fmt.Errorf("serve readiness timeout")
}

func (l *LocalServeLifecycle) Stop(ctx context.Context) error {
	l.mu.Lock()
	cmd := l.cmd
	l.cmd = nil
	l.mu.Unlock()
	if cmd == nil || cmd.Process == nil {
		return nil
	}
	kill := exec.Command("taskkill", "/PID", fmt.Sprintf("%d", cmd.Process.Pid), "/T", "/F")
	kill.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow | createNewProcessGroup}
	_ = kill.Run()
	done := make(chan struct{})
	go func() { _ = cmd.Wait(); close(done) }()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(10 * time.Second):
		return fmt.Errorf("timeout waiting for serve process to exit")
	}
}

func (l *LocalServeLifecycle) Endpoint() Endpoint {
	l.mu.Lock()
	defer l.mu.Unlock()
	return Endpoint{BaseURL: l.baseURL}
}

// PID reports the current serve process id, or 0 when no process is running.
func (l *LocalServeLifecycle) PID() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.cmd == nil || l.cmd.Process == nil {
		return 0
	}
	return l.cmd.Process.Pid
}

func (l *LocalServeLifecycle) Logs() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := make([]string, len(l.logs))
	copy(out, l.logs)
	return out
}

func (l *LocalServeLifecycle) pump(r io.ReadCloser) {
	defer r.Close()
	br := bufio.NewReaderSize(r, 64*1024)
	for {
		line, err := br.ReadString('\n')
		line = strings.TrimRight(line, "\r\n")
		line = strings.TrimSpace(line)
		if line != "" {
			l.mu.Lock()
			l.logs = append(l.logs, line)
			if len(l.logs) > 2000 {
				l.logs = append([]string{}, l.logs[len(l.logs)-1000:]...)
			}
			cb := l.onLine
			l.mu.Unlock()
			if cb != nil {
				cb(line)
			}
		}
		if err != nil {
			return
		}
	}
}
