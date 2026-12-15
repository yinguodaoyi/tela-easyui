package main

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/lxn/walk"
)

const (
	int4Encoder  = "qwen3vl_32b_minimax_h3_int4.safetensors"
	nvfp4Encoder = "qwen3vl_32b_minimax_h3_nvfp4_awq.safetensors"
	videoVAE     = "minimax_h3_video_vae_int8_convrot.safetensors"
	audioVAE     = "minimax_h3_audio_vae_fp32.safetensors"
)

// modelAsset is one weight file the app can download. Files are always written
// under <workDir>\models, never into the read-only ComfyUI tree.
type modelAsset struct {
	Kind     string // diffusion_models / text_encoders / vae / loras
	Name     string // file name inside that folder
	Size     int64
	LabelZH  string
	LabelEN  string
	Optional bool

	HFRepo, HFPath string
	MSRepo, MSPath string
}

func (m modelAsset) Label() string { return L(m.LabelZH, m.LabelEN) }

// modelCatalog lists weights needed by both modes. The text encoder differs by
// mirror: the fast W4A8/INT4 file only exists on HuggingFace, while ModelScope
// carries the official NVFP4 AWQ encoder.
func modelCatalog(china bool) []modelAsset {
	enc := modelAsset{
		Kind:    "text_encoders",
		Name:    int4Encoder,
		Size:    14725124160,
		LabelZH: "文本编码器（INT4，最省显存）",
		LabelEN: "Text encoder (INT4, lowest VRAM)",
		HFRepo:  "sfumato-ai/MiniMax-H3-INT4",
		HFPath:  "text_encoders/" + int4Encoder,
		MSRepo:  "Comfy-Org/MiniMax-H3",
		MSPath:  "text_encoders/" + nvfp4Encoder,
	}
	if china {
		enc.Name = nvfp4Encoder
		enc.Size = 15687142551
		enc.LabelZH = "文本编码器（NVFP4 AWQ，官方）"
		enc.LabelEN = "Text encoder (NVFP4 AWQ, official)"
	}

	return []modelAsset{
		{
			Kind: "diffusion_models", Name: checkpointRef2VA, Size: 20970379616,
			LabelZH: "Ref2V 主模型（INT8，约 19.5 GB）", LabelEN: "Ref2V checkpoint (INT8, ~19.5 GB)",
			HFRepo: "Comfy-Org/MiniMax-H3", HFPath: "diffusion_models/" + checkpointRef2VA,
			MSRepo: "Comfy-Org/MiniMax-H3", MSPath: "diffusion_models/" + checkpointRef2VA,
		},
		{
			Kind: "diffusion_models", Name: checkpointFL2VA, Size: 20970379616,
			LabelZH: "FL2VA 主模型（INT8，约 19.5 GB）", LabelEN: "FL2VA checkpoint (INT8, ~19.5 GB)",
			HFRepo: "Comfy-Org/MiniMax-H3", HFPath: "diffusion_models/" + checkpointFL2VA,
			MSRepo: "Comfy-Org/MiniMax-H3", MSPath: "diffusion_models/" + checkpointFL2VA,
		},
		enc,
		{
			Kind: "vae", Name: videoVAE, Size: 2811065184,
			LabelZH: "视频 VAE（INT8）", LabelEN: "Video VAE (INT8)",
			HFRepo: "Comfy-Org/MiniMax-H3", HFPath: "vae/" + videoVAE,
			MSRepo: "Comfy-Org/MiniMax-H3", MSPath: "vae/" + videoVAE,
		},
		{
			Kind: "vae", Name: audioVAE, Size: 605254808,
			LabelZH: "音频 VAE（FP32）", LabelEN: "Audio VAE (FP32)",
			HFRepo: "Comfy-Org/MiniMax-H3", HFPath: "vae/" + audioVAE,
			MSRepo: "Comfy-Org/MiniMax-H3", MSPath: "vae/" + audioVAE,
		},
		{
			Kind: "loras", Name: lora4Step, Size: 1956193000, Optional: true,
			LabelZH: "Ref2V 4 步加速 LoRA", LabelEN: "Ref2V 4-step acceleration LoRA",
			HFRepo: "Comfy-Org/MiniMax-H3", HFPath: "loras/" + lora4Step,
			MSRepo: "Comfy-Org/MiniMax-H3", MSPath: "loras/" + lora4Step,
		},
		{
			Kind: "loras", Name: lora8Step, Size: 1956193000, Optional: true,
			LabelZH: "FL2V 8 步加速 LoRA", LabelEN: "FL2V 8-step acceleration LoRA",
			HFRepo: "Comfy-Org/MiniMax-H3", HFPath: "loras/" + lora8Step,
			MSRepo: "Comfy-Org/MiniMax-H3", MSPath: "loras/" + lora8Step,
		},
		{
			Kind: "loras", Name: lora4StepFL768, Size: 1956192992, Optional: true,
			LabelZH: "FL2V 4 步加速 LoRA（768p）", LabelEN: "FL2V 4-step acceleration LoRA (768p)",
			HFRepo: "Comfy-Org/MiniMax-H3", HFPath: "loras/" + lora4StepFL768,
			MSRepo: "Comfy-Org/MiniMax-H3", MSPath: "loras/" + lora4StepFL768,
		},
	}
}

