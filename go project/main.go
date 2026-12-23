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
	"unsafe"

	"github.com/lxn/walk"

	"telah3/internal/core"
	"telah3/internal/engine/router"
	"telah3/internal/queue"
)

type App struct {
	mw      *walk.MainWindow
	cfg     Config
	cfgPath string

	pageHost          *walk.Composite
	workflowPages     []walk.Widget
	workflowButtons   []*walk.PushButton
	cardStyleIndex    int
	activeMode        string
	buildingMode      string
	ref               *RefPanel
	fl                *FLPanel
	img               *ImgPanel
	upscale           *UpscalePanel
	queuePage         *QueuePage
	queueSvc          *queue.Service
	queueRouter       *router.Router
	h3Only            []walk.Widget
	imageHiddenRows   []*walk.Composite
	queueOnlyRows     []walk.Widget
	oneshotRows       []walk.Widget
	upscaleHiddenRows []walk.Widget
	queueHiddenRows   []walk.Widget

	headerLabel    *walk.Label
	outDirEdit     *walk.LineEdit
	prefixEdit     *walk.LineEdit
	sizeCombo      *walk.ComboBox
	orientCombo    *walk.ComboBox
	vramCombo      *walk.ComboBox
	framesEdit     *walk.LineEdit
	durEdit        *walk.LineEdit
	durChk         *walk.CheckBox
	lengthNote     *walk.Label
	seedEdit       *walk.NumberEdit
	seedMode       *walk.ComboBox
	lastFixedSeed  int
	audioChk       *walk.CheckBox
	audioModeCombo *walk.ComboBox

	runBtn              *walk.PushButton
	stopBtn             *walk.PushButton
	queueAddBtn         *walk.PushButton
	updateTaskBtn       *walk.PushButton
	cancelUpdateTaskBtn *walk.PushButton
	editingTaskID       string
	viewCmdBtn          *walk.PushButton
	queueStartBtn       *walk.PushButton
	queuePauseBtn       *walk.PushButton
	queueRefreshBtn     *walk.PushButton
	queueRecycleBox     *walk.ComboBox
	taskSummary         *walk.TextEdit
	navFont             *walk.Font
	navActiveFont       *walk.Font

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
	runJob   interface{ Cancel() error }
	running  bool
	stopping bool
	runStart time.Time
	lastLine string

	closing bool

	queueMu       sync.Mutex
	queueTasks    []core.TaskRecord
	queueSelected int
	queueStatus   queue.Status
	queueState    core.QueueState
}

var (
	procSetProcessDPIAware = syscall.NewLazyDLL("user32.dll").NewProc("SetProcessDPIAware")
	procShowWindow         = syscall.NewLazyDLL("user32.dll").NewProc("ShowWindow")
)

// maxMainWindow starts the app with the window maximized. This also applies to
// a fresh process started after switching the interface language.
func maxMainWindow(mw *walk.MainWindow) {
	if mw == nil {
		return
	}
	hwnd := mw.Handle()
	if hwnd == 0 {
		return
	}
	const swMaximize = 3
	_, _, _ = procShowWindow.Call(uintptr(hwnd), uintptr(swMaximize))
}

// applyAppIcon shows the embedded icon in the title bar and taskbar. The EXE
// resource icon alone only affects Explorer; a window must set WM_SETICON too.
func applyAppIcon(mw *walk.MainWindow) {
	if mw == nil {
		return
	}
	ico, err := walk.NewIconFromResourceId(1)
	if err != nil || ico == nil {
		// Fallback for builds without the resource: use the file shipped in the
		// portable package.
		path := filepath.Join(filepath.Dir(os.Args[0]), "Tela EasyUIico.ico")
		ico, err = walk.NewIconFromFile(path)
		if err != nil || ico == nil {
			return
		}
	}
	_ = mw.SetIcon(ico)
}

func applyWin11WindowStyle(mw *walk.MainWindow) {
	if mw == nil {
		return
	}
	hwnd := mw.Handle()
	if hwnd == 0 {
		return
	}
	dwm := syscall.NewLazyDLL("dwmapi.dll")
	setAttr := dwm.NewProc("DwmSetWindowAttribute")
	if err := setAttr.Find(); err != nil {
		return // old Windows / no DWM support
	}
	// Dark title bar (Win10 1809+ / Win11). Attribute 20 is the documented one;
	// 19 is accepted by older Win10 builds. Unsupported attributes are ignored.
	on := int32(1)
	_, _, _ = setAttr.Call(uintptr(hwnd), uintptr(20), uintptr(unsafe.Pointer(&on)), unsafe.Sizeof(on))
	_, _, _ = setAttr.Call(uintptr(hwnd), uintptr(19), uintptr(unsafe.Pointer(&on)), unsafe.Sizeof(on))
	// Rounded corners (Win11). DWMWCP_ROUND = 2.
	round := int32(2)
	_, _, _ = setAttr.Call(uintptr(hwnd), uintptr(33), uintptr(unsafe.Pointer(&round)), unsafe.Sizeof(round))
}

