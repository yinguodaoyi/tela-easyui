package main

import (
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf8"

	"github.com/lxn/walk"
)

type App struct {
	mw      *walk.MainWindow
	cfg     Config
	cfgPath string

	tabs *walk.TabWidget
	ref  *RefPanel
	fl   *FLPanel
	img  *ImgPanel

	headerLabel   *walk.Label
	outDirEdit    *walk.LineEdit
	prefixEdit    *walk.LineEdit
	sizeCombo     *walk.ComboBox
	orientCombo   *walk.ComboBox
	vramCombo     *walk.ComboBox
	framesCombo   *walk.ComboBox
	durCombo      *walk.ComboBox
	durChk        *walk.CheckBox
	lengthNote    *walk.Label
	seedEdit      *walk.NumberEdit
	seedMode      *walk.ComboBox
	lastFixedSeed int
	audioChk      *walk.CheckBox
	extraEdit     *walk.LineEdit
	outputPreview *walk.Label

	runBtn  *walk.PushButton
	stopBtn *walk.PushButton

	loraCombo *walk.ComboBox
	loraHint  *walk.Label
	loraOpts  []loraOption

	logEdit    *walk.TextEdit
	statusItem *walk.StatusBarItem
	logCh      chan logEvent

	tiles     []*mediaTile
	fontSmall *walk.Font

	prog       *walk.ProgressBar
	stageLabel *walk.Label
	progStage  string
	progFrom   int
	progTo     int
	progValue  int
	progStart  time.Time

	syncingUI bool
	guiTest   bool

	mu       sync.Mutex
	cmd      *exec.Cmd
	running  bool
	stopping bool
	runStart time.Time
	lastLine string

	closing bool
}

var procSetProcessDPIAware = syscall.NewLazyDLL("user32.dll").NewProc("SetProcessDPIAware")

const (
	modeRef = "ref2v"
	modeFL  = "fl2va"
	modeImg = "image"
)

func main() {
	// Without this Windows bitmap-stretches the whole UI on scaled displays.
	procSetProcessDPIAware.Call()

	if len(os.Args) > 1 && os.Args[1] == "--selftest-render" {
		os.Exit(runSelfTest(os.Args[2:]))
	}
	if len(os.Args) > 1 && os.Args[1] == "--selftest-download" {
		os.Exit(runDownloadSelfTest())
	}
	if len(os.Args) > 1 && (os.Args[1] == "--version" || os.Args[1] == "-v") {
		fmt.Printf("tela-h3-gui %s\n", appVersion)
		return
	}

	cfgPath := configFilePath()
	cfg := loadConfig(cfgPath)
	appLang = normalizeLang(cfg.Settings.Language)

	a := &App{cfg: cfg, cfgPath: cfgPath, logCh: make(chan logEvent, 4096)}
	a.guiTest = os.Getenv("TELA_H3_GUITEST") == "1"
	if err := a.buildUI(); err != nil {
		walk.MsgBox(nil, L("启动失败", "Startup failed"), err.Error(), walk.MsgBoxOK|walk.MsgBoxIconError)
		return
	}
	a.startLogPump()
	a.mw.Show()
	debugLog("window shown pid=%d", os.Getpid())
	go a.audioWatch()
	if a.guiTest {
		// Automated smoke test: drive one tiny render through the real UI path.
		go func() {
			time.Sleep(1200 * time.Millisecond)
			a.mw.Synchronize(func() { a.startRender() })
		}()
	}
	code := a.mw.Run()
	debugLog("main loop returned code=%d", code)
}

