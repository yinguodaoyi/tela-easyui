package main

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/lxn/walk"

	"telah3/internal/core"
)

// hasActiveWork reports whether a render or queue task is currently in flight,
// so a language switch (which restarts the process) can warn before stopping it.
func (a *App) hasActiveWork() bool {
	if a.running || a.stopping {
		return true
	}
	if a.queueSvc != nil {
		st := a.queueSvc.Status()
		if st.State == core.QueueStateRunning || st.State == core.QueueStateStopping || st.ActiveTaskID != "" {
			return true
		}
	}
	return false
}

func (a *App) showSettingsDialog(autoDoctor bool) {
	dlg, err := walk.NewDialog(a.mw)
	if err != nil {
		walkMsgErr(a, L("无法打开设置", "Cannot open settings"), err.Error())
		return
	}
	dlg.SetTitle(L("设置", "Settings"))
	applyDarkForm(dlg)
	_ = dlg.SetMinMaxSize(walk.Size{Width: 920, Height: 800}, walk.Size{})
	root := walk.NewVBoxLayout()
	root.SetMargins(walk.Margins{HNear: 12, VNear: 10, HFar: 12, VFar: 10})
	root.SetSpacing(8)
	_ = dlg.SetLayout(root)

	langRow, _ := newRow(dlg)
	newFixedDarkText(langRow, L("界面语言", "Language"), 132)
	langCombo, _ := walk.NewComboBox(langRow)
	_ = langCombo.SetModel([]string{languageLabel(langEN), languageLabel(langZH)})
	_ = langCombo.SetMinMaxSize(walk.Size{Width: 170}, walk.Size{Width: 170})
	curLang := normalizeLang(a.cfg.Settings.Language)
	if curLang == langZH {
		langCombo.SetCurrentIndex(1)
	} else {
		langCombo.SetCurrentIndex(0)
	}
	langHint := newDarkText(langRow, L("切换语言后应用会自动重启", "The app restarts after switching"))
	if a.fontSmall != nil {
		langHint.SetFont(a.fontSmall)
	}
	_, _ = walk.NewHSpacer(langRow)

	pathsBox, _ := newDarkGroup(dlg, L("目录", "Folders"))
	comfyEdit := dialogDirRow(pathsBox, dlg, L("ComfyUI 模型目录", "ComfyUI models"), a.cfg.Settings.ComfyModelsDir)
	workEdit := dialogDirRow(pathsBox, dlg, L("工作目录（tela）", "Work dir (tela)"), a.cfg.Settings.WorkDir)
	outEdit := dialogDirRow(pathsBox, dlg, L("视频输出目录", "Video output folder"), a.cfg.Settings.OutputDir)
	promptRow, promptBox := newRow(pathsBox)
	newFixedDarkText(promptRow, L("提示词下一个编号", "Next prompt number"), 132)
	promptNextEdit, _ := walk.NewNumberEdit(promptRow)
	applyDarkInput(dlg, promptNextEdit)
	_ = promptNextEdit.SetRange(1, 999999)
	_ = promptNextEdit.SetDecimals(0)
	_ = promptNextEdit.SetMinMaxSize(walk.Size{Width: 90}, walk.Size{Width: 90})
	promptNextEdit.SetValue(float64(a.cfg.UI.PromptSaveNext))
	promptHint := newDarkText(promptRow, L("保存到 prompts/saved；文件名前缀使用主窗口“文件名前缀”", "Saved to prompts/saved; uses the main window File prefix"))
	if a.fontSmall != nil {
		promptHint.SetFont(a.fontSmall)
	}
	_, _ = walk.NewHSpacer(promptRow)
	_ = promptBox.SetStretchFactor(promptHint, 1)
	note := newDarkText(pathsBox, L("ComfyUI 目录只读使用；tela 的模型、缓存与 spill 都写在工作目录下。",
		"The ComfyUI folder is read-only; tela models, cache and spill live under the work dir."))
	_ = note

	// Recursive model discovery: locates weights scattered in arbitrary nested
	// folders, remembers their absolute paths and hardlinks them into
	// <workDir>/models so the engine (doctor/serve/render) can reuse them.
	scanBox, scanLayout := newDarkGroup(dlg, L("递归扫描指定目录（复用已有权重）", "Recursively scan a folder (reuse existing weights)"))
	scanHint := newDarkText(scanBox, L("递归扫描指定文件夹和所有的子文件夹，记录模型绝对路径，并在同盘符时创建0占用的硬链接，不修改指定文件夹中内容。",
		"Recursively scans the selected folder and all its subfolders, records absolute model paths, and creates zero-space hard links when on the same drive; the scanned folder's contents are never modified."))
	_ = scanHint
	rootRow, rootBox := newRow(scanBox)
	newFixedDarkText(rootRow, L("额外扫描根目录", "Extra scan roots"), 132)
	extraRootsEdit, _ := walk.NewLineEdit(rootRow)
	applyDarkInput(dlg, extraRootsEdit)
	_ = extraRootsEdit.SetMinMaxSize(walk.Size{Width: 200}, walk.Size{})
	_ = extraRootsEdit.SetText(L("可填盘符或目录，多个用 ; 分隔，如 D:\\；留空仅扫描上述两个目录",
		"Drive or folder, separated by ; e.g. D:\\; empty = only the two folders above"))
	extraBrowse := newButton(rootRow, L("浏览…", "Browse…"), 62)
	extraBrowse.Clicked().Attach(func() {
		if p := browseGlobalFolder(dlg, L("选择扫描根目录", "Choose scan root"), ""); p != "" {
			cur := strings.TrimSpace(extraRootsEdit.Text())
			if cur == "" || strings.HasPrefix(cur, L("可填盘符", "Drive or folder")) {
				_ = extraRootsEdit.SetText(p)
			} else if !strings.Contains(cur, p) {
				_ = extraRootsEdit.SetText(cur + "; " + p)
			}
		}
	})
	_ = rootBox.SetStretchFactor(extraRootsEdit, 1)

	scanRow, scanRowBox := newRow(scanBox)
	scanBtn := newButton(scanRow, L("递归扫描并链接", "Scan recursively & link"), 168)
	scanStatus := newDarkText(scanRow, L("未扫描", "Not scanned"))
	_ = scanRowBox.SetStretchFactor(scanStatus, 1)
	scanOut := newMultiText(scanBox, 88)
	_ = scanOut.SetReadOnly(true)
	if f := newMonoFont(); f != nil {
		scanOut.SetFont(f)
	}
	_ = scanLayout.SetStretchFactor(scanOut, 1)

	docBox, docLayout := newDarkGroup(dlg, L("环境检查 tela doctor", "Environment check (tela doctor)"))
	docHint := newDarkText(docBox, L("检查 GPU、模型根目录、文本编码器、VAE、LoRA 与 ffmpeg。若出现 missing / not found，可先下载缺失模型。",
		"Checks the GPU, model roots, text encoder, VAE, LoRA and ffmpeg. If anything is missing, download the missing models first."))
	_ = docHint
	docRow, docRowBox := newRow(docBox)
	runDocBtn := newButton(docRow, L("运行 tela doctor", "Run tela doctor"), 148)
	dlBtn := newButton(docRow, L("下载缺失模型", "Download missing models"), 152)
	docStatus := newDarkText(docRow, L("未运行", "Not run"))
	_ = docRowBox.SetStretchFactor(docStatus, 1)
	docOut := newMultiText(docBox, 210)
	_ = docOut.SetReadOnly(true)
	if f := newMonoFont(); f != nil {
		docOut.SetFont(f)
	}
	_ = docLayout.SetStretchFactor(docOut, 1)
	_ = root.SetStretchFactor(docBox, 1)

	btnRow, btnBox := newRow(dlg)
	spacer := newDarkText(btnRow, "")
	_ = btnBox.SetStretchFactor(spacer, 1)
	saveBtn := newButton(btnRow, L("保存", "Save"), 100)
	cancelBtn := newButton(btnRow, L("取消", "Cancel"), 100)
	_ = dlg.SetDefaultButton(saveBtn)
	_ = dlg.SetCancelButton(cancelBtn)
	cancelBtn.Clicked().Attach(func() { dlg.Cancel() })

	var closed int32
	var scanning int32
	runner := &doctorRunner{}
	var scanMu sync.Mutex
	var scannedPaths map[string]string

	// Single dialog-scoped close hook: marks closed and kills our own doctor
	// child process tree. Never touches other processes.
	dlg.Closing().Attach(func(canceled *bool, reason walk.CloseReason) {
		atomic.StoreInt32(&closed, 1)
		runner.stop()
	})

	snapshotScanned := func() map[string]string {
		scanMu.Lock()
		defer scanMu.Unlock()
		out := make(map[string]string, len(scannedPaths))
		for k, v := range scannedPaths {
			out[k] = v
		}
		return out
	}

	// buildCurrent reads dialog widgets: must ONLY run on the UI thread.
	buildCurrent := func() Settings {
		s := a.cfg.Settings
		s.ComfyModelsDir = strings.TrimSpace(comfyEdit.Text())
		s.WorkDir = strings.TrimSpace(workEdit.Text())
		s.OutputDir = strings.TrimSpace(outEdit.Text())
		s.ModelPaths = core.MergeModelPaths(a.cfg.Settings.ModelPaths, snapshotScanned())
		if langCombo.CurrentIndex() == 1 {
			s.Language = string(langZH)
		} else {
			s.Language = string(langEN)
		}
		return s
	}

	scanBtn.Clicked().Attach(func() {
		if !atomic.CompareAndSwapInt32(&scanning, 0, 1) {
			return
		}
		// Read ALL widgets on the UI thread before spawning the worker.
		s := buildCurrent()
		baseModelPaths := make(map[string]string, len(a.cfg.Settings.ModelPaths))
		for k, v := range a.cfg.Settings.ModelPaths {
			baseModelPaths[k] = v
		}
		extraText := extraRootsEdit.Text()
		var roots []string
		for _, r := range []string{s.ComfyModelsDir, s.WorkDir} {
			if strings.TrimSpace(r) != "" {
				roots = append(roots, strings.TrimSpace(r))
			}
		}
		for _, r := range strings.Split(extraText, ";") {
			if r = strings.TrimSpace(r); r != "" && !strings.HasPrefix(r, L("可填盘符", "Drive or folder")) {
				roots = append(roots, r)
			}
		}
		scanBtn.SetEnabled(false)
		_ = scanStatus.SetText(L("扫描中…", "Scanning…"))
		_ = scanOut.SetText(L("正在递归搜索子目录，请稍候…\r\n", "Recursively searching subfolders, please wait…\r\n"))

		go func() {
			deferLogPanic("settings.modelScan")
			defer atomic.StoreInt32(&scanning, 0)

			res := core.ScanModelRoots(roots, func(dirs int) {
				if atomic.LoadInt32(&closed) != 0 {
					return
				}
				dlg.Synchronize(func() {
					if atomic.LoadInt32(&closed) != 0 {
						return
					}
					_ = scanStatus.SetText(fmt.Sprintf(L("扫描中… 已检查 %d 个目录", "Scanning… %d folders checked"), dirs))
				})
			})
			if atomic.LoadInt32(&closed) != 0 {
				return
			}

			prev := snapshotScanned()
			merged := core.MergeModelPaths(baseModelPaths, core.MergeModelPaths(prev, res.Found))
			sForLink := s
			sForLink.ModelPaths = merged
			linked, skipped := core.LinkDiscoveredModels(sForLink, merged)

			dlg.Synchronize(func() {
				if atomic.LoadInt32(&closed) != 0 {
					atomic.StoreInt32(&scanning, 0)
					return
				}
				// Persist discovered absolute paths immediately (on UI thread)
				// so Download missing models, one-shot render and serve all see
				// them even if the user cancels the rest of the dialog.
				latest := core.MergeModelPaths(a.cfg.Settings.ModelPaths, merged)
				a.cfg.Settings.ModelPaths = latest
				saveErr := saveConfig(a.cfgPath, a.cfg)
				scanMu.Lock()
				scannedPaths = latest
				scanMu.Unlock()

				keys := make([]string, 0, len(latest))
				for k := range latest {
					keys = append(keys, k)
				}
				sort.Strings(keys)
				var b strings.Builder
				if saveErr != nil {
					b.WriteString(L("⚠ 自动保存模型路径失败：", "⚠ Could not auto-save model paths: ") + saveErr.Error() + "\r\n")
				}
				b.WriteString(fmt.Sprintf(L("已检查 %d 个目录；找到 %d 个匹配模型；创建硬链接 %d 个；跨盘/跳过 %d 个。\r\n",
					"Checked %d folders; found %d matching models; created %d hard links; skipped %d.\r\n"),
					res.Dirs, len(res.Found), len(linked), len(skipped)))
				b.WriteString(L("扫描到的绝对路径已立即保存，并供“下载缺失模型”检查、单次渲染（render）和服务模式（serve）共同使用（跨盘同样生效）。\r\n",
					"Discovered absolute paths are saved immediately and shared by Download missing models, one-shot render and serve (cross-drive included).\r\n"))
				if res.Truncated {
					b.WriteString(L("注意：扫描达到时间/目录上限，请缩小扫描根目录后重试。\r\n",
						"Note: scan hit its time/folder limit; narrow the scan roots and retry.\r\n"))
				}
				for _, k := range keys {
					b.WriteString(latest[k] + "\r\n")
				}
				_ = scanOut.SetText(b.String())
				scanOut.SetTextSelection(0, 0)
				scanOut.ScrollToCaret()
				_ = scanStatus.SetText(fmt.Sprintf(L("找到 %d 个模型，已保存路径并链接 %d 个", "Found %d models; paths saved, %d linked"), len(latest), len(linked)))
				atomic.StoreInt32(&scanning, 0)
				scanBtn.SetEnabled(true)
				runDoctorInto(dlg, buildCurrent(), docOut, docStatus, runDocBtn, runner, &closed)
			})
		}()
	})

	runDocBtn.Clicked().Attach(func() {
		runDoctorInto(dlg, buildCurrent(), docOut, docStatus, runDocBtn, runner, &closed)
	})
	dlBtn.Clicked().Attach(func() {
		a.showDownloadDialog(dlg, buildCurrent(), &doctorRefresh{
			dlg:    dlg,
			out:    docOut,
			status: docStatus,
			btn:    runDocBtn,
			runner: runner,
			closed: &closed,
			currentSettings: func() Settings {
				return buildCurrent()
			},
		})
	})

	if autoDoctor {
		runDoctorInto(dlg, buildCurrent(), docOut, docStatus, runDocBtn, runner, &closed)
	}

	restart := false
	saveBtn.Clicked().Attach(func() {
		s := buildCurrent()
		if normalizeLang(s.Language) != normalizeLang(a.cfg.Settings.Language) && a.hasActiveWork() {
			answer := walk.MsgBox(dlg,
				L("切换语言会中断任务", "Language switch stops tasks"),
				L("切换界面语言需要重启程序，当前正在执行的渲染/队列任务都会停止。确定继续吗？",
					"Switching the interface language restarts the app and stops any running render or queue tasks. Continue?"),
				walk.MsgBoxYesNo|walk.MsgBoxIconWarning)
			if answer != walk.DlgCmdYes {
				return
			}
		}
		if s.WorkDir == "" || s.OutputDir == "" {
			walk.MsgBox(dlg, L("无法保存", "Cannot save"), L("工作目录和视频输出目录不能为空。",
				"Work dir and video output folder cannot be empty."), walk.MsgBoxOK|walk.MsgBoxIconWarning)
			return
		}
		if !dirExists(s.WorkDir) {
			walk.MsgBox(dlg, L("无法保存", "Cannot save"), L("工作目录不存在：\n", "Work dir does not exist:\n")+s.WorkDir, walk.MsgBoxOK|walk.MsgBoxIconWarning)
			return
		}
		exe := s.ExePath()
		if !fileExists(exe) {
			walk.MsgBox(dlg, L("无法保存", "Cannot save"), L("工作目录下找不到 tela 可执行文件：\n",
				"tela executable not found under the work dir:\n")+exe+L("\n\n正确的工作目录里应当有 bin\\tela.exe。",
				"\n\nThe work dir should contain bin\\tela.exe."), walk.MsgBoxOK|walk.MsgBoxIconWarning)
			return
		}
		if s.ComfyModelsDir != "" && !dirExists(s.ComfyModelsDir) {
			walk.MsgBox(dlg, L("无法保存", "Cannot save"), L("ComfyUI 模型目录不存在：\n",
				"ComfyUI models folder does not exist:\n")+s.ComfyModelsDir, walk.MsgBoxOK|walk.MsgBoxIconWarning)
			return
		}
		if err := ensureDir(s.OutputDir); err != nil {
			walk.MsgBox(dlg, L("无法保存", "Cannot save"), L("无法创建视频输出目录：\n",
				"Cannot create the video output folder:\n")+err.Error(), walk.MsgBoxOK|walk.MsgBoxIconError)
			return
		}
		next := int(promptNextEdit.Value())
		if next < 1 {
			next = 1
		}
		oldLang := normalizeLang(a.cfg.Settings.Language)
		a.cfg.Settings = s
		a.collectUI()
		a.cfg.UI.PromptSaveNext = next
		if err := saveConfig(a.cfgPath, a.cfg); err != nil {
			walk.MsgBox(dlg, L("保存配置失败", "Could not save settings"), err.Error(), walk.MsgBoxOK|walk.MsgBoxIconError)
			return
		}
		_ = a.outDirEdit.SetText(s.OutputDir)
		a.refreshHeader()
		a.refreshOutputPreview()
		a.setStatus(L("设置已保存", "Settings saved"))
		restart = normalizeLang(s.Language) != oldLang
		dlg.Accept()
	})

	_ = dlg.SetSize(walk.Size{Width: 920, Height: 800})
	dlg.Run()
	if restart {
		a.restartApp()
	}
}

