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
	"telah3/internal/core"
)

const (
	int4Encoder  = core.Int4Encoder
	nvfp4Encoder = core.NVFP4Encoder
	videoVAE     = core.VideoVAE
	audioVAE     = core.AudioVAE
)

// Model catalog and file resolution live in core; these adapters preserve the
// existing downloader UI call sites while keeping Walk out of the core layer.
type modelAsset = core.ModelAsset

func modelAssetLabel(m modelAsset) string        { return L(m.LabelZH, m.LabelEN) }
func modelCatalog(china bool) []modelAsset       { return core.ModelCatalog(china) }
func modelPresent(s Settings, m modelAsset) bool { return core.ModelPresent(s, m) }
func hasModelMatching(s Settings, subdir, prefix string) bool {
	return core.HasModelMatching(s, subdir, prefix)
}
func upscaleModelCatalog(_ bool, selected string) []modelAsset {
	return core.UpscaleModelCatalog(selected)
}
func missingAssets(s Settings, china, includeLoras, includeUpscalers bool, upscaleMode string, upscaleOnly bool) []modelAsset {
	return core.MissingAssets(s, china, includeLoras, includeUpscalers, upscaleMode, upscaleOnly, os.Getenv("TELA_H3_DOWNLOAD_TEST") == "1")
}

func doctorOnlyMissingAssets(s Settings, china, includeLoras, includeUpscalers bool, upscaleMode string, upscaleOnly bool) []modelAsset {
	return core.DoctorUnrecognizedAssets(s, china, includeLoras, includeUpscalers, upscaleMode, upscaleOnly, os.Getenv("TELA_H3_DOWNLOAD_TEST") == "1")
}
func assetURL(m modelAsset, china bool) string { return core.AssetURL(m, china) }
func findAria2(s Settings) string              { return core.FindAria2(s) }
func findCurl() string                         { return core.FindCurl() }
func humanBytes(n int64) string                { return core.HumanBytes(n) }

// doctorRefresh lets the downloader re-run the environment check afterwards.
type doctorRefresh struct {
	dlg             *walk.Dialog
	out             *walk.TextEdit
	status          *walk.Label
	btn             *walk.PushButton
	runner          *doctorRunner
	closed          *int32
	currentSettings func() Settings
}

type downloadUI struct {
	dlg        *walk.Dialog
	status     *walk.Label
	prog       *walk.ProgressBar
	out        *walk.TextEdit
	startBtn   *walk.PushButton
	stopBtn    *walk.PushButton
	chinaChk   *walk.CheckBox
	loraChk    *walk.CheckBox
	upscaleChk *walk.CheckBox
	list       *walk.ListBox
	toolLbl    *walk.Label
}