func (a *App) buildUI() error {
	mw, err := walk.NewMainWindow()
	if err != nil {
		return err
	}
	a.mw = mw
	_ = mw.SetTitle(L("MiniMax-H3 视频生成 — tela", "MiniMax-H3 Video Generation — tela"))
	_ = mw.SetSize(walk.Size{Width: 1280, Height: 880})
	_ = mw.SetMinMaxSize(walk.Size{Width: 1120, Height: 760}, walk.Size{})

	if f, err := walk.NewFont("Microsoft YaHei UI", 9, 0); err == nil {
		mw.SetFont(f)
		mw.AddDisposable(f)
	}
	if f, err := walk.NewFont("Microsoft YaHei UI", 8, 0); err == nil {
		a.fontSmall = f
		mw.AddDisposable(f)
	}

	root := walk.NewVBoxLayout()
	root.SetMargins(walk.Margins{HNear: 14, VNear: 10, HFar: 14, VFar: 6})
	root.SetSpacing(8)
	_ = mw.SetLayout(root)

	// --- app bar ---------------------------------------------------------
	head, err := walk.NewComposite(mw)
	if err != nil {
		return err
	}
	headLay := walk.NewVBoxLayout()
	headLay.SetMargins(walk.Margins{})
	headLay.SetSpacing(3)
	_ = head.SetLayout(headLay)

	titleRow, _ := newRow(head)
	title := newText(titleRow, L("MiniMax-H3 视频生成", "MiniMax-H3 Video Generation"))
	if tf, err := walk.NewFont("Microsoft YaHei UI", 13, walk.FontBold); err == nil {
		title.SetFont(tf)
		mw.AddDisposable(tf)
	}
	_, _ = walk.NewHSpacer(titleRow)
	settingsBtn := newButton(titleRow, L("设置…", "Settings…"), 84)
	doctorBtn := newButton(titleRow, L("环境检查", "Check environment"), 104)
	downloadBtn := newButton(titleRow, L("下载缺失模型", "Download models"), 128)
	openDirBtn := newButton(titleRow, L("打开输出目录", "Open output folder"), 122)
	settingsBtn.Clicked().Attach(func() { a.showSettingsDialog(false) })
	doctorBtn.Clicked().Attach(func() { a.showSettingsDialog(true) })
	downloadBtn.Clicked().Attach(func() { a.showDownloadDialog(a.mw, a.cfg.Settings, nil) })
	openDirBtn.Clicked().Attach(func() { a.openOutputDir() })

	pathRow, _ := newRow(head)
	a.headerLabel = newText(pathRow, "")
	_ = a.headerLabel.SetEllipsisMode(walk.EllipsisEnd)
	_, _ = walk.NewHSpacer(pathRow)

	// --- two column body: inputs left, run controls right ----------------
	body, err := walk.NewComposite(mw)
	if err != nil {
		return err
	}
	bodyLay := walk.NewHBoxLayout()
	bodyLay.SetMargins(walk.Margins{})
	bodyLay.SetSpacing(12)
	_ = body.SetLayout(bodyLay)
	_ = root.SetStretchFactor(body, 1)

	left, err := walk.NewComposite(body)
	if err != nil {
		return err
	}
	leftLay := walk.NewVBoxLayout()
	leftLay.SetMargins(walk.Margins{})
	leftLay.SetSpacing(0)
	_ = left.SetLayout(leftLay)
	_ = left.SetMinMaxSize(walk.Size{Width: 580}, walk.Size{})
	_ = bodyLay.SetStretchFactor(left, 5)

	a.tabs, err = walk.NewTabWidget(left)
	if err != nil {
		return err
	}
	_ = leftLay.SetStretchFactor(a.tabs, 1)
	a.ref = newRefPanel(a, a.tabs)
	a.fl = newFLPanel(a, a.tabs)
	a.img = newImgPanel(a, a.tabs)

	right, err := walk.NewComposite(body)
	if err != nil {
		return err
	}
	rightLay := walk.NewVBoxLayout()
	rightLay.SetMargins(walk.Margins{})
	rightLay.SetSpacing(8)
	_ = right.SetLayout(rightLay)
	_ = right.SetMinMaxSize(walk.Size{Width: 430}, walk.Size{})
	_ = bodyLay.SetStretchFactor(right, 4)

	// --- generation settings ---------------------------------------------
	setBox, _ := newGroup(right, L("生成设置", "Generation"))

	rowOut, _ := newRow(setBox)
	newFixedText(rowOut, L("输出目录", "Output folder"), 74)
	a.outDirEdit, _ = walk.NewLineEdit(rowOut)
	_ = a.outDirEdit.SetMinMaxSize(walk.Size{Width: 140}, walk.Size{})
	outBrowse := newButton(rowOut, L("浏览…", "Browse…"), 58)
	outBrowse.Clicked().Attach(func() { a.browseDirInto(a.outDirEdit) })
	_, _ = walk.NewHSpacer(rowOut)

	rowName, _ := newRow(setBox)
	newFixedText(rowName, L("文件名前缀", "File prefix"), 74)
	a.prefixEdit, _ = walk.NewLineEdit(rowName)
	_ = a.prefixEdit.SetMinMaxSize(walk.Size{Width: 120}, walk.Size{Width: 260})
	nameHint := newText(rowName, L("自动递增：前缀_0001.mp4", "Auto number: prefix_0001.mp4"))
	_ = nameHint.SetEllipsisMode(walk.EllipsisEnd)
	_, _ = walk.NewHSpacer(rowName)

	rowMain, _ := newRow(setBox)
	newFixedText(rowMain, L("分辨率", "Resolution"), 54)
	a.sizeCombo = newEditableCombo(rowMain, sizePresetLabels("auto"), 240)
	newFixedText(rowMain, L("种子", "Seed"), 34)
	a.seedEdit, _ = walk.NewNumberEdit(rowMain)
	_ = a.seedEdit.SetRange(-1, 2147483647)
	_ = a.seedEdit.SetDecimals(0)
	_ = a.seedEdit.SetMinMaxSize(walk.Size{Width: 84}, walk.Size{Width: 84})
	_ = a.seedEdit.SetToolTipText(L("-1 = 随机；固定数字可复现同一结果。也可在右侧选择“固定/随机”。",
		"-1 = random; a fixed number reproduces the same result. You can also use Fixed/Random on the right."))
	a.seedMode = newEditableCombo(rowMain, seedModeLabels(), 78)
	_ = a.seedMode.SetMinMaxSize(walk.Size{Width: 78}, walk.Size{Width: 78})
	_ = a.seedMode.SetToolTipText(L("随机：每次用 -1；固定：使用当前数字种子。", "Random: use -1 each time; Fixed: keep the current numeric seed."))
	_, _ = walk.NewHSpacer(rowMain)

	// Orientation reshapes the resolution preset; the VRAM cap limits how much
	// GPU memory tela may use (below that it streams and spills to cache).
	rowShape, _ := newRow(setBox)
	newFixedText(rowShape, L("方向", "Orientation"), 54)
	a.orientCombo, _ = walk.NewComboBox(rowShape)
	_ = a.orientCombo.SetModel(orientationLabels())
	_ = a.orientCombo.SetMinMaxSize(walk.Size{Width: 170}, walk.Size{Width: 170})
	_ = a.orientCombo.SetToolTipText(L("横屏 / 竖屏 / 方形：会同步切换分辨率列表的形状（同一档像素量）。",
		"Landscape / portrait / square: also switches the resolution list to that shape (same pixel-budget tiers)."))
	newFixedText(rowShape, L("显存上限", "VRAM cap"), 62)
	a.vramCombo, _ = walk.NewComboBox(rowShape)
	_ = a.vramCombo.SetModel(vramLabels())
	_ = a.vramCombo.SetMinMaxSize(walk.Size{Width: 110}, walk.Size{Width: 110})
	_ = a.vramCombo.SetToolTipText(L("限制 tela 可占用的显存（--vram-budget）；显存不够时会自动流式加载并溢出到 cache\\spill，而不是直接报 OOM。",
		"Caps the GPU memory tela may use (--vram-budget); when tight it streams weights and spills to cache\\spill instead of failing with OOM."))
	_, _ = walk.NewHSpacer(rowShape)

	updateSizeTip := func() {
		ov := "auto"
		if i := a.orientCombo.CurrentIndex(); i >= 0 && i < len(orientations()) {
			ov = orientations()[i].Value
		}
		eff := effectiveSize(a.sizeCombo.Text(), ov)
		tip := describeSize(eff)
		if eff != resolveSizeValue(a.sizeCombo.Text()) {
			tip += L("（已按方向调整为 ", " (reshaped to ") + eff + L("）", ")")
		}
		_ = a.sizeCombo.SetToolTipText(tip + "\n\n" +
			L("也可直接输入 宽x高，宽高需为 32 的倍数。更高分辨率（如 2K）需要更多显存/时间。", "You can also type WxH; both sides must be multiples of 32. Higher resolutions (e.g. 2K) need more VRAM/time."))
	}
	syncSizeList := func() {
		ov := "auto"
		if i := a.orientCombo.CurrentIndex(); i >= 0 && i < len(orientations()) {
			ov = orientations()[i].Value
		}
		keep := resolveSizeValue(a.sizeCombo.Text())
		if keep == "" {
			keep = "0.92mp"
		}
		// Reshape the current value to the selected orientation so the combo shows
		// the matching WxH (e.g. 1280x704 -> 704x1280 when switching to portrait).
		reshaped := applyOrientation(keep, ov)
		_ = a.sizeCombo.SetModel(sizePresetLabels(ov))
		_ = a.sizeCombo.SetText(sizeLabelForValue(reshaped, ov))
		updateSizeTip()
	}
	updateSizeTip()
	a.sizeCombo.TextChanged().Attach(updateSizeTip)
	a.orientCombo.CurrentIndexChanged().Attach(syncSizeList)
	a.seedMode.TextChanged().Attach(func() { a.applySeedMode(false) })
	a.seedEdit.ValueChanged().Attach(func() { a.syncSeedModeLabel() })

	rowLen, _ := newRow(setBox)
	newFixedText(rowLen, L("时长", "Length"), 44)
	a.durCombo = newEditableCombo(rowLen, secondsPresets(), 92)
	_ = a.durCombo.SetToolTipText(L("默认按时长（秒）；最长 "+strconv.Itoa(maxSecondsH3)+" 秒",
		"Defaults to seconds; maximum "+strconv.Itoa(maxSecondsH3)+" s"))
	a.durChk, _ = walk.NewCheckBox(rowLen)
	_ = a.durChk.SetText(L("按帧数", "By frames"))
	_ = a.durChk.SetMinMaxSize(walk.Size{Width: 88}, walk.Size{Width: 88})
	newFixedText(rowLen, L("帧数", "Frames"), 34)
	a.framesCombo = newEditableCombo(rowLen, framePresets(), 76)
	a.lengthNote = newText(rowLen, "")
	_ = a.lengthNote.SetMinMaxSize(walk.Size{Width: 78}, walk.Size{})
	_, _ = walk.NewHSpacer(rowLen)

	rowExtra, _ := newRow(setBox)
	a.audioChk, _ = walk.NewCheckBox(rowExtra)
	_ = a.audioChk.SetText(L("生成音频", "Generate audio"))
	_ = a.audioChk.SetMinMaxSize(walk.Size{Width: 112}, walk.Size{Width: 112})
	_ = a.audioChk.SetToolTipText(L("关闭时传 --audio none；参考视频中的原声仍可作为参考",
		"When off, passes --audio none; audio in reference videos can still be used"))
	newFixedText(rowExtra, L("额外参数", "Extra args"), 66)
	a.extraEdit, _ = walk.NewLineEdit(rowExtra)
	_ = a.extraEdit.SetMinMaxSize(walk.Size{Width: 100}, walk.Size{})
	_ = a.extraEdit.SetToolTipText(L("可选，直接追加 tela 原生参数，例如：--vram-budget 8gb --preload-codecs on",
		"Optional raw tela flags, e.g. --vram-budget 8gb --preload-codecs on"))
	_, _ = walk.NewHSpacer(rowExtra)

	// --- run --------------------------------------------------------------
	runBox, _ := newGroup(right, L("开始生成", "Render"))
	rowLora, _ := newRow(runBox)
	newFixedText(rowLora, L("加速 LoRA", "Acceleration LoRA"), 84)
	a.loraCombo, _ = walk.NewComboBox(rowLora)
	_ = a.loraCombo.SetMinMaxSize(walk.Size{Width: 236}, walk.Size{Width: 236})
	a.loraCombo.CurrentIndexChanged().Attach(func() { a.onLoraChanged() })
	_, _ = walk.NewHSpacer(rowLora)

	loraHintRow, _ := newRow(runBox)
	a.loraHint = newText(loraHintRow, "")
	if a.fontSmall != nil {
		a.loraHint.SetFont(a.fontSmall)
	}
	_ = a.loraHint.SetEllipsisMode(walk.EllipsisEnd)
	_, _ = walk.NewHSpacer(loraHintRow)

	rowBtn, _ := newRow(runBox)
	a.runBtn = newButton(rowBtn, L("开始生成", "Start render"), 128)
	_ = a.runBtn.SetMinMaxSize(walk.Size{Width: 128, Height: 34}, walk.Size{Width: 128})
	if bf, err := walk.NewFont("Microsoft YaHei UI", 10, walk.FontBold); err == nil {
		a.runBtn.SetFont(bf)
		mw.AddDisposable(bf)
	}
	a.stopBtn = newButton(rowBtn, L("停止", "Stop"), 74)
	_ = a.stopBtn.SetMinMaxSize(walk.Size{Width: 74, Height: 34}, walk.Size{Width: 74})
	cmdBtn := newButton(rowBtn, L("查看命令…", "View command…"), 112)
	_ = cmdBtn.SetMinMaxSize(walk.Size{Height: 34}, walk.Size{})
	_, _ = walk.NewHSpacer(rowBtn)
	a.runBtn.Clicked().Attach(func() { a.startRender() })
	a.stopBtn.Clicked().Attach(func() { a.stopRun() })
	cmdBtn.Clicked().Attach(func() { a.previewCommand() })

	previewRow, _ := newRow(runBox)
	a.outputPreview = newText(previewRow, "")
	_ = a.outputPreview.SetEllipsisMode(walk.EllipsisEnd)
	_, _ = walk.NewHSpacer(previewRow)

	progRow, _ := newRow(runBox)
	a.prog, _ = walk.NewProgressBar(progRow)
	a.prog.SetRange(0, 100)
	a.prog.SetValue(0)
	_ = a.prog.SetMinMaxSize(walk.Size{Height: 16}, walk.Size{})
	_, _ = walk.NewHSpacer(progRow)

	stageRow, _ := newRow(runBox)
	a.stageLabel = newText(stageRow, L("空闲：填好参数后点“开始生成”", "Idle: fill in the settings, then click Start render"))
	_ = a.stageLabel.SetEllipsisMode(walk.EllipsisEnd)
	_, _ = walk.NewHSpacer(stageRow)

	// --- log --------------------------------------------------------------
	logBox, logLayout := newGroup(right, L("执行日志", "Log"))
	_ = logBox.SetMinMaxSize(walk.Size{Height: 150}, walk.Size{})
	_ = rightLay.SetStretchFactor(logBox, 1)
	logHead, _ := newRow(logBox)
	logHint := newText(logHead, L("tela 输出实时显示（已去除颜色代码）", "Live tela output (ANSI colors stripped)"))
	_ = logHint.SetEllipsisMode(walk.EllipsisEnd)
	_, _ = walk.NewHSpacer(logHead)
	copyLogBtn := newButton(logHead, L("复制", "Copy"), 58)
	clearLogBtn := newButton(logHead, L("清空", "Clear"), 58)
	copyLogBtn.Clicked().Attach(func() {
		if err := walk.Clipboard().SetText(a.logEdit.Text()); err == nil {
			a.setStatus(L("日志已复制到剪贴板", "Log copied to clipboard"))
		}
	})
	clearLogBtn.Clicked().Attach(func() { _ = a.logEdit.SetText("") })

	a.logEdit = newMultiText(logBox, 120)
	_ = a.logEdit.SetReadOnly(true)
	if f := newMonoFont(); f != nil {
		a.logEdit.SetFont(f)
		mw.AddDisposable(f)
	}
	_ = logLayout.SetStretchFactor(a.logEdit, 1)

	// --- status bar -------------------------------------------------------
	sb := mw.StatusBar()
	item := walk.NewStatusBarItem()
	_ = item.SetText(L("就绪", "Ready"))
	_ = sb.Items().Add(item)
	sb.SetVisible(true)
	a.statusItem = item

	// --- wire events ------------------------------------------------------
	a.prefixEdit.TextChanged().Attach(func() { a.refreshOutputPreview() })
	a.outDirEdit.TextChanged().Attach(func() { a.refreshOutputPreview() })
	a.durCombo.TextChanged().Attach(func() {
		if a.syncingUI {
			return
		}
		a.syncFramesFromDuration()
	})
	a.framesCombo.TextChanged().Attach(func() {
		if a.syncingUI {
			return
		}
		if a.durChk.Checked() {
			a.syncDurationFromFrames()
		}
	})
	a.durChk.CheckedChanged().Attach(func() {
		if a.syncingUI {
			return
		}
		a.applyLengthMode()
	})
	a.tabs.CurrentIndexChanged().Attach(func() {
		a.rebuildLoraCombo()
		a.applyModeControls()
		a.refreshOutputPreview()
		a.refreshRunHint()
	})

	// Files dropped anywhere on the window fill the matching reference slots.
	mw.DropFiles().Attach(func(files []string) { a.handleDrop(files) })

	mw.Closing().Attach(func(canceled *bool, reason walk.CloseReason) {
		debugLog("closing reason=%v running=%v", reason, a.isRunning())
		if a.isRunning() {
			if walk.MsgBox(mw, L("退出", "Exit"), L("正在生成视频，确定要终止任务并退出吗？", "A render is running. Stop it and exit?"), walk.MsgBoxYesNo|walk.MsgBoxIconWarning) != walk.DlgCmdYes {
				*canceled = true
				return
			}
			a.killForExit()
		}
		a.closing = true
		a.stopAudio()
		a.collectUI()
		_ = saveConfig(a.cfgPath, a.cfg)
	})

	// --- restore persisted state -----------------------------------------
	a.ref.Apply(a.cfg.UI.Ref)
	a.fl.Apply(a.cfg.UI.FL)
	if a.img != nil {
		a.img.Apply(a.cfg.UI.Img)
	}
	_ = a.outDirEdit.SetText(a.cfg.Settings.OutputDir)
	_ = a.prefixEdit.SetText(a.cfg.UI.OutputPrefix)
	_ = a.orientCombo.SetText(orientationLabel(a.cfg.UI.Orientation))
	_ = a.sizeCombo.SetModel(sizePresetLabels(a.cfg.UI.Orientation))
	_ = a.sizeCombo.SetText(sizeLabelForValue(a.cfg.UI.Size, a.cfg.UI.Orientation))
	_ = a.vramCombo.SetText(vramLabelForValue(a.cfg.UI.Vram))
	a.lastFixedSeed = a.cfg.UI.Seed
	if a.lastFixedSeed < 0 {
		a.lastFixedSeed = 1
	}
	a.seedEdit.SetValue(float64(a.cfg.UI.Seed))
	if a.seedMode != nil {
		if a.cfg.UI.Seed < 0 {
			_ = a.seedMode.SetCurrentIndex(0)
		} else {
			_ = a.seedMode.SetCurrentIndex(1)
		}
	}
	a.audioChk.SetChecked(a.cfg.UI.Audio)
	_ = a.extraEdit.SetText(a.cfg.UI.ExtraArgs)

	a.syncingUI = true
	_ = a.durCombo.SetText(localizeSecondsText(a.cfg.UI.Seconds))
	a.durChk.SetChecked(a.cfg.UI.ByFrames)
	_ = a.framesCombo.SetText(a.cfg.UI.Frames)
	a.syncingUI = false
	a.applyModeControls()
	a.rebuildLoraCombo()

	a.refreshHeader()
	a.refreshOutputPreview()
	a.refreshRunHint()
	a.setRunButtons(false)

	// Dev hook for layout checks: TELA_H3_TEST_TAB=1 opens 首尾帧, =2 opens 生成图片.
	if s := os.Getenv("TELA_H3_TEST_TAB"); s != "" {
		if idx, err := strconv.Atoi(s); err == nil && a.tabs != nil {
			_ = a.tabs.SetCurrentIndex(idx)
		}
	}
	if s := os.Getenv("TELA_H3_TEST_MEDIA"); s != "" {
		if idx, err := strconv.Atoi(s); err == nil {
			if a.ref != nil && a.ref.tabs != nil {
				_ = a.ref.tabs.SetCurrentIndex(idx)
			}
			if a.fl != nil && a.fl.tabs != nil {
				_ = a.fl.tabs.SetCurrentIndex(idx)
			}
		}
	}

	return nil
}