// restartApp launches a fresh copy with the new interface language and exits.
func (a *App) restartApp() {
	exe, err := os.Executable()
	if err != nil {
		return
	}
	cmd := exec.Command(exe)
	cmd.Dir = filepath.Dir(exe)
	if err := cmd.Start(); err != nil {
		walkMsgErr(a, L("无法重启", "Could not restart"), err.Error())
		return
	}
	a.closing = true
	a.mw.Close()
}

func dialogDirRow(parent walk.Container, owner walk.Form, label, value string) *walk.LineEdit {
	row, box := newRow(parent)
	newFixedDarkText(row, label, 132)
	edit, _ := walk.NewLineEdit(row)
	applyDarkInput(owner, edit)
	_ = edit.SetText(value)
	_ = edit.SetMinMaxSize(walk.Size{Width: 200}, walk.Size{})
	btn := newButton(row, L("浏览…", "Browse…"), 78)
	btn.Clicked().Attach(func() { browseDir(owner, edit) })
	_ = box.SetStretchFactor(edit, 1)
	return edit
}

// doctorRunner tracks the current `tela doctor` child process for a settings
// dialog so closing the dialog or starting a fresh check terminates the old
// process tree (never touching any other process).
type doctorRunner struct {
	mu  sync.Mutex
	cmd *exec.Cmd
}