// modelPresent reports whether an asset already exists in either model root.
// Encoders and VAEs accept any H3 variant because tela can use a different
// quantisation just as well; checkpoints and LoRAs are matched exactly.
func modelPresent(s Settings, m modelAsset) bool {
	switch m.Kind {
	case "text_encoders":
		return findTextEncoder(s) != ""
	case "vae":
		prefix := "minimax_h3_video_vae"
		if strings.Contains(strings.ToLower(m.Name), "audio") {
			prefix = "minimax_h3_audio_vae"
		}
		return hasModelMatching(s, "vae", prefix)
	}
	return findModelFile(s, m.Kind, m.Name) != ""
}

func hasModelMatching(s Settings, subdir, prefix string) bool {
	for _, root := range []string{filepath.Join(s.WorkDir, "models"), s.ComfyModelsDir} {
		if strings.TrimSpace(root) == "" {
			continue
		}
		entries, err := os.ReadDir(filepath.Join(root, subdir))
		if err != nil {
			continue
		}
		for _, e := range entries {
			if !e.IsDir() && strings.HasPrefix(strings.ToLower(e.Name()), strings.ToLower(prefix)) {
				return true
			}
		}
	}
	return false
}

func missingAssets(s Settings, china, includeLoras bool) []modelAsset {
	var out []modelAsset
	for _, m := range modelCatalog(china) {
		if m.Optional && !includeLoras {
			continue
		}
		if modelPresent(s, m) {
			continue
		}
		out = append(out, m)
	}
	if os.Getenv("TELA_H3_DOWNLOAD_TEST") == "1" {
		// UI self-test hook: a tiny real file exercises the same code path.
		t := modelAsset{
			Kind: "test", Name: "h3-download-selftest.txt", Size: 12531,
			LabelZH: "下载器自检文件", LabelEN: "Downloader self-test file",
			HFRepo: "Comfy-Org/MiniMax-H3", HFPath: "README.md",
			MSRepo: "Comfy-Org/MiniMax-H3", MSPath: "README.md",
		}
		if !fileExists(filepath.Join(s.WorkDir, "models", t.Kind, t.Name)) {
			out = append(out, t)
		}
	}
	return out
}

func assetURL(m modelAsset, china bool) string {
	if china {
		return "https://modelscope.cn/models/" + m.MSRepo + "/resolve/master/" + m.MSPath
	}
	return "https://huggingface.co/" + m.HFRepo + "/resolve/main/" + m.HFPath
}

// findAria2 looks for the bundled aria2c first, then PATH.
func findAria2(s Settings) string {
	var cands []string
	if exe, err := os.Executable(); err == nil {
		dir := filepath.Dir(exe)
		cands = append(cands, filepath.Join(dir, "aria2c.exe"), filepath.Join(dir, "bin", "aria2c.exe"))
	}
	cands = append(cands, filepath.Join(s.WorkDir, "bin", "aria2c.exe"))
	for _, p := range cands {
		if fileExists(p) {
			return p
		}
	}
	if p, err := exec.LookPath("aria2c"); err == nil {
		return p
	}
	return ""
}

// findCurl falls back to the open-source curl shipped with Windows 10+.
func findCurl() string {
	if p, err := exec.LookPath("curl"); err == nil {
		return p
	}
	root := os.Getenv("SystemRoot")
	if root == "" {
		root = `C:\Windows`
	}
	p := filepath.Join(root, "System32", "curl.exe")
	if fileExists(p) {
		return p
	}
	return ""
}