func newEditableCombo(parent walk.Container, items []string, width int) *walk.ComboBox {
	cb, _ := walk.NewComboBox(parent)
	_ = cb.SetModel(items)
	_ = cb.SetMinMaxSize(walk.Size{Width: width}, walk.Size{Width: width})
	return cb
}

func secondsPresets() []string {
	vals := []int{1, 2, 3, 4, 5, 6, 8, 10, 15, 20, 30, 45, maxSecondsH3}
	out := make([]string, len(vals))
	for i, v := range vals {
		out[i] = formatSeconds(float64(v))
	}
	return out
}

func framePresets() []string {
	var out []string
	for n := 5; n <= maxFramesH3; n += 17 {
		out = append(out, strconv.Itoa(n))
	}
	return out
}

// applyLengthMode enables the active length input and derives the other one.
func (a *App) applyLengthMode() {
	byFrames := a.durChk.Checked()
	a.durCombo.SetEnabled(!byFrames && a.mode() != modeImg)
	a.framesCombo.SetEnabled(byFrames && a.mode() != modeImg)
	if byFrames {
		a.syncDurationFromFrames()
	} else {
		a.syncFramesFromDuration()
	}
}

func (a *App) syncFramesFromDuration() {
	sec, err := parseSecondsText(a.durCombo.Text())
	if err != nil {
		_ = a.lengthNote.SetText(L("时长无效", "Invalid length"))
		return
	}
	n, real := framesForSeconds(sec)
	a.syncingUI = true
	_ = a.framesCombo.SetText(strconv.Itoa(n))
	a.syncingUI = false
	_ = a.lengthNote.SetText(L(fmt.Sprintf("实际 %.1f 秒", real), fmt.Sprintf("actual %.1fs", real)))
}