func killCmdTree(c *exec.Cmd) {
	if c == nil || c.Process == nil {
		return
	}
	kill := exec.Command("taskkill", "/PID", strconv.Itoa(c.Process.Pid), "/T", "/F")
	kill.SysProcAttr = hiddenProcAttr()
	_ = kill.Run()
	_ = c.Process.Kill()
}

func (r *doctorRunner) stop() {
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	killCmdTree(r.cmd)
	r.cmd = nil
}

func (r *doctorRunner) track(c *exec.Cmd) {
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.cmd = c
}

func (r *doctorRunner) clear(c *exec.Cmd) {
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.cmd == c {
		r.cmd = nil
	}
}

func isDialogClosed(closed *int32) bool {
	return closed != nil && atomic.LoadInt32(closed) != 0
}

// runDoctorInto runs "tela doctor" with the settings currently typed in the dialog.
// Must be called on the UI thread (it touches widgets directly before spawning).
func runDoctorInto(dlg *walk.Dialog, s Settings, out *walk.TextEdit, status *walk.Label, btn *walk.PushButton, runner *doctorRunner, closed *int32) {
	if isDialogClosed(closed) {
		return
	}
	exe := s.ExePath()
	if !fileExists(exe) {
		_ = out.SetText(L("找不到 tela 可执行文件：\r\n", "tela executable not found:\r\n") + exe +
			L("\r\n\r\n请检查“工作目录”是否指向 tela 安装目录（其中应包含 bin\\tela.exe）。",
				"\r\n\r\nCheck that the work dir points at the tela install (it should contain bin\\tela.exe)."))
		_ = status.SetText(L("无法运行：找不到 tela.exe", "Cannot run: tela.exe not found"))
		if btn != nil {
			btn.SetEnabled(true)
		}
		return
	}

	// Kill any previous doctor run before starting another one.
	runner.stop()

	btn.SetEnabled(false)
	_ = status.SetText(L("运行中…", "Running…"))

	// Warn early when the engine cannot even load: a copied folder without the
	// C++ runtime fails with an opaque Windows error otherwise.
	warn := ""
	if miss := missingVCRuntime(s); len(miss) > 0 {
		warn = L("⚠ 未找到 Microsoft C++ 运行库：", "⚠ Microsoft C++ runtime not found: ") + strings.Join(miss, ", ") +
			L("\r\n渲染会失败；请安装 VC++ 2015-2022 x64 运行库，或把绿色包 bin\\ 里的 DLL 放到 tela.exe 旁边。\r\n\r\n",
				"\r\nrendering will fail; install the VC++ 2015-2022 x64 redistributable or copy the DLLs from the package's bin\\ next to tela.exe.\r\n\r\n")
	}
	_ = out.SetText(warn + L("正在运行 tela doctor，请稍候…\r\n", "Running tela doctor, please wait…\r\n"))

	cmd := exec.Command(exe, "doctor")
	if dirExists(s.WorkDir) {
		cmd.Dir = s.WorkDir
	}
	cmd.Env = s.Env()
	cmd.SysProcAttr = hiddenProcAttr()

	var buf bytes.Buffer
	cmd.Stdout = &buf
	cmd.Stderr = &buf
	if err := cmd.Start(); err != nil {
		_ = out.SetText(warn + L("启动 tela doctor 失败：\r\n", "Could not start tela doctor:\r\n") + err.Error() + vcRuntimeHint(missingVCRuntime(s)))
		_ = status.SetText(L("启动失败", "Startup failed"))
		btn.SetEnabled(true)
		return
	}
	runner.track(cmd)
	if isDialogClosed(closed) {
		runner.stop()
		return
	}

	go func() {
		deferLogPanic("settings.doctor")
		err := cmd.Wait()
		runner.clear(cmd)
		if isDialogClosed(closed) {
			return
		}

		code := 0
		if err != nil {
			if ee, ok := err.(*exec.ExitError); ok {
				code = ee.ExitCode()
			} else {
				code = -1
			}
		}
		text := normalizeDoctorOutput(buf.String())
		if strings.TrimSpace(text) == "" {
			text = L("（doctor 没有输出）", "(doctor produced no output)")
		}
		verdict := doctorVerdict(text, code)

		dlg.Synchronize(func() {
			if isDialogClosed(closed) {
				return
			}
			_ = out.SetText(warn + text + "\r\n\r\n" + verdict + "\r\n")
			out.SetTextSelection(0, 0)
			out.ScrollToCaret()
			if code == 0 {
				_ = status.SetText(L("检查通过（exit=0）", "Passed (exit=0)"))
			} else {
				_ = status.SetText(fmt.Sprintf(L("发现问题（exit=%d），请看下方日志", "Issues found (exit=%d); see the log below"), code))
			}
			btn.SetEnabled(true)
		})
	}()
}

