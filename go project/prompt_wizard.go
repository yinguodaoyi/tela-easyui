package main

import (
	"fmt"
	"strings"

	"github.com/lxn/walk"
)

type promptWizardKind string

const (
	wizardRef promptWizardKind = "ref"
	wizardFL  promptWizardKind = "fl"
	wizardImg promptWizardKind = "img"
)

type wizardStep struct {
	title string
	desc  string
	hint  string
	page  *walk.Composite
}

type promptWizard struct {
	dlg    *walk.Dialog
	te     *walk.TextEdit
	kind   promptWizardKind
	steps  []*wizardStep
	cur    int
	host   walk.Container
	title  *walk.Label
	desc   *walk.Label
	hint   *walk.Label
	stepLb *walk.Label
	back   *walk.PushButton
	skip   *walk.PushButton
	next   *walk.PushButton
	gen    *walk.PushButton
	onSkip func(i int) // optional per-wizard hook
	onGen  func()
}

func (a *App) showPromptWizard(owner walk.Form, te *walk.TextEdit, kind promptWizardKind) {
	dlg, err := walk.NewDialog(owner)
	if err != nil {
		walkMsgErr(a, L("无法打开提示词向导", "Cannot open prompt wizard"), err.Error())
		return
	}
	dlg.SetTitle(L("提示词向导", "Prompt wizard"))
	applyDarkForm(dlg)
	_ = dlg.SetMinMaxSize(walk.Size{Width: 920, Height: 560}, walk.Size{Width: 0, Height: 0})

	root := walk.NewVBoxLayout()
	root.SetMargins(walk.Margins{HNear: 14, VNear: 12, HFar: 14, VFar: 12})
	root.SetSpacing(6)
	_ = dlg.SetLayout(root)

	w := &promptWizard{dlg: dlg, te: te, kind: kind}
	w.stepLb = newDarkText(dlg, "")
	w.title = newDarkText(dlg, "")
	if f, err := walk.NewFont(preferredUIFontFamily(), 11, walk.FontBold); err == nil {
		w.title.SetFont(f)
		dlg.AddDisposable(f)
	}
	w.desc = newDarkText(dlg, "")
	w.hint = newDarkText(dlg, "")
	w.hint.SetTextColor(walk.RGB(170, 176, 184))

	host, _ := walk.NewComposite(dlg)
	hostLay := walk.NewVBoxLayout()
	hostLay.SetMargins(walk.Margins{})
	hostLay.SetSpacing(0)
	_ = host.SetLayout(hostLay)

	w.host = host
	switch kind {
	case wizardImg:
		a.buildImgWizard(w, host)
	default:
		a.buildVideoWizard(w, host)
	}

	_ = root.SetStretchFactor(host, 1)

	btnRow, _ := newRow(dlg)
	cancelBtn := newButton(btnRow, L("取消", "Cancel"), 90)
	cancelBtn.Clicked().Attach(func() { dlg.Cancel() })
	_, _ = walk.NewHSpacer(btnRow)
	w.back = newButton(btnRow, L("上一步", "Back"), 90)
	w.skip = newButton(btnRow, L("跳过", "Skip"), 90)
	w.next = newButton(btnRow, L("下一步", "Next"), 90)
	w.gen = newButton(btnRow, L("生成提示词", "Generate"), 120)
	w.back.Clicked().Attach(func() { w.goTo(w.cur - 1) })
	w.skip.Clicked().Attach(func() {
		if w.onSkip != nil {
			w.onSkip(w.cur)
		}
		if w.cur < len(w.steps)-1 {
			w.goTo(w.cur + 1)
		}
	})
	w.next.Clicked().Attach(func() { w.goTo(w.cur + 1) })
	w.gen.Clicked().Attach(func() {
		if w.onGen != nil {
			w.onGen()
		}
	})

	w.goTo(0)
	_ = dlg.Run()
}

func (w *promptWizard) addStep(title, desc, hint string) *walk.Composite {
	page, _ := walk.NewComposite(w.host)
	lay := walk.NewVBoxLayout()
	lay.SetMargins(walk.Margins{HNear: 2, VNear: 4, HFar: 2, VFar: 2})
	lay.SetSpacing(8)
	_ = page.SetLayout(lay)
	w.steps = append(w.steps, &wizardStep{title: title, desc: desc, hint: hint, page: page})
	return page
}

func (w *promptWizard) goTo(i int) {
	if i < 0 || i >= len(w.steps) {
		return
	}
	w.cur = i
	for idx, s := range w.steps {
		s.page.SetVisible(idx == i)
	}
	s := w.steps[i]
	_ = w.stepLb.SetText(fmt.Sprintf(L("步骤 %d / %d", "Step %d / %d"), i+1, len(w.steps)))
	_ = w.title.SetText(s.title)
	_ = w.desc.SetText(s.desc)
	_ = w.hint.SetText(s.hint)
	w.back.SetEnabled(i > 0)
	last := i == len(w.steps)-1
	w.skip.SetVisible(!last)
	w.next.SetVisible(!last)
	w.gen.SetVisible(last)
}

