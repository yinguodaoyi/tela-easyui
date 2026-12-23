package main

import (
	"fmt"
	"os/exec"
	"regexp"
	"strconv"
	"strings"

	"github.com/lxn/walk"
	"telah3/internal/core"
)

const (
	relayVSRX2  = core.RelayVSRX2
	relayVSRX4  = core.RelayVSRX4
	relayVAEX2  = core.RelayVAEX2
	relayVAEX4  = core.RelayVAEX4
	seedVR2Int8 = core.SeedVR2Int8
	seedVR2VAE  = core.SeedVR2VAE
)

type UpscalePanel struct {
	page  *walk.Composite
	input *mediaTile
	mode  *walk.ComboBox
	size  *walk.Label
}

var upscaleModeValues = []string{"relayvsr-x2", "relayvsr-x4", "seedvr2-x2", "seedvr2-x4"}

func upscaleModeLabels() []string {
	return []string{
		L("提高分辨率（relayVSR）x2", "Upscale (RelayVSR) x2"),
		L("提高分辨率（relayVSR）x4", "Upscale (RelayVSR) x4"),
		L("高清重绘（seedVR2）x2", "Enhance (SeedVR2) x2"),
		L("高清重绘（seedVR2）x4", "Enhance (SeedVR2) x4"),
	}
}

func newUpscalePanel(a *App, parent walk.Container) *UpscalePanel {
	p := &UpscalePanel{}
	page := a.newWorkflowPage(parent, modeUpscale)
	p.page = page
	box, _ := a.newAccentGroup(page, L("原视频（点击卡片选择，或将视频拖入窗口；点击预览，右键清除）",
		"Source video (click to browse or drag a video into the window; click to preview, right-click to clear)"))
	tabsRow, _ := newRow(box)
	videoBtn := newButton(tabsRow, "✓ "+L("原视频", "Source video"), 120)
	videoBtn.SetEnabled(false)
	_, _ = walk.NewHSpacer(tabsRow)

	rowParent := newPage(box)
	row, rowLayout := newRow(rowParent)
	_ = row.SetMinMaxSize(walk.Size{Height: 300}, walk.Size{Height: 300})
	_, _ = walk.NewHSpacer(row)
	p.input = a.newMediaTile(row, L("原视频", "Source video"), "video")
	p.input.thumbHeight = 214
	_ = p.input.cw.SetMinMaxSize(walk.Size{Width: 480, Height: 280}, walk.Size{Width: 480, Height: 280})
	_, _ = walk.NewHSpacer(row)
	_ = rowLayout.SetStretchFactor(p.input.cw, 1)
	box2, _ := a.newAccentGroup(page, L("超分选项", "Upscaling"))
	modeRow, _ := newRow(box2)
	newFixedDarkText(modeRow, L("模型与倍率", "Model and scale"), 94)
	p.mode, _ = walk.NewComboBox(modeRow)
	_ = p.mode.SetModel(upscaleModeLabels())
	_ = p.mode.SetCurrentIndex(0)
	_ = p.mode.SetMinMaxSize(walk.Size{Width: 290}, walk.Size{Width: 340})
	_, _ = walk.NewHSpacer(modeRow)
	sizeRow, _ := newRow(box2)
	newFixedDarkText(sizeRow, L("生成分辨率", "Output resolution"), 94)
	p.size = newDarkText(sizeRow, L("选择原视频后计算", "Select a source video to calculate"))
	_ = p.size.SetToolTipText(L("按原视频宽高和所选倍率计算；输出帧率统一为 24 fps。", "Calculated from source dimensions and selected scale; output is fixed at 24 fps."))
	_, _ = walk.NewHSpacer(sizeRow)
	p.mode.CurrentIndexChanged().Attach(func() { a.refreshUpscaleSize() })
	return p
}

func (p *UpscalePanel) State() UpscaleState {
	if p == nil {
		return UpscaleState{Mode: "relayvsr-x2"}
	}
	idx := p.mode.CurrentIndex()
	if idx < 0 || idx >= len(upscaleModeValues) {
		idx = 0
	}
	return UpscaleState{Input: p.input.Path(), Mode: upscaleModeValues[idx]}
}

func (p *UpscalePanel) Apply(s UpscaleState) {
	if p == nil {
		return
	}
	setTiles([]*mediaTile{p.input}, []string{s.Input})
	idx := 0
	for i, v := range upscaleModeValues {
		if v == s.Mode {
			idx = i
			break
		}
	}
	_ = p.mode.SetCurrentIndex(idx)
}

func (a *App) refreshUpscaleSize() {
	if a.upscale == nil || a.upscale.size == nil {
		return
	}
	path := a.upscale.input.Path()
	if path == "" {
		_ = a.upscale.size.SetText(L("选择原视频后计算", "Select a source video to calculate"))
		return
	}
	_ = a.upscale.size.SetText(L("正在读取原视频…", "Reading source video…"))
	go func() {
		w, h, err := videoDimensions(path)
		a.mw.Synchronize(func() {
			if a.upscale == nil || a.upscale.input.Path() != path {
				return
			}
			if err != nil {
				_ = a.upscale.size.SetText(L("无法读取原视频分辨率", "Could not read source dimensions"))
				return
			}
			curScale := 2
			if i := a.upscale.mode.CurrentIndex(); i == 1 || i == 3 {
				curScale = 4
			}
			_ = a.upscale.size.SetText(fmt.Sprintf("%d × %d", w*curScale, h*curScale))
		})
	}()
}

var videoSizeRE = regexp.MustCompile(`(?i)(\d{2,5})x(\d{2,5})`)

// videoDimensions reads dimensions from ffmpeg's stream information. ffmpeg
// exits nonzero when no output is specified, but it still reports the input.
func videoDimensions(path string) (int, int, error) {
	ffmpeg := findFFmpeg()
	if ffmpeg == "" {
		return 0, 0, fmt.Errorf("ffmpeg not found")
	}
	probe := exec.Command(ffmpeg, "-hide_banner", "-i", path)
	probe.SysProcAttr = hiddenProcAttr()
	out, _ := probe.CombinedOutput()
	m := videoSizeRE.FindStringSubmatch(string(out))
	if len(m) != 3 {
		return 0, 0, fmt.Errorf("video dimensions not found")
	}
	w, _ := strconv.Atoi(m[1])
	h, _ := strconv.Atoi(m[2])
	if w <= 0 || h <= 0 {
		return 0, 0, fmt.Errorf("invalid video dimensions")
	}
	return w, h, nil
}

// findUpscalerModel follows the user's preferred order: the configured
// ComfyUI root first, then this portable bundle's own models folder.
func findUpscalerModel(s Settings, subdir, name string) string {
	return core.FindUpscalerModel(s, subdir, name)
}

func buildUpscalePlan(s Settings, in planInput) (*plan, error) {
	p, err := core.BuildUpscalePlan(s, core.UpscaleRequest{InputPath: in.videoPath, Mode: in.upscaleMode, Prefix: in.prefix, OutPath: in.outPath}, findFFmpeg())
	if err != nil {
		if strings.Contains(err.Error(), "model files are missing") {
			return nil, fmt.Errorf(L("超分模型缺失。请点“下载缺失模型”下载全部超分资源。", "Upscaler models are missing. Click Download models to fetch all upscaler assets."))
		}
		if strings.Contains(err.Error(), "ffmpeg is required") {
			return nil, fmt.Errorf(L("找不到 ffmpeg，无法将超分结果统一转换为 24 fps。", "ffmpeg is required to normalize the upscaled output to 24 fps."))
		}
		return nil, err
	}
	return p, nil
}