func normalizeDoctorOutput(s string) string {
	s = ansiRe.ReplaceAllString(s, "")
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	lines := strings.Split(s, "\n")
	for i := range lines {
		lines[i] = strings.TrimRight(lines[i], " ")
	}
	return strings.TrimRight(strings.Join(lines, "\n"), "\n")
}

func doctorVerdict(text string, code int) string {
	low := strings.ToLower(text)
	var notes []string
	if strings.Contains(low, "unsupported") || strings.Contains(low, "not supported") || strings.Contains(low, "no compatible") {
		notes = append(notes, L("GPU/算力似乎不受支持，请确认显卡驱动是最新的。",
			"The GPU/compute capability looks unsupported; make sure the driver is current."))
	}
	if strings.Contains(low, "ffmpeg=missing") || (strings.Contains(low, "ffmpeg") && strings.Contains(low, "missing")) {
		notes = append(notes, L("没有找到 ffmpeg（视频预览缩略图需要）。本发行包应自带 bin\\ffmpeg.exe；若缺失请重新解压完整包，或把 ffmpeg.exe 放进 bin\\。",
			"ffmpeg was not found (needed for video preview thumbnails). This package should include bin\\ffmpeg.exe; re-extract the full package or place ffmpeg.exe in bin\\."))
	}
	if strings.Contains(low, "no checkpoints") || strings.Contains(low, "0 checkpoints") {
		notes = append(notes, L("没有找到 checkpoint，请检查 ComfyUI 模型目录下的 diffusion_models/。",
			"No checkpoints found; check diffusion_models/ under the ComfyUI models folder."))
	}
	if code != 0 {
		notes = append(notes, fmt.Sprintf(L("doctor 退出码为 %d，请按上面的报错修正后重试。",
			"doctor exited with %d; fix the errors above and retry."), code))
	}
	if len(notes) == 0 {
		if code == 0 {
			return L("结论：检查通过，可以开始生成。", "Verdict: all checks passed, ready to render.")
		}
		return L("结论：doctor 正常结束。", "Verdict: doctor finished normally.")
	}
	return L("结论：\n- ", "Verdict:\n- ") + strings.Join(notes, "\n- ")
}

