package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime/debug"
	"time"
)

// deferLogPanic keeps a windowsgui build from dying silently: panics inside
// callbacks are written next to the exe before the process unwinds.
func deferLogPanic(where string) {
	r := recover()
	if r == nil {
		return
	}
	msg := fmt.Sprintf("%s panic at %s: %v\n\n%s\n",
		time.Now().Format("2006-01-02 15:04:05"), where, r, debug.Stack())
	for _, dir := range logDirs() {
		if err := os.WriteFile(filepath.Join(dir, "telah3-panic.log"), []byte(msg), 0o644); err == nil {
			break
		}
	}
	panic(r)
}

func logDirs() []string {
	var dirs []string
	if exe, err := os.Executable(); err == nil {
		dirs = append(dirs, filepath.Dir(exe))
	}
	if wd, err := os.Getwd(); err == nil {
		dirs = append(dirs, wd)
	}
	dirs = append(dirs, os.TempDir())
	return dirs
}

// debugLog writes lifecycle breadcrumbs when TELA_H3_DEBUG=1.
func debugLog(format string, args ...any) {
	if os.Getenv("TELA_H3_DEBUG") != "1" {
		return
	}
	line := time.Now().Format("15:04:05.000 ") + fmt.Sprintf(format, args...) + "\r\n"
	for _, dir := range logDirs() {
		f, err := os.OpenFile(filepath.Join(dir, "telah3-life.log"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
		if err != nil {
			continue
		}
		_, _ = f.WriteString(line)
		_ = f.Close()
		return
	}
}
