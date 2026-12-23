package core

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

var outputNameRe = regexp.MustCompile(`^(?P<prefix>.+)_(?P<num>\d+)(?:[._-]v(?P<ver>\d+))?(?P<ext>\.[^.]+)$`)

// ParseOutputName parses names like prefix_0001.mp4 and prefix_0001_v002.mp4.
func ParseOutputName(name string) (prefix string, baseNum int, version int, ext string, ok bool) {
	m := outputNameRe.FindStringSubmatch(name)
	if m == nil {
		return "", 0, 0, "", false
	}
	prefix = m[1]
	n, err1 := strconv.Atoi(m[2])
	if err1 != nil {
		return "", 0, 0, "", false
	}
	version = 1
	if m[3] != "" {
		v, err := strconv.Atoi(m[3])
		if err != nil || v < 1 {
			return "", 0, 0, "", false
		}
		version = v
	}
	ext = strings.ToLower(m[4])
	return prefix, n, version, ext, true
}

func NextOutputBaseNum(dir, prefix, ext string) (int, error) {
	prefix = SanitizePrefix(prefix)
	if strings.TrimSpace(ext) == "" {
		ext = ".mp4"
	}
	if !strings.HasPrefix(ext, ".") {
		ext = "." + ext
	}
	ext = strings.ToLower(ext)
	entries, err := os.ReadDir(dir)
	if err != nil && !os.IsNotExist(err) {
		return 0, err
	}
	max := 0
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		p, n, _, ex, ok := ParseOutputName(e.Name())
		if !ok || p != prefix || ex != ext {
			continue
		}
		if n > max {
			max = n
		}
	}
	return max + 1, nil
}

func NextOutputVersion(dir, prefix string, baseNum int, ext string) (int, error) {
	prefix = SanitizePrefix(prefix)
	if strings.TrimSpace(ext) == "" {
		ext = ".mp4"
	}
	if !strings.HasPrefix(ext, ".") {
		ext = "." + ext
	}
	ext = strings.ToLower(ext)
	entries, err := os.ReadDir(dir)
	if err != nil && !os.IsNotExist(err) {
		return 0, err
	}
	max := 0
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		p, n, v, ex, ok := ParseOutputName(e.Name())
		if !ok || p != prefix || n != baseNum || ex != ext {
			continue
		}
		if v > max {
			max = v
		}
	}
	if max == 0 {
		return 1, nil
	}
	return max + 1, nil
}

func BuildOutputFileName(prefix string, baseNum int, version int, ext string) string {
	prefix = SanitizePrefix(prefix)
	if !strings.HasPrefix(ext, ".") {
		ext = "." + ext
	}
	ext = strings.ToLower(ext)
	if version <= 1 {
		return fmt.Sprintf("%s_%04d%s", prefix, baseNum, ext)
	}
	return fmt.Sprintf("%s_%04d_v%03d%s", prefix, baseNum, version, ext)
}

func ReserveOutputPath(dir, prefix, ext string, version int, reserved map[string]struct{}) (TaskOutput, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return TaskOutput{}, err
	}
	baseNum, err := NextOutputBaseNum(dir, prefix, ext)
	if err != nil {
		return TaskOutput{}, err
	}
	if version <= 0 {
		version = 1
	}
	for {
		name := BuildOutputFileName(prefix, baseNum, version, ext)
		path := filepath.Join(dir, name)
		key := strings.ToLower(path)
		if _, exists := reserved[key]; !exists {
			if _, err := os.Stat(path); os.IsNotExist(err) {
				if reserved != nil {
					reserved[key] = struct{}{}
				}
				return TaskOutput{Dir: dir, Prefix: SanitizePrefix(prefix), BaseNum: baseNum, Version: version, FileName: name, Path: path, Ext: strings.ToLower(ext)}, nil
			}
		}
		baseNum++
	}
}

func ReserveOutputVersion(dir, prefix string, baseNum, version int, ext string, reserved map[string]struct{}) (TaskOutput, error) {
	if baseNum <= 0 {
		return ReserveOutputPath(dir, prefix, ext, version, reserved)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return TaskOutput{}, err
	}
	if version <= 0 {
		v, err := NextOutputVersion(dir, prefix, baseNum, ext)
		if err != nil {
			return TaskOutput{}, err
		}
		version = v
	}
	for {
		name := BuildOutputFileName(prefix, baseNum, version, ext)
		path := filepath.Join(dir, name)
		key := strings.ToLower(path)
		if _, exists := reserved[key]; !exists {
			if _, err := os.Stat(path); os.IsNotExist(err) {
				if reserved != nil {
					reserved[key] = struct{}{}
				}
				return TaskOutput{Dir: dir, Prefix: SanitizePrefix(prefix), BaseNum: baseNum, Version: version, FileName: name, Path: path, Ext: strings.ToLower(ext)}, nil
			}
		}
		version++
	}
}

func ListOutputVersions(dir, prefix string, baseNum int, ext string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	prefix = SanitizePrefix(prefix)
	if !strings.HasPrefix(ext, ".") {
		ext = "." + ext
	}
	ext = strings.ToLower(ext)
	type item struct {
		v    int
		name string
	}
	var items []item
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		p, n, v, ex, ok := ParseOutputName(e.Name())
		if !ok || p != prefix || n != baseNum || ex != ext {
			continue
		}
		items = append(items, item{v: v, name: filepath.Join(dir, e.Name())})
	}
	sort.Slice(items, func(i, j int) bool { return items[i].v < items[j].v })
	out := make([]string, 0, len(items))
	for _, it := range items {
		out = append(out, it.name)
	}
	return out, nil
}
func NextOutputPath(dir, prefix, ext string) (string, error) {
	out, err := ReserveOutputPath(dir, prefix, ext, 1, nil)
	if err != nil {
		return "", err
	}
	return out.Path, nil
}