// --- command preview ---------------------------------------------------

func (a *App) showCommandDialog(p *plan) {
	dlg, err := walk.NewDialog(a.mw)
	if err != nil {
		walkMsgErr(a, L("无法打开命令预览", "Cannot open command preview"), err.Error())
		return
	}
	dlg.SetTitle(L("命令预览", "Command preview"))
	applyDarkForm(dlg)
	_ = dlg.SetMinMaxSize(walk.Size{Width: 980, Height: 520}, walk.Size{})
	root := walk.NewVBoxLayout()
	root.SetMargins(walk.Margins{HNear: 12, VNear: 10, HFar: 12, VFar: 10})
	root.SetSpacing(8)
	_ = dlg.SetLayout(root)

	body := p.Display + "\r\n\r\n" + L("提示词文件：\r\n", "Prompt file:\r\n") + p.PromptPath +
		"\r\n\r\n" + L("输出文件：\r\n", "Output file:\r\n") + p.OutPath
	te := newMultiText(dlg, 260)
	_ = te.SetReadOnly(true)
	_ = te.SetText(body)
	if f := newMonoFont(); f != nil {
		te.SetFont(f)
	}
	_ = root.SetStretchFactor(te, 1)

	row, box := newRow(dlg)
	spacer := newDarkText(row, "")
	_ = box.SetStretchFactor(spacer, 1)
	copyBtn := newButton(row, L("复制命令", "Copy command"), 112)
	closeBtn := newButton(row, L("关闭", "Close"), 100)
	_ = dlg.SetDefaultButton(closeBtn)
	_ = dlg.SetCancelButton(closeBtn)
	copyBtn.Clicked().Attach(func() {
		if err := walk.Clipboard().SetText(p.Display); err == nil {
			copyBtn.SetText(L("已复制", "Copied"))
		}
	})
	closeBtn.Clicked().Attach(func() { dlg.Accept() })

	_ = dlg.SetSize(walk.Size{Width: 980, Height: 520})
	dlg.Run()
}
