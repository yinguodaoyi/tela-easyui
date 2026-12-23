package core

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

func QueuePath() string {
	return filepath.Join(ConfigDir(), "telah3-queue.json")
}

func LoadQueue(path string) (QueueFile, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return DefaultQueueFile(), nil
		}
		return QueueFile{}, err
	}
	var q QueueFile
	if err := json.Unmarshal(b, &q); err != nil {
		return QueueFile{}, fmt.Errorf("parse queue file: %w", err)
	}
	q = NormalizeQueue(q)
	return q, nil
}

func SaveQueue(path string, q QueueFile) error {
	q = NormalizeQueue(q)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(q, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// SaveQueueAtomic is an explicit name for callers that care about durability.
func SaveQueueAtomic(path string, q QueueFile) error { return SaveQueue(path, q) }