func preferredUIFontFamily() string {
	// Prefer Win11 Segoe UI Variable, then Segoe UI; fall back to YaHei for older
	// systems / missing fonts. Font creation errors are handled defensively.
	for _, name := range []string{"Segoe UI Variable", "Segoe UI", "Microsoft YaHei UI"} {
		f, err := walk.NewFont(name, 9, 0)
		if err == nil && f != nil {
			f.Dispose()
			return name
		}
	}
	return "Microsoft YaHei UI"
}

const (
	modeRef     = "ref2v"
	modeFL      = "fl2va"
	modeImg     = "image"
	modeUpscale = "upscale"
	modeQueue   = "queue"
)

var workflowModes = []string{modeImg, modeRef, modeFL, modeUpscale, modeQueue}

var initialWindowSize = walk.Size{Width: 1830, Height: 1360}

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
		fmt.Printf("Tela-EasyUI %s\n", appVersion)
		return
	}

	cfgPath := configFilePath()
	cfg := loadConfig(cfgPath)
	appLang = normalizeLang(cfg.Settings.Language)

	a := &App{cfg: cfg, cfgPath: cfgPath, logCh: make(chan logEvent, 4096)}
	a.guiTest = os.Getenv("TELA_H3_GUITEST") == "1"

	// Initialize queue service (Phase 5).
	queueSvc, err := a.initQueueService()
	if err != nil {
		walk.MsgBox(nil, L("队列初始化失败", "Queue init failed"), err.Error(), walk.MsgBoxOK|walk.MsgBoxIconError)
		return
	}
	a.queueSvc = queueSvc

	if err := a.buildUI(); err != nil {
		walk.MsgBox(nil, L("启动失败", "Startup failed"), err.Error(), walk.MsgBoxOK|walk.MsgBoxIconError)
		return
	}
	applyAppIcon(a.mw)
	// Set the opening size after all controls and layouts are built, so the
	// initial layout pass cannot replace it with an earlier preferred size.
	_ = a.mw.SetSize(initialWindowSize)
	applyWin11WindowStyle(a.mw)
	a.startLogPump()
	a.mw.Show()
	maxMainWindow(a.mw)
	applyWin11WindowStyle(a.mw)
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
	_ = mw.SetTitle("Tela Easy UI")
	_ = mw.SetMinMaxSize(walk.Size{Width: 1120, Height: 760}, walk.Size{})

	uiFont := preferredUIFontFamily()
	if f, err := walk.NewFont(uiFont, 9, 0); err == nil {
		mw.SetFont(f)
		mw.AddDisposable(f)
	}
	if f, err := walk.NewFont(uiFont, 8, 0); err == nil {
		a.fontSmall = f
		mw.AddDisposable(f)
	}
	if f, err := walk.NewFont(uiFont, 9, 0); err == nil {
		a.navFont = f
		mw.AddDisposable(f)
	}
	if f, err := walk.NewFont(uiFont, 9, walk.FontBold); err == nil {
		a.navActiveFont = f
		mw.AddDisposable(f)
	}
	if brush, err := walk.NewSolidColorBrush(walk.RGB(43, 45, 49)); err == nil {
		mw.SetBackground(brush)
		mw.AddDisposable(brush)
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
	title := newDarkText(titleRow, "Tela Easy UI")
	title.SetTextColor(walk.RGB(232, 237, 245))
	if tf, err := walk.NewFont(uiFont, 13, walk.FontBold); err == nil {
		title.SetFont(tf)
		mw.AddDisposable(tf)
	}
	_, _ = walk.NewHSpacer(titleRow)
	settingsBtn := newButton(titleRow, L("设置…", "Settings…"), 84)
	doctorBtn := newButton(titleRow, L("环境检查", "Check environment"), 104)
	downloadBtn := newButton(titleRow, L("下载缺失模型", "Download models"), 128)
	helpBtn := newButton(titleRow, L("帮助", "Help"), 62)
	openDirBtn := newButton(titleRow, L("打开输出目录", "Open output folder"), 122)
	settingsBtn.Clicked().Attach(func() { a.showSettingsDialog(false) })
	doctorBtn.Clicked().Attach(func() { a.showSettingsDialog(true) })
	downloadBtn.Clicked().Attach(func() { a.showDownloadDialog(a.mw, a.cfg.Settings, nil) })
	helpBtn.Clicked().Attach(func() { a.showHelpDialog(a.mw) })
	openDirBtn.Clicked().Attach(func() { a.openOutputDir() })

	// Primary workflow navigation uses standard Walk buttons; the content pages
	// below switch visibility so the separate asset tabs remain inside each page.
	navRow, _ := newRow(mw)
	navRow.SetMinMaxSize(walk.Size{Height: 40}, walk.Size{Height: 40})
	for _, item := range []struct{ mode, zh, en string }{
		{modeImg, "生成图片", "Image generation"},
		{modeRef, "参考视频", "Reference video"},
		{modeFL, "首尾帧视频", "First/last frame"},
		{modeUpscale, "视频超分", "Video upscaling"},
		{modeQueue, "任务队列", "Task queue"},
	} {
		it := item
		btn := newButton(navRow, L(it.zh, it.en), 176)
		_ = btn.SetMinMaxSize(walk.Size{Width: 176, Height: 36}, walk.Size{Width: 176, Height: 36})
		a.workflowButtons = append(a.workflowButtons, btn)
		btn.Clicked().Attach(func() { a.switchMode(it.mode) })
	}
	_, _ = walk.NewHSpacer(navRow)

	pathRow, _ := newRow(head)
	a.headerLabel = newDarkText(pathRow, "")
	a.headerLabel.SetTextColor(walk.RGB(192, 202, 216))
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

	a.pageHost, err = walk.NewComposite(left)
	if err != nil {
		return err
	}
	pageLay := walk.NewVBoxLayout()
	pageLay.SetMargins(walk.Margins{})
	pageLay.SetSpacing(0)
	_ = a.pageHost.SetLayout(pageLay)
	_ = leftLay.SetStretchFactor(a.pageHost, 1)
	a.activeMode = modeImg
	a.img = newImgPanel(a, a.pageHost)
	a.ref = newRefPanel(a, a.pageHost)
	a.fl = newFLPanel(a, a.pageHost)
	a.upscale = newUpscalePanel(a, a.pageHost)
	a.queuePage = newQueuePage(a, a.pageHost)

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
	setBox, _ := a.newAccentGroup(right, L("任务设置", "Task settings"), "")

	rowOut, _ := newRow(setBox)
	a.queueHiddenRows = append(a.queueHiddenRows, rowOut)
	newFixedDarkText(rowOut, L("输出目录", "Output folder"), 74)
	a.outDirEdit, _ = walk.NewLineEdit(rowOut)
	applyDarkInput(mw, a.outDirEdit)
	_ = a.outDirEdit.SetMinMaxSize(walk.Size{Width: 140}, walk.Size{})
	outBrowse := newButton(rowOut, L("浏览…", "Browse…"), 58)
	outBrowse.Clicked().Attach(func() { a.browseDirInto(a.outDirEdit) })
	_, _ = walk.NewHSpacer(rowOut)

	rowName, _ := newRow(setBox)
	a.oneshotRows = append(a.oneshotRows, rowName)
	newFixedDarkText(rowName, L("文件名前缀", "File prefix"), 74)
	a.prefixEdit, _ = walk.NewLineEdit(rowName)
	applyDarkInput(mw, a.prefixEdit)
	_ = a.prefixEdit.SetMinMaxSize(walk.Size{Width: 120}, walk.Size{Width: 260})
	nameHint := newDarkText(rowName, L("自动编号：前缀_0001", "Auto number: prefix_0001"))
	_ = nameHint.SetEllipsisMode(walk.EllipsisEnd)
	_, _ = walk.NewHSpacer(rowName)

	rowMain, _ := newRow(setBox)
	a.h3Only = append(a.h3Only, rowMain)
	newFixedDarkText(rowMain, L("分辨率", "Resolution"), 54)
	a.sizeCombo = newEditableCombo(rowMain, sizePresetLabels("auto"), 240)
	newFixedDarkText(rowMain, L("种子", "Seed"), 34)
	a.seedEdit, _ = walk.NewNumberEdit(rowMain)
	applyDarkInput(mw, a.seedEdit)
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
	a.h3Only = append(a.h3Only, rowShape)
	newFixedDarkText(rowShape, L("方向", "Orientation"), 54)
	a.orientCombo, _ = walk.NewComboBox(rowShape)
	_ = a.orientCombo.SetModel(orientationLabels())
	_ = a.orientCombo.SetMinMaxSize(walk.Size{Width: 170}, walk.Size{Width: 170})
	_ = a.orientCombo.SetToolTipText(L("横屏 / 竖屏 / 方形：会同步切换分辨率列表的形状（同一档像素量）。",
		"Landscape / portrait / square: also switches the resolution list to that shape (same pixel-budget tiers)."))
	newFixedDarkText(rowShape, L("显存限制", "VRAM limit"), 62)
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
	a.h3Only = append(a.h3Only, rowLen)
	a.imageHiddenRows = append(a.imageHiddenRows, rowLen)
	newFixedDarkText(rowLen, L("时长(秒)", "Seconds"), 54)
	a.durEdit, _ = walk.NewLineEdit(rowLen)
	applyDarkInput(mw, a.durEdit)
	_ = a.durEdit.SetMinMaxSize(walk.Size{Width: 72}, walk.Size{Width: 72})
	_ = a.durEdit.SetToolTipText(L("手动输入秒数（默认 5 秒）；最长 "+strconv.Itoa(maxSecondsH3)+" 秒。修改秒数或关键帧会自动换算另一项。",
		"Type seconds manually (default 5s); maximum "+strconv.Itoa(maxSecondsH3)+" s. Editing seconds or frames recalculates the other."))
	a.durChk, _ = walk.NewCheckBox(rowLen)
	_ = a.durChk.SetMinMaxSize(walk.Size{Width: 20}, walk.Size{Width: 20})
	newDarkText(rowLen, L("按关键帧", "By keyframes"))
	newFixedDarkText(rowLen, L("关键帧", "Keyframes"), 48)
	a.framesEdit, _ = walk.NewLineEdit(rowLen)
	applyDarkInput(mw, a.framesEdit)
	_ = a.framesEdit.SetMinMaxSize(walk.Size{Width: 76}, walk.Size{Width: 76})
	_ = a.framesEdit.SetToolTipText(L("手动输入关键帧数（首尾/视频帧数）。修改秒数或关键帧会自动换算另一项。",
		"Type keyframe count manually. Editing seconds or frames recalculates the other."))
	a.lengthNote = newDarkText(rowLen, "")
	_ = a.lengthNote.SetMinMaxSize(walk.Size{Width: 78}, walk.Size{})
	_, _ = walk.NewHSpacer(rowLen)

	rowExtra, _ := newRow(setBox)
	a.h3Only = append(a.h3Only, rowExtra)
	a.imageHiddenRows = append(a.imageHiddenRows, rowExtra)
	a.audioChk, _ = walk.NewCheckBox(rowExtra)
	_ = a.audioChk.SetMinMaxSize(walk.Size{Width: 20}, walk.Size{Width: 20})
	newDarkText(rowExtra, L("音频", "Audio"))
	a.audioModeCombo, _ = walk.NewComboBox(rowExtra)
	_ = a.audioModeCombo.SetModel(audioModeLabels())
	_ = a.audioModeCombo.SetMinMaxSize(walk.Size{Width: 150}, walk.Size{Width: 150})
	_ = a.audioModeCombo.SetToolTipText(L("无音频：--audio none；合成语音：--audio generate；音色参考：音频文件作为 --ref 音色 + --audio generate；音轨配音：音频文件作为 --audio <path> 输出音轨（不占 <Audio K> 标签）",
		"None: --audio none; Generate: --audio generate; Voice ref: audio files as --ref timbre + --audio generate; Track: audio file as --audio <path> output track (no <Audio K> tag)"))
	_, _ = walk.NewHSpacer(rowExtra)

	// --- run --------------------------------------------------------------
	runBox, _ := a.newAccentGroup(right, L("任务与输出", "Task and output"), "")
	rowLora, _ := newRow(runBox)
	a.h3Only = append(a.h3Only, rowLora)
	a.oneshotRows = append(a.oneshotRows, rowLora)
	a.upscaleHiddenRows = append(a.upscaleHiddenRows, rowLora)
	newFixedDarkText(rowLora, L("加速 LoRA", "Acceleration LoRA"), 84)
	a.loraCombo, _ = walk.NewComboBox(rowLora)
	_ = a.loraCombo.SetMinMaxSize(walk.Size{Width: 236}, walk.Size{Width: 236})
	a.loraCombo.CurrentIndexChanged().Attach(func() { a.onLoraChanged() })
	_, _ = walk.NewHSpacer(rowLora)

	loraHintRow, _ := newRow(runBox)
	a.h3Only = append(a.h3Only, loraHintRow)
	a.oneshotRows = append(a.oneshotRows, loraHintRow)
	a.upscaleHiddenRows = append(a.upscaleHiddenRows, loraHintRow)
	a.loraHint = newDarkText(loraHintRow, "")
	if a.fontSmall != nil {
		a.loraHint.SetFont(a.fontSmall)
	}
	_ = a.loraHint.SetEllipsisMode(walk.EllipsisEnd)
	_, _ = walk.NewHSpacer(loraHintRow)

	rowBtn, _ := newRow(runBox)
	a.runBtn = newButton(rowBtn, L("开始生成", "Start generation"), 146)
	_ = a.runBtn.SetMinMaxSize(walk.Size{Width: 146, Height: 40}, walk.Size{Width: 146})
	if bf, err := walk.NewFont(uiFont, 10, walk.FontBold); err == nil {
		a.runBtn.SetFont(bf)
		mw.AddDisposable(bf)
	}
	a.stopBtn = newButton(rowBtn, L("停止", "Stop"), 74)
	_ = a.stopBtn.SetMinMaxSize(walk.Size{Width: 74, Height: 34}, walk.Size{Width: 74})
	a.viewCmdBtn = newButton(rowBtn, L("查看命令…", "View command…"), 112)
	_ = a.viewCmdBtn.SetMinMaxSize(walk.Size{Height: 34}, walk.Size{})
	a.queueAddBtn = newButton(rowBtn, L("加入队列", "Add to queue"), 96)
	_ = a.queueAddBtn.SetMinMaxSize(walk.Size{Width: 96, Height: 34}, walk.Size{Width: 96})
	_ = a.queueAddBtn.SetToolTipText(L("把当前功能页的任务加入队列（输出自动编号预留）。队列执行：serve 能跑的任务复用会话，跑不了的自动走 oneshot。",
		"Add the current page's task to the queue (output number reserved). Queue execution: serve-capable tasks reuse the session; the rest fall back to one-shot."))
	a.updateTaskBtn = newButton(rowBtn, L("更新任务", "Update task"), 96)
	_ = a.updateTaskBtn.SetMinMaxSize(walk.Size{Width: 96, Height: 34}, walk.Size{Width: 96})
	_ = a.updateTaskBtn.SetToolTipText(L("把当前页面的参数写回选中的待处理任务；输出编号保持不变。",
		"Write the current page settings back to the selected pending task; keep its output number."))
	a.cancelUpdateTaskBtn = newButton(rowBtn, L("取消更新", "Cancel update"), 96)
	_ = a.cancelUpdateTaskBtn.SetMinMaxSize(walk.Size{Width: 96, Height: 34}, walk.Size{Width: 96})
	_, _ = walk.NewHSpacer(rowBtn)
	a.runBtn.Clicked().Attach(func() { a.startRender() })
	a.stopBtn.Clicked().Attach(func() { a.stopRun() })
	a.viewCmdBtn.Clicked().Attach(func() { a.previewCommand() })
	a.queueAddBtn.Clicked().Attach(func() { a.addCurrentToQueue() })
	a.updateTaskBtn.Clicked().Attach(func() { a.updateCurrentQueueTask() })
	a.cancelUpdateTaskBtn.Clicked().Attach(func() { a.cancelEditTask() })

	queueRow, _ := newRow(runBox)
	a.queueStartBtn = newButton(queueRow, L("\u5f00\u59cb\u961f\u5217", "Start queue"), 96)
	a.queuePauseBtn = newButton(queueRow, L("\u6682\u505c\u961f\u5217", "Pause queue"), 88)
	a.queueRefreshBtn = newButton(queueRow, L("\u5237\u65b0", "Refresh"), 72)
	newFixedDarkText(queueRow, L("\u56de\u6536", "Recycle"), 40)
	a.queueRecycleBox, _ = walk.NewComboBox(queueRow)
	labels := make([]string, len(recycleOptions))
	for i, n := range recycleOptions {
		labels[i] = recycleLabel(n)
	}
	_ = a.queueRecycleBox.SetModel(labels)
	_ = a.queueRecycleBox.SetMinMaxSize(walk.Size{Width: 120}, walk.Size{Width: 120})
	a.queueRecycleBox.CurrentIndexChanged().Attach(func() { a.onQueueRecycleChanged() })
	_, _ = walk.NewHSpacer(queueRow)
	a.queueStartBtn.Clicked().Attach(func() {
		if a.queuePage != nil {
			a.queuePage.onStartQueue()
		}
	})
	a.queuePauseBtn.Clicked().Attach(func() {
		if a.queuePage != nil {
			a.queuePage.onPauseQueue()
		}
	})
	a.queueRefreshBtn.Clicked().Attach(func() {
		if a.queuePage != nil {
			a.queuePage.refresh()
		}
	})
	a.queueOnlyRows = append(a.queueOnlyRows, queueRow)

	taskSummaryRow, _ := newRow(runBox)
	a.queueOnlyRows = append(a.queueOnlyRows, taskSummaryRow)
	newFixedDarkText(taskSummaryRow, L("\u5f53\u524d\u4efb\u52a1", "Current task"), 74)
	_, _ = walk.NewHSpacer(taskSummaryRow)
	a.taskSummary, _ = walk.NewTextEdit(runBox)
	applyDarkInput(mw, a.taskSummary)
	_ = a.taskSummary.SetReadOnly(true)
	_ = a.taskSummary.SetMinMaxSize(walk.Size{Height: 72}, walk.Size{})
	_ = a.taskSummary.SetText(L("\u672a\u9009\u62e9\u961f\u5217\u4efb\u52a1\u3002", "No queue task selected."))
	a.queueOnlyRows = append(a.queueOnlyRows, a.taskSummary)

	progRow, _ := newRow(runBox)
	a.prog, _ = walk.NewProgressBar(progRow)
	a.prog.SetRange(0, 100)
	a.prog.SetValue(0)
	_ = a.prog.SetMinMaxSize(walk.Size{Height: 16}, walk.Size{})
	_, _ = walk.NewHSpacer(progRow)

	stageRow, _ := newRow(runBox)
	a.stageLabel = newDarkText(stageRow, L("空闲：填好参数后点“开始生成”", "Idle: fill in the settings, then click Start render"))
	_ = a.stageLabel.SetEllipsisMode(walk.EllipsisEnd)
	_, _ = walk.NewHSpacer(stageRow)

	// --- log --------------------------------------------------------------
	logBox, logLayout := a.newAccentGroup(right, L("执行日志", "Log"), "")
	_ = logBox.SetMinMaxSize(walk.Size{Height: 150}, walk.Size{})
	_ = rightLay.SetStretchFactor(logBox, 1)
	logHead, _ := newRow(logBox)
	logHint := newDarkText(logHead, L("tela 输出实时显示（已去除颜色代码）", "Live tela output (ANSI colors stripped)"))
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

	a.durEdit.TextChanged().Attach(func() {
		if a.syncingUI {
			return
		}
		a.syncFramesFromDuration()
	})
	a.framesEdit.TextChanged().Attach(func() {
		if a.syncingUI {
			return
		}
		a.syncDurationFromFrames()
	})
	a.durChk.CheckedChanged().Attach(func() {
		if a.syncingUI {
			return
		}
		a.applyLengthMode()
	})
	a.switchMode(a.cfg.UI.Mode)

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
		a.shutdownQueue()
		a.collectUI()
		_ = saveConfig(a.cfgPath, a.cfg)
	})

	// --- restore persisted state -----------------------------------------
	a.ref.Apply(a.cfg.UI.Ref)
	a.fl.Apply(a.cfg.UI.FL)
	if a.img != nil {
		a.img.Apply(a.cfg.UI.Img)
		a.upscale.Apply(a.cfg.UI.Upscale)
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
	if a.audioModeCombo != nil {
		_ = a.audioModeCombo.SetCurrentIndex(audioModeComboIndex(a.cfg.UI.AudioMode))
	}
	// Checkbox enables/disables the mode combo.
	a.audioChk.CheckedChanged().Attach(func() {
		if a.audioModeCombo != nil {
			a.audioModeCombo.SetEnabled(a.audioChk.Checked())
		}
	})

	a.syncingUI = true
	_ = a.durEdit.SetText(localizeSecondsText(a.cfg.UI.Seconds))
	a.durChk.SetChecked(a.cfg.UI.ByFrames)
	_ = a.framesEdit.SetText(a.cfg.UI.Frames)
	a.syncingUI = false
	a.applyModeControls()
	a.rebuildLoraCombo()

	a.refreshHeader()
	a.refreshOutputPreview()
	a.refreshRunHint()
	a.setRunButtons(false)

	// Dev hook for layout checks: TELA_H3_TEST_TAB=1 opens 首尾帧, =2 opens 生成图片.
	if s := os.Getenv("TELA_H3_TEST_TAB"); s != "" {
		if idx, err := strconv.Atoi(s); err == nil && idx >= 0 && idx < len(workflowModes) {
			a.switchMode(workflowModes[idx])
		}
	}
	if s := os.Getenv("TELA_H3_TEST_MEDIA"); s != "" {
		if idx, err := strconv.Atoi(s); err == nil {
			if a.ref != nil {
				a.ref.setActiveTab(idx)
			}
			if a.fl != nil {
				a.fl.setActiveTab(idx)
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
	isVideo := a.mode() != modeImg && a.mode() != modeQueue
	byFrames := a.durChk.Checked()
	// Both fields stay editable for video modes; the checkbox picks which one is
	// the "source of truth" when syncing (duration -> keyframes by default).
	a.durEdit.SetEnabled(isVideo)
	a.framesEdit.SetEnabled(isVideo)
	if byFrames {
		a.syncDurationFromFrames()
	} else {
		a.syncFramesFromDuration()
	}
}

func (a *App) syncFramesFromDuration() {
	sec, err := parseSecondsText(a.durEdit.Text())
	if err != nil {
		_ = a.lengthNote.SetText(L("时长无效", "Invalid length"))
		return
	}
	n, real := framesForSeconds(sec)
	a.syncingUI = true
	_ = a.framesEdit.SetText(strconv.Itoa(n))
	a.syncingUI = false
	_ = a.lengthNote.SetText(L(fmt.Sprintf("实际 %.1f 秒", real), fmt.Sprintf("actual %.1fs", real)))
}

func (a *App) syncDurationFromFrames() {
	n, err := strconv.Atoi(strings.TrimSpace(a.framesEdit.Text()))
	if err != nil || n < 5 {
		_ = a.lengthNote.SetText(L("帧数无效", "Invalid frames"))
		return
	}
	sec := secondsForFrames(n)
	a.syncingUI = true
	_ = a.durEdit.SetText(formatSeconds(sec))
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
	u.Frames = a.framesEdit.Text()
	u.Seconds = a.durEdit.Text()
	u.ByFrames = a.durChk.Checked()
	u.Seed = int(a.seedEdit.Value())
	u.Audio = a.audioChk.Checked()
	u.AudioMode = audioModeAtIndex(a.audioModeCombo.CurrentIndex())
	u.Mode = a.mode()
	a.cfg.UI = mergeUI(u)
	a.cfg.UI.Upscale = a.upscale.State()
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
	case modeQueue:
		a.setStatus(L("任务队列 · 填好参数后点“加入队列”，再点“开始队列”", "Task queue · fill in settings, click Add to queue, then Start queue"))
	case modeFL:
		a.setStatus(L("首尾帧 · FL2V / T2V — 首尾帧都可留空，留空即文生视频",
			"First/last frame · FL2V / T2V — both frames optional; leave both empty for text-to-video"))
	case modeImg:
		a.setStatus(L("生成图片 · T2I — 输出单张 PNG；可加参考图，用 <Picture 1> 指代",
			"Image · T2I — writes a single PNG; add references and refer to them as <Picture 1>"))
	case modeUpscale:
		a.setStatus(L("视频超分 · 选择模型倍率并导入原视频后开始生成；帧率固定为 24 fps",
			"Video upscaling · choose a model and scale, add a source video, then start; output is fixed at 24 fps"))
	default:
		a.setStatus(L("参考模型 · Ref2V — 填好参考素材和六段式提示词后点“开始生成”",
			"Reference · Ref2V — add references and a six-section prompt, then click Start render"))
	}
}

func seedModeLabels() []string {
	return []string{L("随机", "Random"), L("固定", "Fixed")}
}

var audioModeValues = []string{"none", "generate", "voiceRef", "track"}

func audioModeLabels() []string {
	return []string{
		L("无音频", "None"),
		L("合成语音", "Generate"),
		L("音色参考", "Voice ref"),
		L("音轨配音", "Track dub"),
	}
}

func audioModeAtIndex(idx int) string {
	if idx >= 0 && idx < len(audioModeValues) {
		return audioModeValues[idx]
	}
	return "generate"
}

func audioModeComboIndex(mode string) int {
	for i, v := range audioModeValues {
		if v == mode {
			return i
		}
	}
	return 1 // default generate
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
	for _, mode := range workflowModes {
		if a.activeMode == mode {
			return mode
		}
	}
	return modeImg
}

func (a *App) switchMode(mode string) {
	valid := false
	for _, candidate := range workflowModes {
		if mode == candidate {
			valid = true
			break
		}
	}
	if !valid {
		mode = modeImg
	}
	a.activeMode = mode
	for i, page := range a.workflowPages {
		if i < len(workflowModes) {
			page.SetVisible(workflowModes[i] == mode)
		}
	}
	labels := []string{
		L("生成图片", "Image generation"),
		L("参考视频", "Reference video"),
		L("首尾帧视频", "First/last frame"),
		L("视频超分", "Video upscaling"),
		L("任务队列", "Task queue"),
	}
	for i, btn := range a.workflowButtons {
		if i < len(labels) {
			prefix := "   "
			if workflowModes[i] == mode {
				prefix = "✓ "
				if a.navActiveFont != nil {
					btn.SetFont(a.navActiveFont)
				}
			} else if a.navFont != nil {
				btn.SetFont(a.navFont)
			}
			_ = btn.SetText(prefix + labels[i])
		}
	}
	if a.runBtn != nil {
		switch mode {
		case modeUpscale:
			_ = a.runBtn.SetText(L("开始超分", "Start upscaling"))
		default:
			_ = a.runBtn.SetText(L("开始生成", "Start generation"))
		}
	}
	if a.loraCombo != nil {
		a.rebuildLoraCombo()
	}
	if a.pageHost != nil {
		a.applyModeControls()
		a.refreshOutputPreview()
		a.refreshRunHint()
	}
	if mode == modeQueue && a.queuePage != nil {
		a.queuePage.refresh()
	}
}

// applyModeControls disables the video-only controls on the image tab: a still
// is a single frame with no audio track.
func (a *App) applyModeControls() {
	isImage := a.mode() == modeImg
	isUpscale := a.mode() == modeUpscale
	isQueue := a.mode() == modeQueue
	for _, w := range a.h3Only {
		w.SetVisible(!isUpscale && !isQueue)
	}
	for _, w := range a.imageHiddenRows {
		w.SetVisible(!isImage && !isUpscale && !isQueue)
	}
	for _, w := range a.oneshotRows {
		w.SetVisible(!isQueue)
	}
	for _, w := range a.upscaleHiddenRows {
		w.SetVisible(!isUpscale && !isQueue)
	}
	for _, w := range a.queueHiddenRows {
		w.SetVisible(!isQueue)
	}
	for _, w := range a.queueOnlyRows {
		w.SetVisible(isQueue)
	}
	a.durEdit.SetEnabled(!isImage && !isQueue)
	a.framesEdit.SetEnabled(!isImage && !isQueue)
	a.durChk.SetEnabled(!isImage && !isQueue)
	a.audioChk.SetEnabled(!isImage && !isQueue)
	if a.audioModeCombo != nil {
		a.audioModeCombo.SetEnabled(!isImage && !isQueue && a.audioChk.Checked())
	}
	if a.runBtn != nil {
		a.runBtn.SetVisible(!isQueue)
		a.runBtn.SetEnabled(!isQueue)
	}
	if a.stopBtn != nil {
		a.stopBtn.SetVisible(!isQueue)
		a.stopBtn.SetEnabled(!isQueue)
	}
	if a.viewCmdBtn != nil {
		a.viewCmdBtn.SetVisible(!isQueue)
	}
	if a.queueAddBtn != nil {
		// Hidden on the queue tab (where it was disabled and useless), while
		// workflow pages still use it to add the current task to the queue.
		a.queueAddBtn.SetVisible(!isQueue)
		a.queueAddBtn.SetEnabled(!isQueue)
	}
	editing := !isQueue && a.editingTaskID != ""
	if a.updateTaskBtn != nil {
		a.updateTaskBtn.SetVisible(editing)
		a.updateTaskBtn.SetEnabled(editing)
	}
	if a.cancelUpdateTaskBtn != nil {
		a.cancelUpdateTaskBtn.SetVisible(editing)
		a.cancelUpdateTaskBtn.SetEnabled(editing)
	}
	if isQueue {
		a.prog.SetValue(0)
		a.setStatus(L("队列模式：请在右侧使用开始/暂停/刷新", "Queue mode: use Start/Pause/Refresh on the right"))
		return
	}
	if isUpscale {
		a.refreshUpscaleSize()
		return
	}
	if isImage {
		_ = a.lengthNote.SetText(L("图片为单帧", "Single frame"))
		return
	}
	a.applyLengthMode()
}

func (a *App) promptSaveDir() string {
	return filepath.Join(a.cfg.Settings.WorkDir, "prompts", "saved")
}

func (a *App) savePromptText(te *walk.TextEdit) {
	dir := a.promptSaveDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		walkMsgErr(a, L("无法创建提示词目录", "Cannot create prompt folder"), err.Error())
		return
	}
	prefix := strings.TrimSpace(a.prefixEdit.Text())
	if prefix == "" {
		prefix = "prompt"
	}
	prefix = sanitizePrefix(prefix)
	if prefix == "h3" && strings.TrimSpace(a.prefixEdit.Text()) == "" {
		prefix = "prompt"
	}
	next := a.cfg.UI.PromptSaveNext
	if next < 1 {
		next = 1
	}
	suggested := fmt.Sprintf("%s%04d.txt", prefix, next)

	dlg := new(walk.FileDialog)
	dlg.Title = L("保存提示词", "Save prompt")
	dlg.Filter = L("文本文件 (*.txt)|*.txt|所有文件 (*.*)|*.*", "Text files (*.txt)|*.txt|All files (*.*)|*.*")
	dlg.InitialDirPath = dir
	dlg.FilePath = suggested

	ok, err := dlg.ShowSave(a.mw)
	if err != nil {
		walkMsgErr(a, L("无法打开保存对话框", "Cannot open save dialog"), err.Error())
		return
	}
	if !ok {
		return
	}
	path := dlg.FilePath
	if path == "" {
		return
	}
	if filepath.Ext(path) == "" {
		path += ".txt"
	}
	text := te.Text()
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		walkMsgErr(a, L("保存提示词失败", "Failed to save prompt"), err.Error())
		return
	}
	// Advance the counter when the suggested name was used.
	if strings.EqualFold(filepath.Base(path), suggested) {
		a.cfg.UI.PromptSaveNext = next + 1
	}
	a.collectUI()
	_ = saveConfig(a.cfgPath, a.cfg)
	a.setStatus(L("提示词已保存：", "Prompt saved: ") + path)
}