func wizardLabelRow(parent walk.Container, label string, width int) (*walk.Composite, *walk.BoxLayout) {
	row, box := newRow(parent)
	newFixedDarkText(row, label, width)
	return row, box
}

func newWizardCombo(parent walk.Container, items []string, width int) *walk.ComboBox {
	cb, _ := walk.NewComboBox(parent)
	_ = cb.SetModel(items)
	_ = cb.SetMinMaxSize(walk.Size{Width: width}, walk.Size{Width: width})
	if len(items) > 0 {
		_ = cb.SetCurrentIndex(0)
	}
	return cb
}

// newWizardEditableCombo creates an editable combo box (presets + free text).
// walk.NewComboBox is editable by default in this codebase usage; this is a
// named alias to make call sites explicit.
func newWizardEditableCombo(parent walk.Container, items []string, width int) *walk.ComboBox {
	cb, _ := walk.NewComboBox(parent)
	_ = cb.SetModel(items)
	_ = cb.SetMinMaxSize(walk.Size{Width: width}, walk.Size{Width: width})
	if len(items) > 0 {
		_ = cb.SetCurrentIndex(0)
	}
	return cb
}

func newWizardLine(parent walk.Container, width int) *walk.LineEdit {
	le, _ := walk.NewLineEdit(parent)
	applyDarkInput(parent.Form(), le)
	if width > 0 {
		_ = le.SetMinMaxSize(walk.Size{Width: width}, walk.Size{Width: width})
	}
	return le
}

func wizardComboText(cb *walk.ComboBox) string {
	if cb == nil {
		return ""
	}
	return strings.TrimSpace(cb.Text())
}
func wizardLineText(le *walk.LineEdit) string {
	if le == nil {
		return ""
	}
	return strings.TrimSpace(le.Text())
}
func wizardTextEditText(te *walk.TextEdit) string {
	if te == nil {
		return ""
	}
	return strings.TrimSpace(te.Text())
}
func pickOr(v, fallback string) string {
	v = strings.TrimSpace(v)
	if v == "" {
		return fallback
	}
	return v
}
func joinParts(parts []string, sep string) string {
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" && p != "none" && p != "N/A (none)" && p != "无 / none" {
			out = append(out, p)
		}
	}
	return strings.Join(out, sep)
}

func wizardConfirmReplace(te *walk.TextEdit) bool {
	if strings.TrimSpace(te.Text()) == "" {
		return true
	}
	return walk.MsgBox(te.Form(), L("生成提示词", "Generate prompt"), L("当前提示词不为空，要用向导生成的内容替换吗？", "The prompt is not empty. Replace it with the generated prompt?"), walk.MsgBoxYesNo|walk.MsgBoxIconQuestion) == walk.DlgCmdYes
}

func wizardRefOptions() []string {
	return []string{"none", "<Picture 1>", "<Picture 2>", "<Picture 3>", "<Picture 4>", "<Picture 5>"}
}
func wizardAudioOptions() []string {
	return []string{"none", "<Audio 1>", "<Audio 2>", "<Audio 3>", "<Audio 4>", "<Audio 5>"}
}
func wizardVoiceUseOptions() []string {
	return []string{L("音色参考", "timbre reference"), L("配音语音", "dubbing voice"), L("节奏/语气参考", "rhythm & tone reference")}
}

