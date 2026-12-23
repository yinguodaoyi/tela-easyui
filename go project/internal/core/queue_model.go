package core

import (
	"fmt"
	"strings"
	"time"
)

type QueueState string

const (
	QueueStateIdle     QueueState = "idle"
	QueueStateRunning  QueueState = "running"
	QueueStatePaused   QueueState = "paused"
	QueueStateStopping QueueState = "stopping"
)

type TaskStatus string

const (
	TaskStatusPending     TaskStatus = "pending"
	TaskStatusSubmitting  TaskStatus = "submitting"
	TaskStatusQueued      TaskStatus = "queued"
	TaskStatusRunning     TaskStatus = "running"
	TaskStatusSucceeded   TaskStatus = "succeeded"
	TaskStatusFailed      TaskStatus = "failed"
	TaskStatusCanceled    TaskStatus = "canceled"
	TaskStatusInterrupted TaskStatus = "interrupted"
)

type QueueFile struct {
	Version     int           `json:"version"`
	QueueState  QueueState    `json:"queueState"`
	PauseReason string        `json:"pauseReason,omitempty"`
	Settings    QueueSettings `json:"settings"`
	Server      QueueServer   `json:"server,omitempty"`
	Tasks       []TaskRecord  `json:"tasks"`
}

type QueueServer struct {
	Listen            string `json:"listen,omitempty"`
	PID               int    `json:"pid,omitempty"`
	RunCountSinceBoot int    `json:"runCountSinceBoot,omitempty"`
}

type QueueSettings struct {
	RecycleAfterN       int  `json:"recycleAfterN"`
	AutoResumeOnStartup bool `json:"autoResumeOnStartup"`
}

type TaskRecord struct {
	ID           string      `json:"id"`
	CreatedAt    string      `json:"createdAt"`
	SourceTaskID string      `json:"sourceTaskId,omitempty"`
	Status       TaskStatus  `json:"status"`
	Mode         string      `json:"mode"`
	Title        string      `json:"title,omitempty"`
	Prompt       string      `json:"prompt,omitempty"`
	Params       TaskParams  `json:"params"`
	Inputs       TaskInputs  `json:"inputs"`
	Output       TaskOutput  `json:"output"`
	Runtime      TaskRuntime `json:"runtime"`
}

type TaskParams struct {
	Size         string `json:"size,omitempty"`
	Orientation  string `json:"orientation,omitempty"`
	Vram         string `json:"vram,omitempty"`
	Frames       string `json:"frames,omitempty"`
	Seconds      string `json:"seconds,omitempty"`
	ByFrames     bool   `json:"byFrames,omitempty"`
	Seed         int    `json:"seed"`
	Audio        bool   `json:"audio"`
	AudioMode    string `json:"audioMode,omitempty"` // none|generate|voiceRef|track
	RefLora      string `json:"refLora,omitempty"`
	FLLora       string `json:"flLora,omitempty"`
	UpscaleMode  string `json:"upscaleMode,omitempty"`
	OutputPrefix string `json:"outputPrefix,omitempty"`
}

type TaskInputs struct {
	Images       []string `json:"images,omitempty"`
	Videos       []string `json:"videos,omitempty"`
	Audios       []string `json:"audios,omitempty"`
	FirstFrame   string   `json:"firstFrame,omitempty"`
	LastFrame    string   `json:"lastFrame,omitempty"`
	UpscaleInput string   `json:"upscaleInput,omitempty"`
}

type TaskOutput struct {
	Dir      string `json:"dir,omitempty"`
	Prefix   string `json:"prefix,omitempty"`
	BaseNum  int    `json:"baseNum,omitempty"`
	Version  int    `json:"version,omitempty"`
	FileName string `json:"fileName,omitempty"`
	Path     string `json:"path,omitempty"`
	Ext      string `json:"ext,omitempty"`
}