func (a *App) syncDurationFromFrames() {
	n, err := strconv.Atoi(strings.TrimSpace(a.framesCombo.Text()))
	if err != nil || n < 5 {
		_ = a.lengthNote.SetText(L("帧数无效", "Invalid frames"))
		return
	}
	sec := secondsForFrames(n)
	a.syncingUI = true
	_ = a.durCombo.SetText(formatSeconds(sec))
	a.syncingUI = false
	_ = a.lengthNote.SetText(L(fmt.Sprintf("%.1f 秒", sec), fmt.Sprintf("%.1fs", sec)))
}

func (a *App) collectUI() {
	if a.ref == nil || a.fl == nil {
		return
	}
	u := a.cfg.UI
	u.Ref = a.ref.State()
	u.FL = a.fl.State()
	if a.img != nil {
		u.Img = a.img.State()
	}
	u.OutputPrefix = a.prefixEdit.Text()
	u.Size = resolveSizeValue(a.sizeCombo.Text())
	u.Orientation = orientationValueAt(a.orientCombo.CurrentIndex())
	u.Vram = vramValueAt(a.vramCombo.CurrentIndex())
	u.Frames = a.framesCombo.Text()
	u.Seconds = a.durCombo.Text()
	u.ByFrames = a.durChk.Checked()
	u.Seed = int(a.seedEdit.Value())
	u.Audio = a.audioChk.Checked()
	u.ExtraArgs = a.extraEdit.Text()
	a.cfg.UI = mergeUI(u)
}

