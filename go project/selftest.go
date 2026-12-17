package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// runSelfTest renders one tiny clip through the exact same plan/runner code
// path the GUI uses, writing a report next to the output. It lets the build be
// verified end-to-end without driving the UI.
//
//	tela-h3-gui.exe --selftest-render [--mode ref2v|fl2va] [--frames 22]
//	                  [--size 640x384] [--prompt "text"] [--native]
func runSelfTest(args []string) int {
	cfg := loadConfig(configFilePath())

	in := planInput{
		mode:   "fl2va",
		prompt: "A red apple on a wooden table, slow push in, soft window light.",
		size:   "640x384",
		frames: 22,
		seed:   1,
		audio:  true,
		prefix: "selftest",
	}
	useNative := false
	want := ""
	orient := ""
	vram := ""
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--mode":
			if i+1 < len(args) {
				i++
				in.mode = args[i]
			}
		case "--frames":
			if i+1 < len(args) {
				i++
				fmt.Sscanf(args[i], "%d", &in.frames)
			}
		case "--size":
			if i+1 < len(args) {
				i++
				in.size = args[i]
			}
		case "--orientation":
			if i+1 < len(args) {
				i++
				orient = args[i]
			}
		case "--vram":
			if i+1 < len(args) {
				i++
				vram = args[i]
			}
		case "--prompt":
			if i+1 < len(args) {
				i++
				in.prompt = args[i]
			}
		case "--native":
			useNative = true
		case "--lora":
			if i+1 < len(args) {
				i++
				want = args[i]
			}
		}
	}
	in.orientation = normalizeOrientation(orient)
	in.vram = normalizeVram(vram)
	if in.mode == modeImg {
		in.frames = 1 // a still is a single frame; --frames is ignored
		in.audio = false
	}
	// Mirror the GUI default: the recommended distilled LoRA for the mode.
	if useNative {
		want = "none"
	}
	in.lora = resolveLora(cfg.Settings, in.mode, want)
	if err := ensureDir(cfg.Settings.OutputDir); err != nil {
		return failSelfTest(cfg, "无法创建输出目录: "+err.Error())
	}
	logPath := filepath.Join(cfg.Settings.OutputDir, "selftest.log")

	p, err := buildPlan(cfg.Settings, in)
	if err != nil {
		return failSelfTestAt(cfg, logPath, "buildPlan 失败: "+err.Error())
	}

	started := time.Now()
	cmd := exec.Command(p.Exe, p.Args...)
	cmd.Dir = cfg.Settings.WorkDir
	cmd.Env = cfg.Settings.Env()
	cmd.SysProcAttr = hiddenProcAttr()
	out, runErr := cmd.CombinedOutput()
	elapsed := time.Since(started)

	code := 0
	if runErr != nil {
		if ee, ok := runErr.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else {
			code = -1
		}
	}
	var size int64
	if st, e := os.Stat(p.OutPath); e == nil {
		size = st.Size()
	}

	var b strings.Builder
	fmt.Fprintf(&b, "tela H3 GUI selftest\n")
	fmt.Fprintf(&b, "time: %s\n", started.Format("2006-01-02 15:04:05"))
	fmt.Fprintf(&b, "mode: %s  size: %s  frames: %d  seed: %d\n", in.mode, in.size, in.frames, in.seed)
	fmt.Fprintf(&b, "lora: %s\n", loraShortName(in.lora))
	fmt.Fprintf(&b, "command: %s\n", p.Display)
	fmt.Fprintf(&b, "prompt file: %s\n", p.PromptPath)
	fmt.Fprintf(&b, "output: %s\n", p.OutPath)
	fmt.Fprintf(&b, "elapsed: %s\nexit: %d\n", shortDuration(elapsed), code)
	if size > 0 {
		fmt.Fprintf(&b, "output size: %.2f MB\n", float64(size)/(1024*1024))
	} else {
		fmt.Fprintf(&b, "output size: (missing or empty)\n")
	}
	fmt.Fprintf(&b, "verdict: %s\n\n----- tela output (tail) -----\n", verdictText(code, size))
	tail := string(out)
	if len(tail) > 60000 {
		tail = tail[len(tail)-60000:]
	}
	b.WriteString(tail)
	_ = os.WriteFile(logPath, []byte(b.String()), 0o644)

	if code == 0 && size > 0 {
		return 0
	}
	return 1
}

func verdictText(code int, size int64) string {
	switch {
	case code == 0 && size > 0:
		return "PASS 渲染成功且输出文件非空"
	case code == 0:
		return "FAIL tela 退出码 0 但没有输出文件"
	case size > 0:
		return fmt.Sprintf("FAIL tela 退出码 %d（但留有输出文件）", code)
	default:
		return fmt.Sprintf("FAIL tela 退出码 %d", code)
	}
}

func failSelfTest(cfg Config, msg string) int {
	return failSelfTestAt(cfg, filepath.Join(cfg.Settings.OutputDir, "selftest.log"), msg)
}

func failSelfTestAt(cfg Config, logPath, msg string) int {
	_ = os.MkdirAll(filepath.Dir(logPath), 0o755)
	_ = os.WriteFile(logPath, []byte("tela H3 GUI selftest FAILED\n"+msg+"\n"), 0o644)
	return 1
}