func (a *App) showDownloadDialog(owner walk.Form, settings Settings, doc *doctorRefresh) {
	upscaleOnly := a.mode() == modeUpscale && doc == nil
	selectedUpscaleMode := ""
	dlg, err := walk.NewDialog(owner)
	if err != nil {
		walkMsgErr(a, L("无法打开下载窗口", "Cannot open the download window"), err.Error())
		return
	}
	dlg.SetTitle(L("下载缺失模型", "Download missing models"))
	applyDarkForm(dlg)
	_ = dlg.SetMinMaxSize(walk.Size{Width: 900, Height: 720}, walk.Size{})
	root := walk.NewVBoxLayout()
	root.SetMargins(walk.Margins{HNear: 12, VNear: 10, HFar: 12, VFar: 10})
	root.SetSpacing(8)
	_ = dlg.SetLayout(root)

	hint := newDarkText(dlg, L("只下载缺失的文件，写到工作目录的 models 下，不会改动 ComfyUI 目录。支持断点续传。",
		"Only missing files are downloaded into the work dir's models folder; the ComfyUI folder is never touched. Downloads resume automatically."))
	_ = hint

	optRow, _ := newRow(dlg)
	ui := &downloadUI{}
	ui.chinaChk, _ = walk.NewCheckBox(optRow)
	ui.chinaChk.SetText("")
	_ = ui.chinaChk.SetMinMaxSize(walk.Size{Width: 20}, walk.Size{Width: 20})
	newDarkText(optRow, L("在中国大陆（使用 ModelScope 镜像）", "Mainland China (use the ModelScope mirror)"))
	ui.chinaChk.SetChecked(false)
	ui.loraChk, _ = walk.NewCheckBox(optRow)
	ui.loraChk.SetText("")
	_ = ui.loraChk.SetMinMaxSize(walk.Size{Width: 20}, walk.Size{Width: 20})
	newDarkText(optRow, L("同时补全加速 LoRA（推荐）", "Also fetch acceleration LoRAs (recommended)"))
	ui.loraChk.SetChecked(true)
	ui.upscaleChk, _ = walk.NewCheckBox(optRow)
	ui.upscaleChk.SetText("")
	_ = ui.upscaleChk.SetMinMaxSize(walk.Size{Width: 20}, walk.Size{Width: 20})
	upscaleLabel := newDarkText(optRow, L("同时下载超分模型", "Include upscaler models"))
	ui.upscaleChk.SetChecked(true)
	if upscaleOnly {
		upscaleLabel.SetText(L("下载全部超分模型", "Download all upscaler models"))
		ui.loraChk.SetVisible(false)
		ui.upscaleChk.SetEnabled(false)
	}
	_, _ = walk.NewHSpacer(optRow)

	ui.list, _ = walk.NewListBox(dlg)
	_ = ui.list.SetMinMaxSize(walk.Size{Height: 132}, walk.Size{})
	_ = root.SetStretchFactor(ui.list, 0)

	ui.toolLbl = newDarkText(dlg, "")
	_ = ui.toolLbl

	ui.prog, _ = walk.NewProgressBar(dlg)
	ui.prog.SetRange(0, 100)
	_ = ui.prog.SetMinMaxSize(walk.Size{Height: 16}, walk.Size{})

	ui.status = newDarkText(dlg, L("准备就绪", "Ready"))
	_ = ui.status

	logHint := newDarkText(dlg, L("下载日志（同时写入主窗口日志）", "Download log (also mirrored to the main window)"))
	_ = logHint
	ui.out = newMultiText(dlg, 190)
	_ = ui.out.SetReadOnly(true)
	if f := newMonoFont(); f != nil {
		ui.out.SetFont(f)
	}
	_ = root.SetStretchFactor(ui.out, 1)

	btnRow, btnBox := newRow(dlg)
	spacer := newDarkText(btnRow, "")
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
		includeLoras := !upscaleOnly && ui.loraChk.Checked()
		items := missingAssets(settings, china, includeLoras, ui.upscaleChk.Checked(), selectedUpscaleMode, upscaleOnly)
		doctorOnly := doctorOnlyMissingAssets(settings, china, includeLoras, ui.upscaleChk.Checked(), selectedUpscaleMode, upscaleOnly)
		var rows []string
		var total int64
		for _, m := range items {
			total += m.Size
			tag := ""
			if m.Optional {
				tag = L("（可选）", " (optional)")
			}
			rows = append(rows, fmt.Sprintf("%s · %s · %s%s", modelAssetLabel(m), humanBytes(m.Size), m.Kind, tag))
		}
		if len(rows) == 0 {
			msg := L("没有缺失的模型，可以直接生成。", "Nothing is missing — you are ready to render.")
			if len(doctorOnly) > 0 {
				msg = L("没有缺失的模型，可以直接生成。已找到所需模型并记录了路径，不会重复下载；但 tela doctor 可能无法识别这些路径（不影响使用）。",
					"Nothing is missing — you are ready to render. Required models were found and their paths recorded, so nothing will be re-downloaded. tela doctor may not recognize these paths, but generation is unaffected.")
			}
			rows = []string{msg}
			ui.startBtn.SetEnabled(false)
		} else {
			ui.startBtn.SetEnabled(atomic.LoadInt32(&running) == 0)
		}
		_ = ui.list.SetModel(rows)
		mirror := "HuggingFace"
		if china {
			mirror = "ModelScope"
		}
		status := fmt.Sprintf(L("镜像：%s · 待下载 %d 个文件 · 共 %s", "Mirror: %s · %d file(s) · %s total"),
			mirror, len(items), humanBytes(total))
		if len(items) == 0 && len(doctorOnly) > 0 {
			status = L("模型已就绪（通过绝对路径发现）。tela doctor 可能报错，但不影响使用。", "Models are ready (found via absolute paths). tela doctor may report errors, but generation is unaffected.")
		}
		_ = ui.status.SetText(status)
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
		if upscaleOnly {
			return
		}
		if atomic.LoadInt32(&running) != 0 {
			return
		}
		refreshList()
	})
	ui.upscaleChk.CheckedChanged().Attach(func() {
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
		items := missingAssets(settings, china, !upscaleOnly && ui.loraChk.Checked(), ui.upscaleChk.Checked(), selectedUpscaleMode, upscaleOnly)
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
		ui.loraChk.SetEnabled(!upscaleOnly)
		ui.upscaleChk.SetEnabled(false)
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
				label := fmt.Sprintf(L("[%d/%d] %s（%s）", "[%d/%d] %s (%s)"), i+1, len(items), modelAssetLabel(m), humanBytes(m.Size))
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
											i+1, len(items), modelAssetLabel(m), cur))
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
				ui.loraChk.SetEnabled(!upscaleOnly)
				ui.upscaleChk.SetEnabled(true)
				if success {
					ui.prog.SetValue(100)
					_ = ui.status.SetText(L("下载完成。", "Downloads finished."))
				} else {
					_ = ui.status.SetText(L("下载未完成，可重新开始继续。", "Downloads incomplete; start again to continue."))
				}
				refreshList()
				if success && doc != nil && !isDialogClosed(doc.closed) {
					ds := settings
					if doc.currentSettings != nil {
						// We are on the UI thread inside dlg.Synchronize.
						ds = doc.currentSettings()
					}
					runDoctorInto(doc.dlg, ds, doc.out, doc.status, doc.btn, doc.runner, doc.closed)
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