func (a *App) buildImgWizard(w *promptWizard, host walk.Container) {
	p1 := w.addStep(L("第 1 步：主体与构图", "Step 1: Subject & Composition"),
		L("定义主体、景别、机位、镜头与构图。", "Define subject, shot size, angle, lens and composition."),
		L("图片模式不需要动作链/对白；重点是主体、构图、光线、风格。", "Image mode does not need action chain/dialogue; focus on subject, composition, lighting, style."))
	subject := newWizardLine(p1, 0)
	subject.SetText(L("主体清晰，身份特征明确（可写：来自 <Picture 1> 的人物/物体）", "A clear subject with defined identity (optionally: the person/object from <Picture 1>)"))
	r1, _ := wizardLabelRow(p1, L("主体", "Subject"), 84)
	_ = subject
	_, _ = walk.NewHSpacer(r1)
	shotSize := newWizardCombo(p1, []string{"close-up", "close shot", "medium close-up", "medium shot", "medium long shot", "full shot", "long shot", "extreme long shot"}, 128)
	_ = shotSize.SetCurrentIndex(3)
	angle := newWizardCombo(p1, []string{"eye-level", "high angle", "low angle", "bird's-eye/top-down", "low camera height", "side view", "back view", "three-quarter view"}, 138)
	lens := newWizardCombo(p1, []string{"24mm wide", "35mm documentary", "50mm standard", "85mm portrait", "telephoto compression", "macro", "anamorphic feel"}, 140)
	_ = lens.SetCurrentIndex(2)
	r2, _ := wizardLabelRow(p1, L("构图", "Camera"), 84)
	newFixedDarkText(r2, L("景别", "Size"), 34)
	_ = shotSize
	newFixedDarkText(r2, L("机位", "Angle"), 34)
	_ = angle
	newFixedDarkText(r2, L("镜头", "Lens"), 34)
	_ = lens
	_, _ = walk.NewHSpacer(r2)
	comp := newWizardLine(p1, 0)
	comp.SetText(L("主体位于画面中央略偏，背景简洁，有层次", "subject centered with slight offset, clean layered background"))
	r2b, _ := wizardLabelRow(p1, L("构图补充", "Comp+"), 84)
	_ = comp
	_, _ = walk.NewHSpacer(r2b)

	p2 := w.addStep(L("第 2 步：灯光与风格", "Step 2: Lighting & Style"),
		L("选择灯光参数与画面风格，最后生成提示词。", "Choose lighting and style, then generate the prompt."),
		L("可在补充细节里写材质、背景、色彩倾向、不要出现的元素。", "Use extra details for materials, background, color tendency, and things to avoid."))
	lightType := newWizardCombo(p2, []string{"natural daylight", "window light", "softbox", "hard direct light", "practical lamp", "neon light", "candlelight", "moonlight", "volumetric light", "screen light"}, 126)
	lightDir := newWizardCombo(p2, []string{"front light", "front-side 45°", "side light", "side backlight", "rim/backlight", "top light", "underlight", "two-side lighting"}, 126)
	_ = lightDir.SetCurrentIndex(1)
	colorTemp := newWizardCombo(p2, []string{"2700K candle warm", "3200K tungsten warm", "4000K neutral warm", "5000K natural white", "5600K daylight", "6500K cool white", "7000K+ overcast cool"}, 146)
	_ = colorTemp.SetCurrentIndex(4)
	lightQuality := newWizardCombo(p2, []string{"soft diffused", "hard high-contrast", "low-contrast", "cinematic soft light", "volumetric haze"}, 146)
	r3, _ := wizardLabelRow(p2, L("灯光", "Lighting"), 84)
	newFixedDarkText(r3, L("类型", "Type"), 34)
	_ = lightType
	newFixedDarkText(r3, L("方向", "Dir"), 28)
	_ = lightDir
	newFixedDarkText(r3, L("色温", "Temp"), 34)
	_ = colorTemp
	newFixedDarkText(r3, L("质感", "Quality"), 42)
	_ = lightQuality
	_, _ = walk.NewHSpacer(r3)
	style := newWizardLine(p2, 0)
	style.SetText(L("写实摄影质感，自然色彩，丰富细节，电影感，避免文字和水印", "photorealistic, natural colors, rich detail, cinematic, no text, no watermark"))
	r4, _ := wizardLabelRow(p2, L("风格", "Style"), 84)
	_ = style
	_, _ = walk.NewHSpacer(r4)
	extra := newMultiText(p2, 100)
	_, _ = wizardLabelRow(p2, L("补充细节", "Extra"), 84)
	p2.Layout().(*walk.BoxLayout).SetStretchFactor(extra, 1)

	w.onGen = func() {
		if !wizardConfirmReplace(w.te) {
			return
		}
		sub := pickOr(wizardLineText(subject), "a clear subject")
		camera := joinParts([]string{wizardComboText(shotSize), wizardComboText(angle), wizardComboText(lens) + " lens feel", wizardLineText(comp)}, ", ")
		light := joinParts([]string{wizardComboText(lightType), wizardComboText(lightDir), wizardComboText(colorTemp), wizardComboText(lightQuality)}, ", ")
		st := pickOr(wizardLineText(style), "photorealistic, natural colors, rich detail, cinematic, no text, no watermark")
		ex := wizardTextEditText(extra)
		out := buildImgWizardText(sub, camera, light, st, ex, isZH())
		out = strings.ReplaceAll(strings.ReplaceAll(out, "\r\n", "\n"), "\n", "\r\n")
		_ = w.te.SetText(out)
		w.dlg.Accept()
	}
}

// buildImgWizardText formats the image wizard result with one blank line between
// step blocks so the prompt stays readable in the prompt editor.
func buildImgWizardText(sub, camera, light, style, extra string, zh bool) string {
	ex := strings.TrimSpace(extra)
	if zh {
		out := strings.Join([]string{
			"主体:\n" + sub,
			"构图:\n" + camera,
			"灯光:\n" + light,
			"风格:\n" + style,
		}, "\n\n")
		if ex != "" {
			out += "\n\n补充细节:\n" + ex
		}
		return out
	}
	out := strings.Join([]string{
		"subject:\n" + sub,
		"composition:\n" + camera,
		"lighting:\n" + light,
		"style:\n" + style,
	}, "\n\n")
	if ex != "" {
		out += "\n\nextra_details:\n" + ex
	}
	return out
}