func (a *App) loadPromptText(te *walk.TextEdit) {
	dlg := new(walk.FileDialog)
	dlg.Title = L("载入提示词", "Load prompt")
	dlg.Filter = L("文本文件 (*.txt)|*.txt|所有文件 (*.*)|*.*", "Text files (*.txt)|*.txt|All files (*.*)|*.*")
	dir := a.promptSaveDir()
	if dirExists(dir) {
		dlg.InitialDirPath = dir
	} else {
		dlg.InitialDirPath = a.cfg.Settings.WorkDir
	}
	ok, err := dlg.ShowOpen(a.mw)
	if err != nil {
		walkMsgErr(a, L("无法打开文件对话框", "Cannot open file dialog"), err.Error())
		return
	}
	if !ok {
		return
	}
	b, err := os.ReadFile(dlg.FilePath)
	if err != nil {
		walkMsgErr(a, L("读取提示词失败", "Failed to read prompt"), err.Error())
		return
	}
	_ = te.SetText(string(b))
	a.setStatus(L("已载入提示词：", "Prompt loaded: ") + dlg.FilePath)
}

func (a *App) refreshOutputPreview() {
	// Output path preview row was removed from the UI.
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
	_ = a.prog.SetMarqueeMode(false)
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

func (a *App) setQueueProgress(statusText string) {
	if a.prog == nil || a.stageLabel == nil {
		return
	}
	_ = a.prog.SetMarqueeMode(true)
	_ = a.stageLabel.SetText(statusText)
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
	if a.mode() == modeUpscale && a.upscale != nil {
		for _, f := range files {
			if mediaKindFor(f) == "video" && fileExists(f) {
				a.upscale.input.SetPath(f)
				a.refreshUpscaleSize()
				a.setStatus(L("已载入原视频", "Source video loaded"))
				return
			}
		}
		a.setStatus(L("请拖入视频文件。", "Drop a video file."))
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

func (a *App) onQueueRecycleChanged() {
	if a.queueSvc == nil || a.queueRecycleBox == nil {
		return
	}
	i := a.queueRecycleBox.CurrentIndex()
	if i < 0 || i >= len(recycleOptions) {
		return
	}
	n := recycleOptions[i]
	if err := a.queueSvc.UpdateSettings(core.QueueSettings{
		RecycleAfterN:       n,
		AutoResumeOnStartup: a.queueSvc.State().Settings.AutoResumeOnStartup,
	}); err != nil {
		walkMsgErr(a, L("保存设置失败", "Save setting failed"), err.Error())
		return
	}
	a.syncQueueRecycleBox()
}

func (a *App) syncQueueRecycleBox() {
	if a.queueRecycleBox == nil || a.queueSvc == nil {
		return
	}
	n := a.queueSvc.State().Settings.RecycleAfterN
	for i, v := range recycleOptions {
		if v == n {
			_ = a.queueRecycleBox.SetCurrentIndex(i)
			return
		}
	}
	_ = a.queueRecycleBox.SetCurrentIndex(3)
}

func (a *App) updateQueueTaskSummary(t *core.TaskRecord) {
	if a.taskSummary == nil {
		return
	}
	if t == nil {
		_ = a.taskSummary.SetText(L("\u672a\u9009\u62e9\u961f\u5217\u4efb\u52a1\u3002", "No queue task selected."))
		return
	}
	title := t.Title
	if strings.TrimSpace(title) == "" {
		title = truncateRunes(t.Prompt, 60)
	}
	out := t.Output.Path
	msg := fmt.Sprintf("ID: %s\n%s: %s\n%s: %s\n%s: %s\n%s: %s",
		t.ID,
		L("\u72b6\u6001", "Status"), t.Status,
		L("\u6a21\u5f0f", "Mode"), t.Mode,
		L("\u6807\u9898", "Title"), title,
		L("\u8f93\u51fa", "Output"), out,
	)
	_ = a.taskSummary.SetText(msg)
}