func (a *App) refreshHeader() {
	s := a.cfg.Settings
	txt := fmt.Sprintf(L("ComfyUI 权重：%s    工作目录：%s    输出：%s", "ComfyUI weights: %s    Work dir: %s    Output: %s"),
		s.ComfyModelsDir, s.WorkDir, s.OutputDir)
	_ = a.headerLabel.SetText(txt)
	_ = a.headerLabel.SetToolTipText(txt)
}

// refreshRunHint updates the status bar and preview text for the active tab.
func (a *App) refreshRunHint() {
	switch a.mode() {
	case modeFL:
		a.setStatus(L("首尾帧 · FL2V / T2V — 首尾帧都可留空，留空即文生视频",
			"First/last frame · FL2V / T2V — both frames optional; leave both empty for text-to-video"))
	case modeImg:
		a.setStatus(L("生成图片 · T2I — 输出单张 PNG；可加参考图，用 <Picture 1> 指代",
			"Image · T2I — writes a single PNG; add references and refer to them as <Picture 1>"))
	default:
		a.setStatus(L("参考模型 · Ref2V — 填好参考素材和六段式提示词后点“开始生成”",
			"Reference · Ref2V — add references and a six-section prompt, then click Start render"))
	}
}

func seedModeLabels() []string {
	return []string{L("随机", "Random"), L("固定", "Fixed")}
}

