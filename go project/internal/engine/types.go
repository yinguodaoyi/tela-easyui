package engine

import (
	"context"

	"telah3/internal/core"
)

type TaskKind string

const (
	TaskKindImage   TaskKind = "image"
	TaskKindRef2V   TaskKind = "ref2v"
	TaskKindFL2VA   TaskKind = "fl2va"
	TaskKindUpscale TaskKind = "upscale"
)

type Request struct {
	Kind        TaskKind
	Prompt      string
	Images      []string
	Videos      []string
	Audios      []string
	FirstFrame  string
	LastFrame   string
	Size        string
	Orientation string
	VRAM        string
	Frames      int
	Seed        int
	Audio       bool
	AudioMode   string // none|generate|voiceRef|track
	Prefix      string
	LoraFile    string
	LoraWeight  string
	LoraSampler string
	LoraShift   string
	LoraKnots   string
	LoraSteps   int
	UpscaleMode string
	VideoPath   string
	OutputDir   string
}

// Backend is the execution backend abstraction.
// oneshot: local one-process-per-task execution (current behavior).
// localserve: local tela serve (queue execution, Phase 3+).
type Backend interface {
	Name() string
	Capabilities() Capabilities
	Submit(ctx context.Context, spec JobSpec) (Job, error)
	Close() error
}

type Capabilities struct {
	SupportsQueue   bool
	SupportsImage   bool
	SupportsVideo   bool
	SupportsUpscale bool
}

type JobSpec struct {
	Plan    core.RenderPlan
	Request Request
}

type Result struct {
	OutPath  string
	TempPath string
}

type Job interface {
	ID() string
	Wait(ctx context.Context) (Result, error)
	Cancel() error
}