type TaskRuntime struct {
	AttemptCount int    `json:"attemptCount,omitempty"`
	ServerJobID  string `json:"serverJobId,omitempty"`
	StartedAt    string `json:"startedAt,omitempty"`
	FinishedAt   string `json:"finishedAt,omitempty"`
	ExitCode     *int   `json:"exitCode,omitempty"`
	Error        string `json:"error,omitempty"`
	LogPath      string `json:"logPath,omitempty"`
}

func DefaultQueueFile() QueueFile {
	return QueueFile{
		Version:    1,
		QueueState: QueueStateIdle,
		Settings:   QueueSettings{RecycleAfterN: 10},
		Tasks:      []TaskRecord{},
	}
}

func NormalizeQueue(q QueueFile) QueueFile {
	def := DefaultQueueFile()
	if q.Version <= 0 {
		q.Version = def.Version
	}
	switch q.QueueState {
	case QueueStateIdle, QueueStateRunning, QueueStatePaused, QueueStateStopping:
	default:
		q.QueueState = QueueStateIdle
	}
	if q.Settings.RecycleAfterN < 0 || q.Settings.RecycleAfterN > 50 {
		q.Settings.RecycleAfterN = def.Settings.RecycleAfterN
	}
	// RecycleAfterN == 0 means disabled.
	if q.Tasks == nil {
		q.Tasks = []TaskRecord{}
	}
	for i := range q.Tasks {
		q.Tasks[i] = normalizeTask(q.Tasks[i])
	}
	return q
}

func normalizeTask(t TaskRecord) TaskRecord {
	if strings.TrimSpace(t.ID) == "" {
		t.ID = fmt.Sprintf("tsk_%d", time.Now().UnixNano())
	}
	switch t.Status {
	case TaskStatusPending, TaskStatusSubmitting, TaskStatusQueued, TaskStatusRunning, TaskStatusSucceeded, TaskStatusFailed, TaskStatusCanceled, TaskStatusInterrupted:
	default:
		t.Status = TaskStatusPending
	}
	if t.Output.Version <= 0 {
		t.Output.Version = 1
	}
	if t.Params.Orientation == "" {
		t.Params.Orientation = "auto"
	}
	return t
}

// RecoverQueueAfterCrash converts interrupted runtime states into resumable
// pending tasks. It is safe to call on every startup.
func RecoverQueueAfterCrash(q QueueFile, now time.Time) (QueueFile, bool) {
	q = NormalizeQueue(q)
	changed := false
	interrupted := 0
	for i := range q.Tasks {
		switch q.Tasks[i].Status {
		case TaskStatusRunning, TaskStatusSubmitting, TaskStatusQueued, TaskStatusInterrupted:
			t := q.Tasks[i]
			t.Status = TaskStatusPending
			t.Runtime.AttemptCount++
			t.Runtime.Error = "interrupted by previous app exit/power loss; moved back to pending"
			t.Runtime.FinishedAt = now.Format(time.RFC3339)
			t.Runtime.ServerJobID = ""
			q.Tasks[i] = t
			changed = true
			interrupted++
		}
	}
	if q.QueueState == QueueStateRunning || q.QueueState == QueueStateStopping || interrupted > 0 {
		q.QueueState = QueueStatePaused
		if interrupted > 0 {
			q.PauseReason = "crash_recovery"
		} else if q.PauseReason == "" {
			q.PauseReason = "recovery"
		}
		changed = true
	}
	return q, changed
}

func (q *QueueFile) NextPendingIndex() int {
	for i := range q.Tasks {
		if q.Tasks[i].Status == TaskStatusPending {
			return i
		}
	}
	return -1
}

func (q *QueueFile) HasPending() bool { return q.NextPendingIndex() >= 0 }

func (q *QueueFile) TaskByID(id string) *TaskRecord {
	for i := range q.Tasks {
		if q.Tasks[i].ID == id {
			return &q.Tasks[i]
		}
	}
	return nil
}