func (a *App) seedIsRandom() bool {
	// Combo index 0 = Random, 1 = Fixed. Fall back to the numeric value.
	if a.seedMode != nil {
		if i := a.seedMode.CurrentIndex(); i >= 0 {
			return i == 0
		}
		txt := strings.TrimSpace(a.seedMode.Text())
		if txt == L("固定", "Fixed") || strings.EqualFold(txt, "fixed") {
			return false
		}
		if txt == L("随机", "Random") || strings.EqualFold(txt, "random") {
			return true
		}
	}
	return int(a.seedEdit.Value()) < 0
}

func (a *App) syncSeedModeLabel() {
	if a.seedMode == nil || a.syncingUI {
		return
	}
	want := 1
	if int(a.seedEdit.Value()) < 0 {
		want = 0
	}
	if a.seedMode.CurrentIndex() != want {
		a.syncingUI = true
		_ = a.seedMode.SetCurrentIndex(want)
		a.syncingUI = false
	}
}

func (a *App) applySeedMode(fromUser bool) {
	if a.seedMode == nil || a.syncingUI {
		return
	}
	random := a.seedIsRandom()
	a.syncingUI = true
	if random {
		if v := int(a.seedEdit.Value()); v >= 0 {
			a.lastFixedSeed = v
		}
		a.seedEdit.SetValue(-1)
	} else {
		if int(a.seedEdit.Value()) < 0 {
			v := a.lastFixedSeed
			if v < 0 {
				v = 1
			}
			a.seedEdit.SetValue(float64(v))
		}
	}
	a.syncingUI = false
	_ = fromUser
}

func (a *App) mode() string {
	if a.tabs != nil {
		switch a.tabs.CurrentIndex() {
		case 1:
			return modeFL
		case 2:
			return modeImg
		}
	}
	return modeRef
}

