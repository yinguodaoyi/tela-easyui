package core

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestQueueRecoverAfterCrashMarksRunningTasksPending(t *testing.T) {
	q := DefaultQueueFile()
	q.QueueState = QueueStateRunning
	q.Tasks = []TaskRecord{{
		ID:      "t1",
		Status:  TaskStatusRunning,
		Output:  TaskOutput{Version: 1},
		Runtime: TaskRuntime{ServerJobID: "job1"},
	}, {
		ID:     "t2",
		Status: TaskStatusQueued,
		Output: TaskOutput{Version: 1},
	}, {
		ID:     "t3",
		Status: TaskStatusInterrupted,
		Output: TaskOutput{Version: 1},
	}}

	got, changed := RecoverQueueAfterCrash(q, time.Date(2026, 12, 17, 0, 0, 0, 0, time.UTC))
	if !changed {
		t.Fatal("expected changed")
	}
	if got.QueueState != QueueStatePaused || got.PauseReason != "crash_recovery" {
		t.Fatalf("queue state=%s reason=%s", got.QueueState, got.PauseReason)
	}
	for _, id := range []string{"t1", "t2", "t3"} {
		task := got.TaskByID(id)
		if task == nil {
			t.Fatalf("missing %s", id)
		}
		if task.Status != TaskStatusPending {
			t.Fatalf("%s status=%s", id, task.Status)
		}
		if task.Runtime.AttemptCount != 1 {
			t.Fatalf("%s attempts=%d", id, task.Runtime.AttemptCount)
		}
		if task.Runtime.ServerJobID != "" {
			t.Fatalf("%s serverJobId should be cleared", id)
		}
	}
}

func TestSaveLoadQueueRoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "telah3-queue.json")
	q := DefaultQueueFile()
	q.QueueState = QueueStatePaused
	q.Tasks = append(q.Tasks, TaskRecord{ID: "t1", Status: TaskStatusPending, Mode: "image", Output: TaskOutput{Version: 1}})
	if err := SaveQueue(path, q); err != nil {
		t.Fatal(err)
	}
	got, err := LoadQueue(path)
	if err != nil {
		t.Fatal(err)
	}
	if got.QueueState != QueueStatePaused || len(got.Tasks) != 1 || got.Tasks[0].ID != "t1" {
		t.Fatalf("unexpected queue: %+v", got)
	}
	if _, err := os.Stat(path + ".tmp"); !os.IsNotExist(err) {
		t.Fatalf("tmp file should not remain, err=%v", err)
	}
}

func TestSaveQueueAtomicFailureDoesNotCorruptOriginal(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "telah3-queue.json")
	orig := DefaultQueueFile()
	orig.QueueState = QueueStatePaused
	orig.PauseReason = "keep-me"
	orig.Tasks = append(orig.Tasks, TaskRecord{ID: "orig", Status: TaskStatusPending, Mode: "image", Output: TaskOutput{Version: 1}})
	if err := SaveQueue(path, orig); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	// Force WriteFile(tmp) to fail by making tmp path a directory.
	if err := os.Mkdir(path+".tmp", 0o755); err != nil {
		t.Fatal(err)
	}

	bad := DefaultQueueFile()
	bad.QueueState = QueueStateRunning
	bad.Tasks = append(bad.Tasks, TaskRecord{ID: "bad", Status: TaskStatusRunning, Mode: "image", Output: TaskOutput{Version: 1}})
	if err := SaveQueue(path, bad); err == nil {
		t.Fatal("expected save error")
	}

	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != string(before) {
		t.Fatalf("original queue file changed on failed save:\nbefore=%s\nafter=%s", string(before), string(after))
	}
	got, err := LoadQueue(path)
	if err != nil {
		t.Fatal(err)
	}
	if got.QueueState != QueueStatePaused || got.PauseReason != "keep-me" || len(got.Tasks) != 1 || got.Tasks[0].ID != "orig" {
		t.Fatalf("unexpected recovered original: %+v", got)
	}
}

func TestReserveOutputVersion(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "tela-easyui_0001.mp4"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := ReserveOutputVersion(dir, "tela-easyui", 1, 0, ".mp4", nil)
	if err != nil {
		t.Fatal(err)
	}
	if out.FileName != "tela-easyui_0001_v002.mp4" {
		t.Fatalf("got %s", out.FileName)
	}
	out2, err := ReserveOutputPath(dir, "tela-easyui", ".mp4", 1, nil)
	if err != nil {
		t.Fatal(err)
	}
	if out2.FileName != "tela-easyui_0002.mp4" {
		t.Fatalf("got %s", out2.FileName)
	}
}

func TestReserveOutputPathAvoidsReservedNames(t *testing.T) {
	dir := t.TempDir()
	reserved := map[string]struct{}{}
	a, err := ReserveOutputPath(dir, "tela-easyui", ".mp4", 1, reserved)
	if err != nil {
		t.Fatal(err)
	}
	b, err := ReserveOutputPath(dir, "tela-easyui", ".mp4", 1, reserved)
	if err != nil {
		t.Fatal(err)
	}
	if a.FileName != "tela-easyui_0001.mp4" || b.FileName != "tela-easyui_0002.mp4" {
		t.Fatalf("got %s %s", a.FileName, b.FileName)
	}
}

func TestReserveOutputVersionSkipsExistingV002(t *testing.T) {
	dir := t.TempDir()
	names := []string{"tela-easyui_0001.mp4", "tela-easyui_0001_v002.mp4"}
	for _, n := range names {
		if err := os.WriteFile(filepath.Join(dir, n), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	out, err := ReserveOutputVersion(dir, "tela-easyui", 1, 0, ".mp4", nil)
	if err != nil {
		t.Fatal(err)
	}
	if out.FileName != "tela-easyui_0001_v003.mp4" {
		t.Fatalf("got %s", out.FileName)
	}
}

func TestRecoverQueueAfterCrashRunningQueueNoInterruptedTasks(t *testing.T) {
	q := DefaultQueueFile()
	q.QueueState = QueueStateRunning
	q.Tasks = []TaskRecord{{ID: "t1", Status: TaskStatusSucceeded, Output: TaskOutput{Version: 1}}}
	got, changed := RecoverQueueAfterCrash(q, time.Now())
	if !changed {
		t.Fatal("expected changed")
	}
	if got.QueueState != QueueStatePaused {
		t.Fatalf("state=%s", got.QueueState)
	}
}