func humanBytes(n int64) string {
	switch {
	case n >= 1<<30:
		return fmt.Sprintf("%.1f GB", float64(n)/(1<<30))
	case n >= 1<<20:
		return fmt.Sprintf("%.0f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.0f KB", float64(n)/(1<<10))
	}
	return fmt.Sprintf("%d B", n)
}

// doctorRefresh lets the downloader re-run the environment check afterwards.
type doctorRefresh struct {
	dlg    *walk.Dialog
	out    *walk.TextEdit
	status *walk.Label
	btn    *walk.PushButton
}

type downloadUI struct {
	dlg      *walk.Dialog
	status   *walk.Label
	prog     *walk.ProgressBar
	out      *walk.TextEdit
	startBtn *walk.PushButton
	stopBtn  *walk.PushButton
	chinaChk *walk.CheckBox
	loraChk  *walk.CheckBox
	list     *walk.ListBox
	toolLbl  *walk.Label
}

func (a *App) showDownloadDialog(owner walk.Form, settings Settings, doc *doctorRefresh) {
	dlg, err := walk.NewDialog(owner)
	if err != nil {
		walkMsgErr(a, L("无法打开下载窗口", "Cannot open the download window"), err.Error())
		return
	}
	dlg.SetTitle(L("下载缺失模型", "Download missing models"))
	_ = dlg.SetMinMaxSize(walk.Size{Width: 900, Height: 720}, walk.Size{})
	root := walk.NewVBoxLayout()
	root.SetMargins(walk.Margins{HNear: 12, VNear: 10, HFar: 12, VFar: 10})
	root.SetSpacing(8)
	_ = dlg.SetLayout(root)

	hint := newText(dlg, L("只下载缺失的文件，写到工作目录的 models 下，不会改动 ComfyUI 目录。支持断点续传。",
		"Only missing files are downloaded into the work dir's models folder; the ComfyUI folder is never touched. Downloads resume automatically."))
	_ = hint

	optRow, _ := newRow(dlg)
	ui := &downloadUI{}
	ui.chinaChk, _ = walk.NewCheckBox(optRow)
	ui.chinaChk.SetText(L("在中国大陆（使用 ModelScope 镜像）", "Mainland China (use the ModelScope mirror)"))
	ui.chinaChk.SetChecked(false)
	ui.loraChk, _ = walk.NewCheckBox(optRow)
	ui.loraChk.SetText(L("同时补全加速 LoRA（推荐）", "Also fetch acceleration LoRAs (recommended)"))
	ui.loraChk.SetChecked(true)
	_, _ = walk.NewHSpacer(optRow)

	ui.list, _ = walk.NewListBox(dlg)
	_ = ui.list.SetMinMaxSize(walk.Size{Height: 132}, walk.Size{})
	_ = root.SetStretchFactor(ui.list, 0)

	ui.toolLbl = newText(dlg, "")
	_ = ui.toolLbl

	ui.prog, _ = walk.NewProgressBar(dlg)
	ui.prog.SetRange(0, 100)
	_ = ui.prog.SetMinMaxSize(walk.Size{Height: 16}, walk.Size{})

	ui.status = newText(dlg, L("准备就绪", "Ready"))
	_ = ui.status

	logHint := newText(dlg, L("下载日志（同时写入主窗口日志）", "Download log (also mirrored to the main window)"))
	_ = logHint
	ui.out = newMultiText(dlg, 190)
	_ = ui.out.SetReadOnly(true)
	if f := newMonoFont(); f != nil {
		ui.out.SetFont(f)
		dlg.AddDisposable(f)
	}
	_ = root.SetStretchFactor(ui.out, 1)

	btnRow, btnBox := newRow(dlg)
	spacer := newText(btnRow, "")
	_ = btnBox.SetStretchFactor(spacer, 1)
	ui.startBtn = newButton(btnRow, L("开始下载", "Start download"), 120)
	ui.stopBtn = newButton(btnRow, L("停止", "Stop"), 88)
	ui.stopBtn.SetEnabled(false)
	closeBtn := newButton(btnRow, L("关闭", "Close"), 96)
	_ = dlg.SetCancelButton(closeBtn)
	closeBtn.Clicked().Attach(func() { dlg.Cancel() })

	ui.dlg = dlg

	var (
		mu      sync.Mutex
		cmd     *exec.Cmd
		stopped int32
		running int32
	)

	appendLog := func(line string) {
		if line == "" {
			return
		}
		dlg.Synchronize(func() {
			ui.out.AppendText("  " + line + "\r\n")
			n := ui.out.TextLength()
			ui.out.SetTextSelection(n, n)
			ui.out.ScrollToCaret()
		})
		a.enqueue(logEvent{text: "  [download] " + line + "\r\n", last: line})
	}

	refreshTool := func() {
		aria := findAria2(settings)
		curl := ""
		if aria == "" {
			curl = findCurl()
		}
		switch {
		case aria != "":
			_ = ui.toolLbl.SetText(L("下载器：aria2c（多线程、断点续传）", "Downloader: aria2c (multi-connection, resumable)"))
			_ = ui.toolLbl.SetToolTipText(aria)
		case curl != "":
			_ = ui.toolLbl.SetText(L("下载器：curl（断点续传）。把 aria2c.exe 放到 bin 目录可启用多线程下载。",
				"Downloader: curl (resumable). Put aria2c.exe in the bin folder for multi-connection downloads."))
			_ = ui.toolLbl.SetToolTipText(curl)
		default:
			_ = ui.toolLbl.SetText(L("未找到 aria2c 或 curl，无法下载。请把 aria2c.exe 放到 bin 目录。",
				"No aria2c or curl found. Put aria2c.exe in the bin folder to enable downloads."))
		}
	}

	refreshList := func() {
		china := ui.chinaChk.Checked()
		includeLoras := ui.loraChk.Checked()
		items := missingAssets(settings, china, includeLoras)
		var rows []string
		var total int64
		for _, m := range items {
			total += m.Size
			tag := ""
			if m.Optional {
				tag = L("（可选）", " (optional)")
			}
			rows = append(rows, fmt.Sprintf("%s · %s · %s%s", m.Label(), humanBytes(m.Size), m.Kind, tag))
		}
		if len(rows) == 0 {
			rows = []string{L("没有缺失的模型，可以直接生成。", "Nothing is missing — you are ready to render.")}
			ui.startBtn.SetEnabled(false)
		} else {
			ui.startBtn.SetEnabled(atomic.LoadInt32(&running) == 0)
		}
		_ = ui.list.SetModel(rows)
		mirror := "HuggingFace"
		if china {
			mirror = "ModelScope"
		}
		_ = ui.status.SetText(fmt.Sprintf(L("镜像：%s · 待下载 %d 个文件 · 共 %s", "Mirror: %s · %d file(s) · %s total"),
			mirror, len(items), humanBytes(total)))
		if atomic.LoadInt32(&running) == 0 {
			ui.prog.SetValue(0)
		}
	}

	ui.chinaChk.CheckedChanged().Attach(func() {
		if atomic.LoadInt32(&running) != 0 {
			return
		}
		refreshList()
	})
	ui.loraChk.CheckedChanged().Attach(func() {
		if atomic.LoadInt32(&running) != 0 {
			return
		}
		refreshList()
	})

	ui.startBtn.Clicked().Attach(func() {
		if atomic.LoadInt32(&running) != 0 {
			return
		}
		china := ui.chinaChk.Checked()
		items := missingAssets(settings, china, ui.loraChk.Checked())
		if len(items) == 0 {
			return
		}
		aria := findAria2(settings)
		curl := ""
		if aria == "" {
			curl = findCurl()
		}
		if aria == "" && curl == "" {
			walk.MsgBox(dlg, L("无法下载", "Cannot download"),
				L("没有找到 aria2c 或 curl。请把 aria2c.exe 放到工作目录的 bin 下再试。",
					"No aria2c or curl was found. Put aria2c.exe in the work dir's bin folder and retry."),
				walk.MsgBoxOK|walk.MsgBoxIconError)
			return
		}

		atomic.StoreInt32(&running, 1)
		ui.startBtn.SetEnabled(false)
		ui.stopBtn.SetEnabled(true)
		ui.chinaChk.SetEnabled(false)
		ui.loraChk.SetEnabled(false)
		ui.prog.SetValue(0)
		_ = ui.out.SetText("")
		_ = ui.status.SetText(L("开始下载…", "Starting download…"))

		var total int64
		for _, m := range items {
			total += m.Size
		}

		go func() {
			var done int64
			success := true
			for i, m := range items {
				if atomic.LoadInt32(&stopped) != 0 {
					success = false
					break
				}
				dir := filepath.Join(settings.WorkDir, "models", m.Kind)
				if err := os.MkdirAll(dir, 0o755); err != nil {
					appendLog(L("无法创建目录：", "Cannot create folder: ") + err.Error())
					success = false
					break
				}
				target := filepath.Join(dir, m.Name)
				if fileExists(target) {
					done += m.Size
					continue
				}
				url := assetURL(m, china)
				label := fmt.Sprintf(L("[%d/%d] %s（%s）", "[%d/%d] %s (%s)"), i+1, len(items), m.Label(), humanBytes(m.Size))
				appendLog(label)
				appendLog(L("来源：", "Source: ") + url)

				var exe string
				var args []string
				if aria != "" {
					exe = aria
					args = []string{
						"-c", "-x", "8", "-s", "8", "-k", "1M",
						"--file-allocation=none", "--auto-file-renaming=false", "--allow-overwrite=true",
						"--console-log-level=notice", "--summary-interval=3",
						"--dir", dir, "--out", m.Name, url,
					}
				} else {
					exe = curl
					args = []string{"-L", "--fail", "--retry", "3", "--retry-delay", "2",
						"-C", "-", "--progress-bar", "-o", target, url}
				}

				c := exec.Command(exe, args...)
				c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow | createNewProcessGroup}
				mu.Lock()
				cmd = c
				mu.Unlock()

				pr, pw, perr := os.Pipe()
				if perr != nil {
					appendLog(L("无法创建下载管道：", "Cannot create download pipe: ") + perr.Error())
					success = false
					break
				}
				c.Stdout = pw
				c.Stderr = pw
				if err := c.Start(); err != nil {
					pw.Close()
					pr.Close()
					appendLog(L("启动下载器失败：", "Could not start the downloader: ") + err.Error())
					success = false
					break
				}
				// The parent copy must be closed so the reader sees EOF once the
				// child (which inherited the other copy) exits.
				pw.Close()

				started := time.Now()
				lastUI := time.Now()
				br := bufio.NewReaderSize(pr, 32*1024)
				for {
					chunk, rerr := br.ReadString('\n')
					if chunk != "" {
						for _, line := range strings.FieldsFunc(chunk, func(r rune) bool { return r == '\r' || r == '\n' }) {
							line = strings.TrimSpace(cleanLine(line))
							if line == "" {
								continue
							}
							if pct, ok := parsePercent(line); ok {
								if time.Since(lastUI) > 300*time.Millisecond || pct >= 100 {
									lastUI = time.Now()
									overall := 0
									if total > 0 {
										overall = int(float64(done+int64(float64(m.Size)*float64(pct)/100)) / float64(total) * 100)
									}
									cur := pct
									dlg.Synchronize(func() {
										ui.prog.SetValue(overall)
										_ = ui.status.SetText(fmt.Sprintf(L("正在下载 %d/%d：%s · %d%%", "Downloading %d/%d: %s · %d%%"),
											i+1, len(items), m.Label(), cur))
									})
									a.enqueue(logEvent{text: fmt.Sprintf("  [download] %s · %d%%", m.Name, pct), last: m.Name})
								}
								continue
							}
							if !strings.Contains(strings.ToLower(line), "download complete") {
								appendLog(line)
							}
						}
					}
					if rerr != nil {
						break
					}
				}
				werr := c.Wait()
				pr.Close()
				mu.Lock()
				cmd = nil
				mu.Unlock()

				if atomic.LoadInt32(&stopped) != 0 {
					success = false
					appendLog(L("已停止下载。", "Download stopped."))
					break
				}
				if werr != nil || !fileExists(target) {
					success = false
					msg := L("下载失败。可重新点击“开始下载”断点续传。", "Download failed. Click Start download again to resume.")
					if werr != nil {
						msg = L("下载失败：", "Download failed: ") + werr.Error() + L("（可重新开始以断点续传）", " (restart to resume)")
					}
					appendLog(msg)
					break
				}
				done += m.Size
				appendLog(fmt.Sprintf(L("完成：%s · 用时 %s", "Done: %s · %s"), m.Name, shortDuration(time.Since(started))))
				if total > 0 {
					dlg.Synchronize(func() { ui.prog.SetValue(int(float64(done) / float64(total) * 100)) })
				}
			}

			atomic.StoreInt32(&running, 0)
			atomic.StoreInt32(&stopped, 0)
			dlg.Synchronize(func() {
				ui.startBtn.SetEnabled(true)
				ui.stopBtn.SetEnabled(false)
				ui.chinaChk.SetEnabled(true)
				ui.loraChk.SetEnabled(true)
				if success {
					ui.prog.SetValue(100)
					_ = ui.status.SetText(L("下载完成。", "Downloads finished."))
				} else {
					_ = ui.status.SetText(L("下载未完成，可重新开始继续。", "Downloads incomplete; start again to continue."))
				}
				refreshList()
				if success && doc != nil {
					runDoctorInto(doc.dlg, settings, doc.out, doc.status, doc.btn)
				}
			})
		}()
	})

	ui.stopBtn.Clicked().Attach(func() {
		if atomic.LoadInt32(&running) == 0 {
			return
		}
		atomic.StoreInt32(&stopped, 1)
		mu.Lock()
		c := cmd
		mu.Unlock()
		if c != nil && c.Process != nil {
			kill := exec.Command("taskkill", "/PID", strconv.Itoa(c.Process.Pid), "/T", "/F")
			kill.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
			_ = kill.Run()
		}
		_ = ui.status.SetText(L("正在停止…", "Stopping…"))
	})

	dlg.Closing().Attach(func(canceled *bool, reason walk.CloseReason) {
		if atomic.LoadInt32(&running) == 0 {
			return
		}
		if walk.MsgBox(dlg, L("退出", "Exit"), L("下载仍在进行，确定停止并关闭吗？",
			"A download is still running. Stop it and close?"), walk.MsgBoxYesNo|walk.MsgBoxIconWarning) != walk.DlgCmdYes {
			*canceled = true
			return
		}
		atomic.StoreInt32(&stopped, 1)
		mu.Lock()
		c := cmd
		mu.Unlock()
		if c != nil && c.Process != nil {
			kill := exec.Command("taskkill", "/PID", strconv.Itoa(c.Process.Pid), "/T", "/F")
			kill.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
			_ = kill.Run()
		}
	})

	refreshTool()
	refreshList()
	_ = dlg.SetSize(walk.Size{Width: 900, Height: 720})
	dlg.Run()
}