// applyModeControls disables the video-only controls on the image tab: a still
// is a single frame with no audio track.
func (a *App) applyModeControls() {
	isImage := a.mode() == modeImg
	a.durCombo.SetEnabled(!isImage)
	a.framesCombo.SetEnabled(!isImage)
	a.durChk.SetEnabled(!isImage)
	a.audioChk.SetEnabled(!isImage)
	if isImage {
		_ = a.lengthNote.SetText(L("图片为单帧", "Single frame"))
		return
	}
	a.applyLengthMode()
}

func (a *App) refreshOutputPreview() {
	if a.outputPreview == nil {
		return
	}
	dir := strings.TrimSpace(a.outDirEdit.Text())
	if dir == "" {
		_ = a.outputPreview.SetText(L("本次输出：未设置输出目录", "Output: output folder not set"))
		return
	}
	p, err := nextOutputPath(dir, a.prefixEdit.Text(), outputExt(a.mode() == modeImg))
	if err != nil {
		_ = a.outputPreview.SetText(L("本次输出：", "Output: ") + err.Error())
		return
	}
	_ = a.outputPreview.SetText(L("本次输出：", "Output: ") + p)
	_ = a.outputPreview.SetToolTipText(p)
}

func (a *App) setStatus(s string) {
	if a.statusItem != nil {
		_ = a.statusItem.SetText(s)
	}
}

func (a *App) setRunButtons(running bool) {
	if a.runBtn != nil {
		a.runBtn.SetEnabled(!running)
	}
	if a.stopBtn != nil {
		a.stopBtn.SetEnabled(running)
	}
}

func (a *App) refreshRunStatus() {
	a.mu.Lock()
	running := a.running
	start := a.runStart
	last := a.lastLine
	a.mu.Unlock()
	if !running || a.closing {
		return
	}
	a.tickProgress(last, start)
	a.setStatus(fmt.Sprintf(L("运行中 · 已用 %s · %s", "Running · elapsed %s · %s"), shortDuration(time.Since(start)), truncateRunes(last, 100)))
}

// --- progress ----------------------------------------------------------
//
// tela does not print step percentages, so the bar follows the known stages of
// a render (load → encode → sample → decode → mux) and creeps inside each one.

type stageInfo struct {
	name     string
	from, to int
}

func stageForLine(line string) (stageInfo, bool) {
	l := strings.ToLower(line)
	switch {
	case strings.Contains(l, "stages ") || strings.Contains(l, "clip i=") || strings.Contains(l, "render ·"):
		return stageInfo{L("收尾 / 封装", "Finishing / muxing"), 92, 98}, true
	case strings.Contains(l, "decode video_vae") || strings.Contains(l, "video_vae loaded"):
		return stageInfo{L("解码视频", "Decoding video"), 76, 92}, true
	case strings.Contains(l, "dit_stream") || strings.Contains(l, "sample"):
		return stageInfo{L("采样（加速 LoRA）", "Sampling (accel LoRA)"), 48, 76}, true
	case strings.Contains(l, "text_encoder prefix") || strings.Contains(l, "cache prompt") || strings.Contains(l, "clip i="):
		return stageInfo{L("编码提示词", "Encoding prompt"), 42, 48}, true
	case strings.Contains(l, "ready in"):
		return stageInfo{L("权重就绪", "Weights ready"), 34, 42}, true
	case strings.Contains(l, "model checkpoint") || strings.Contains(l, "dit_load") ||
		strings.Contains(l, "model text_encoder") || strings.Contains(l, "model video_vae") ||
		strings.Contains(l, "model lora"):
		return stageInfo{L("加载权重", "Loading weights"), 8, 34}, true
	}
	return stageInfo{}, false
}

func (a *App) beginProgress() {
	if a.prog == nil {
		return
	}
	a.progStage = L("加载权重（冷启动可能要几分钟）", "Loading weights (cold start may take minutes)")
	a.progFrom, a.progTo = 4, 30
	a.progValue = 4
	a.progStart = time.Now()
	_ = a.prog.SetMarqueeMode(false)
	a.prog.SetValue(4)
	if a.stageLabel != nil {
		_ = a.stageLabel.SetText(L("加载权重 · 已用 0 秒", "Loading weights · elapsed 0s"))
	}
}

func (a *App) tickProgress(last string, started time.Time) {
	if a.prog == nil {
		return
	}
	if st, ok := stageForLine(last); ok && st.name != a.progStage {
		if st.from < a.progValue {
			st.from = a.progValue
		}
		if st.to < st.from {
			st.to = st.from
		}
		a.progStage = st.name
		a.progFrom, a.progTo = st.from, st.to
		a.progStart = time.Now()
	}
	if a.progStart.IsZero() {
		a.progStart = time.Now()
	}
	frac := 1 - math.Exp(-time.Since(a.progStart).Seconds()/10)
	val := a.progFrom + int(float64(a.progTo-a.progFrom)*frac)
	if val > a.progValue {
		a.progValue = val
		if a.prog.Value() != a.progValue {
			a.prog.SetValue(a.progValue)
		}
	}
	if a.stageLabel != nil {
		_ = a.stageLabel.SetText(fmt.Sprintf(L("%s · 已用 %s", "%s · elapsed %s"), a.progStage, shortDuration(time.Since(started))))
	}
}

func (a *App) endProgress(ok bool, status string) {
	if a.prog == nil {
		return
	}
	a.progStage = ""
	a.progStart = time.Time{}
	if ok {
		a.progValue = 100
		a.prog.SetValue(100)
	} else {
		a.progValue = 0
		a.prog.SetValue(0)
	}
	if a.stageLabel != nil {
		_ = a.stageLabel.SetText(status)
	}
}

func (a *App) appendLogUI(s string) {
	if a.closing || a.logEdit == nil {
		return
	}
	a.logEdit.AppendText(s)
	if a.logEdit.TextLength() > 400_000 {
		t := a.logEdit.Text()
		if len(t) > 180_000 {
			cut := t[len(t)-180_000:]
			for len(cut) > 0 && !utf8.RuneStart(cut[0]) {
				cut = cut[1:]
			}
			_ = a.logEdit.SetText(L("…（较早日志已截断）…\r\n", "…(older log truncated)…\r\n") + cut)
		}
	}
	n := a.logEdit.TextLength()
	a.logEdit.SetTextSelection(n, n)
	a.logEdit.ScrollToCaret()
}

func (a *App) openOutputDir() {
	dir := strings.TrimSpace(a.outDirEdit.Text())
	if dir == "" {
		walkMsgErr(a, L("输出目录为空", "Output folder is empty"), L("请先在“设置”里指定视频输出目录。", "Choose an output folder in Settings first."))
		return
	}
	if err := ensureDir(dir); err != nil {
		walkMsgErr(a, L("打开输出目录失败", "Could not open output folder"), err.Error())
		return
	}
	_ = exec.Command("explorer.exe", dir).Start()
}

func (a *App) previewCommand() {
	in, err := a.currentInput()
	if err != nil {
		walkMsgErr(a, L("参数有误", "Invalid settings"), err.Error())
		return
	}
	p, err := buildPlan(a.cfg.Settings, in)
	if err != nil {
		walkMsgErr(a, L("无法组合命令", "Could not build command"), err.Error())
		return
	}
	a.showCommandDialog(p)
}

func walkMsgInfo(a *App, title, text string) {
	walk.MsgBox(a.mw, title, text, walk.MsgBoxOK|walk.MsgBoxIconInformation)
}

func walkMsgErr(a *App, title, text string) {
	walk.MsgBox(a.mw, title, text, walk.MsgBoxOK|walk.MsgBoxIconError)
}

// --- drag & drop --------------------------------------------------------

func mediaKindFor(path string) string {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".png", ".jpg", ".jpeg", ".webp", ".bmp", ".gif":
		return "image"
	case ".mp4", ".mov", ".mkv", ".webm", ".avi", ".m4v":
		return "video"
	case ".wav", ".mp3", ".flac", ".m4a", ".ogg", ".aac", ".opus":
		return "audio"
	}
	return ""
}

// handleDrop fills the reference cards of the visible tab from dropped files.
func (a *App) handleDrop(files []string) {
	if len(files) == 0 {
		return
	}
	// The image tab only takes pictures; anything else is reported as ignored.
	if a.mode() == modeImg && a.img != nil {
		var images []string
		ignored := 0
		for _, f := range files {
			if mediaKindFor(f) == "image" && fileExists(f) {
				images = append(images, f)
			} else {
				ignored++
			}
		}
		added := a.img.AddImageFiles(images)
		skipped := len(images) - added
		switch {
		case added > 0 && skipped == 0 && ignored == 0:
			a.setStatus(fmt.Sprintf(L("已添加 %d 张参考图", "Added %d reference image(s)"), added))
		case added > 0:
			a.setStatus(fmt.Sprintf(L("已添加 %d 张；%d 张未添加（重复或已满），%d 个文件类型不支持",
				"Added %d; %d skipped (duplicate or no free slot), %d unsupported"), added, skipped, ignored))
		default:
			a.setStatus(L("没有添加：参考图重复、位已满或类型不支持（图片标签只接收图片）",
				"Nothing added: duplicates, no free slot, or unsupported type (the image tab takes pictures only)"))
		}
		return
	}
	panel := a.activeMediaPanel()
	if panel == nil {
		return
	}
	groups := map[string][]string{}
	ignored := 0
	for _, f := range files {
		kind := mediaKindFor(f)
		if kind == "" || !fileExists(f) {
			ignored++
			continue
		}
		groups[kind] = append(groups[kind], f)
	}
	added, skipped := 0, 0
	for _, kind := range []string{"image", "video", "audio"} {
		if len(groups[kind]) == 0 {
			continue
		}
		n := panel.AddFiles(kind, groups[kind])
		added += n
		skipped += len(groups[kind]) - n
	}
	switch {
	case added > 0 && skipped == 0:
		a.setStatus(fmt.Sprintf(L("已添加 %d 个参考文件", "Added %d reference file(s)"), added))
	case added > 0:
		a.setStatus(fmt.Sprintf(L("已添加 %d 个；%d 个未添加（重复或参考位已满）",
			"Added %d; %d skipped (duplicate or no free slot)"), added, skipped))
	case skipped > 0:
		a.setStatus(fmt.Sprintf(L("没有添加：%d 个文件重复或参考位已满", "Nothing added: %d duplicate or no free slot"), skipped))
	case ignored > 0:
		a.setStatus(L("拖入的文件类型不支持（支持图片 / 视频 / 音频）", "Unsupported file type (images / videos / audio only)"))
	}
}