var percentRe = regexp.MustCompile(`\((\d{1,3})%\)|(?:^|\s)(\d{1,3})%`)

func parsePercent(line string) (int, bool) {
	m := percentRe.FindStringSubmatch(line)
	if m == nil {
		return 0, false
	}
	v := m[1]
	if v == "" {
		v = m[2]
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 0 || n > 100 {
		return 0, false
	}
	return n, true
}

// runDownloadSelfTest proves the bundled downloader works (and resumes) without
// pulling a multi-gigabyte checkpoint.
func runDownloadSelfTest() int {
	cfg := loadConfig(configFilePath())
	aria := findAria2(cfg.Settings)
	curl := ""
	if aria == "" {
		curl = findCurl()
	}
	if aria == "" && curl == "" {
		fmt.Println("FAIL: neither aria2c nor curl found")
		return 1
	}
	dir := filepath.Join(os.TempDir(), "h3-download-selftest")
	_ = os.RemoveAll(dir)
	_ = os.MkdirAll(dir, 0o755)
	url := "https://huggingface.co/Comfy-Org/MiniMax-H3/resolve/main/README.md"
	target := filepath.Join(dir, "README.md")

	run := func() error {
		var exe string
		var args []string
		if aria != "" {
			exe = aria
			args = []string{"-c", "-x", "4", "-s", "4", "--file-allocation=none",
				"--auto-file-renaming=false", "--allow-overwrite=true",
				"--console-log-level=notice", "--summary-interval=1",
				"--dir", dir, "--out", "README.md", url}
		} else {
			exe = curl
			args = []string{"-L", "--fail", "--retry", "2", "-C", "-", "--progress-bar", "-o", target, url}
		}
		c := exec.Command(exe, args...)
		c.SysProcAttr = hiddenProcAttr()
		out, err := c.CombinedOutput()
		fmt.Printf("tool=%s err=%v\n%s\n", filepath.Base(exe), err, string(out))
		return err
	}
	if err := run(); err != nil {
		fmt.Println("FAIL: first download")
		return 1
	}
	st, err := os.Stat(target)
	if err != nil || st.Size() <= 0 {
		fmt.Println("FAIL: downloaded file missing")
		return 1
	}
	if err := run(); err != nil {
		fmt.Println("FAIL: resume download")
		return 1
	}
	fmt.Printf("PASS size=%d\n", st.Size())
	return 0
}
