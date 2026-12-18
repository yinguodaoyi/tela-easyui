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
	case wizardFL:
		a.buildFLWizard(w, host)
	default:
		a.buildRefWizard(w, host)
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
	return []string{L("音色参考 timbre reference", "timbre reference"), L("配音语音 dubbing voice", "dubbing voice"), L("节奏/语气参考 rhythm & tone reference", "rhythm & tone reference")}
}

func (a *App) buildRefWizard(w *promptWizard, host walk.Container) {
	p1 := w.addStep(L("第 1 步：角色 S1", "Step 1: Character S1"),
		L("定义第一个角色。可以绑定 1~2 张参考图（如全身图 + 大头图），也可选择参考/配音语音。", "Define character S1. Bind 1-2 reference images (e.g. full-body + close-up) and optional reference/dubbing voice."),
		L("参考图编号对应素材区已填入顺序（<Picture 1..5>）；无语音可留 none。", "Picture numbers follow filled reference slots (<Picture 1..5>); keep voice as none if unused."))
	s1Name := newWizardLine(p1, 120)
	s1Name.SetText("S1")
	s1RefA := newWizardCombo(p1, wizardRefOptions(), 96)
	_ = s1RefA.SetCurrentIndex(1)
	s1RefB := newWizardCombo(p1, wizardRefOptions(), 96)
	s1Desc := newWizardLine(p1, 0)
	s1Desc.SetText(L("人物外貌、发型、体型、服装、辨识特征清晰可见", "clear face, hair, body type, outfit, distinguishing details"))
	r1, _ := wizardLabelRow(p1, L("主体S1", "Subject S1"), 84)
	newFixedDarkText(r1, L("名称", "Name"), 34)
	_ = s1Name
	newFixedDarkText(r1, L("参考图A", "Ref A"), 52)
	_ = s1RefA
	newFixedDarkText(r1, L("参考图B", "Ref B"), 52)
	_ = s1RefB
	newFixedDarkText(r1, L("描述", "Desc"), 34)
	_ = s1Desc
	s1Desc.SetMinMaxSize(walk.Size{Width: 220}, walk.Size{})
	_, _ = walk.NewHSpacer(r1)
	s1Audio := newWizardCombo(p1, wizardAudioOptions(), 92)
	s1AudioUse := newWizardCombo(p1, wizardVoiceUseOptions(), 156)
	r1b, _ := wizardLabelRow(p1, L("S1语音", "S1 voice"), 84)
	newFixedDarkText(r1b, L("参考音频", "Audio"), 50)
	_ = s1Audio
	newFixedDarkText(r1b, L("用途", "Use"), 30)
	_ = s1AudioUse
	_ = newDarkText(r1b, L("（可选）", "(optional)"))
	_, _ = walk.NewHSpacer(r1b)

	p2 := w.addStep(L("第 2 步：角色 S2（可选）", "Step 2: Character S2 (optional)"),
		L("如有第二个角色/说话人，填写本页；没有可点“跳过”。", "Fill this page if there is a second character/speaker. Otherwise click Skip."),
		L("跳过后不会写入 S2，也不会生成 S2 对白。", "Skipping will omit S2 from the prompt and S2 dialogue."))
	s2Enable := newWizardCombo(p2, []string{L("无 S2（跳过）", "No S2 (skip)"), L("启用 S2", "Enable S2")}, 108)
	s2Name := newWizardLine(p2, 120)
	s2Name.SetText("S2")
	s2RefA := newWizardCombo(p2, wizardRefOptions(), 96)
	s2RefB := newWizardCombo(p2, wizardRefOptions(), 96)
	s2Desc := newWizardLine(p2, 0)
	s2Desc.SetText(L("第二个角色的外貌、服装、辨识特征", "appearance, outfit, distinguishing details"))
	r2, _ := wizardLabelRow(p2, L("主体S2", "Subject S2"), 84)
	_ = s2Enable
	newFixedDarkText(r2, L("名称", "Name"), 34)
	_ = s2Name
	newFixedDarkText(r2, L("参考图A", "Ref A"), 52)
	_ = s2RefA
	newFixedDarkText(r2, L("参考图B", "Ref B"), 52)
	_ = s2RefB
	_, _ = walk.NewHSpacer(r2)
	r2b, _ := wizardLabelRow(p2, L("S2描述", "S2 desc"), 84)
	_ = s2Desc
	_, _ = walk.NewHSpacer(r2b)
	s2Audio := newWizardCombo(p2, wizardAudioOptions(), 92)
	s2AudioUse := newWizardCombo(p2, wizardVoiceUseOptions(), 156)
	r2c, _ := wizardLabelRow(p2, L("S2语音", "S2 voice"), 84)
	newFixedDarkText(r2c, L("参考音频", "Audio"), 50)
	_ = s2Audio
	newFixedDarkText(r2c, L("用途", "Use"), 30)
	_ = s2AudioUse
	_, _ = walk.NewHSpacer(r2c)

	p3 := w.addStep(L("第 3 步：场景/道具", "Step 3: Scene / Props"),
		L("定义场景与道具。场景图可有可无，没有就选 none。", "Define scene and props. Scene reference image is optional (use none if absent)."),
		L("道具建议写清材质、位置、交互方式，便于动作链里产生物理反馈。", "Describe prop material/position/interaction for better physical feedback."))
	sceneName := newWizardLine(p3, 120)
	sceneName.SetText(L("场景", "Scene"))
	sceneRef := newWizardCombo(p3, wizardRefOptions(), 96)
	sceneDesc := newWizardLine(p3, 0)
	sceneDesc.SetText(L("地点、时间、实用光源、环境氛围", "location, time of day, practical lights, atmosphere"))
	r3, _ := wizardLabelRow(p3, L("场景", "Scene"), 84)
	newFixedDarkText(r3, L("名称", "Name"), 34)
	_ = sceneName
	newFixedDarkText(r3, L("参考图", "Ref"), 42)
	_ = sceneRef
	newFixedDarkText(r3, L("描述", "Desc"), 34)
	_ = sceneDesc
	sceneDesc.SetMinMaxSize(walk.Size{Width: 260}, walk.Size{})
	_, _ = walk.NewHSpacer(r3)
	props := newWizardLine(p3, 0)
	r3b, _ := wizardLabelRow(p3, L("道具", "Props"), 84)
	_ = props
	_, _ = walk.NewHSpacer(r3b)
	props.SetToolTipText(L("例如：木桌上的玻璃杯、手中的手机（可留空）", "e.g. glass cup on wooden table, phone in hand (optional)"))

	p4 := w.addStep(L("第 4 步：摄影与灯光", "Step 4: Camera & Lighting"),
		L("选择景别、机位、镜头、运镜、色温、光照方向、灯光类型与光质。", "Choose shot size, angle, lens, movement, color temperature, light direction, type and quality."),
		L("这些是导演术语参数，会写入 detailed_description / lighting 描述。", "These directing terms are written into detailed_description / lighting."))
	summary := newWizardLine(p4, 0)
	summary.SetText(L("主体在场景中自然行动，动作连贯，有真实物理反馈，最后停在一个清晰姿态", "The subject acts naturally with coherent motion, real physical feedback, and settles into a clear final pose."))
	r4s, _ := wizardLabelRow(p4, L("概述", "Summary"), 84)
	_ = summary
	_, _ = walk.NewHSpacer(r4s)
	shotSize := newWizardCombo(p4, []string{"close-up", "close shot", "medium close-up", "medium shot", "medium long shot", "full shot", "long shot", "extreme long shot"}, 128)
	_ = shotSize.SetCurrentIndex(2)
	angle := newWizardCombo(p4, []string{"eye-level", "high angle", "low angle", "bird's-eye/top-down", "low camera height", "over-the-shoulder", "side view", "back view", "three-quarter view"}, 138)
	lens := newWizardCombo(p4, []string{"24mm wide", "35mm documentary", "50mm standard", "85mm portrait", "telephoto compression", "macro", "anamorphic feel"}, 140)
	_ = lens.SetCurrentIndex(2)
	movement := newWizardCombo(p4, []string{"static tripod", "slow push in", "slow pull out", "pan left", "pan right", "tilt up", "tilt down", "dolly/track", "follow shot", "orbit around subject", "subtle handheld", "crane up/down", "zoom in/out"}, 138)
	_ = movement.SetCurrentIndex(1)
	r4a, _ := wizardLabelRow(p4, L("镜头", "Camera"), 84)
	newFixedDarkText(r4a, L("景别", "Size"), 34)
	_ = shotSize
	newFixedDarkText(r4a, L("机位", "Angle"), 34)
	_ = angle
	newFixedDarkText(r4a, L("镜头", "Lens"), 34)
	_ = lens
	newFixedDarkText(r4a, L("运镜", "Move"), 34)
	_ = movement
	_, _ = walk.NewHSpacer(r4a)
	lightType := newWizardCombo(p4, []string{"natural daylight", "window light", "softbox", "hard direct light", "practical lamp", "neon light", "candlelight", "moonlight", "volumetric light", "screen light"}, 126)
	_ = lightType.SetCurrentIndex(1)
	lightDir := newWizardCombo(p4, []string{"front light", "front-side 45°", "side light", "side backlight", "rim/backlight", "top light", "underlight", "two-side lighting"}, 126)
	_ = lightDir.SetCurrentIndex(1)
	colorTemp := newWizardCombo(p4, []string{"2700K candle warm", "3200K tungsten warm", "4000K neutral warm", "5000K natural white", "5600K daylight", "6500K cool white", "7000K+ overcast cool"}, 146)
	_ = colorTemp.SetCurrentIndex(1)
	lightQuality := newWizardCombo(p4, []string{"soft diffused", "hard high-contrast", "low-contrast", "cinematic soft light", "volumetric haze"}, 146)
	r4b, _ := wizardLabelRow(p4, L("灯光", "Lighting"), 84)
	newFixedDarkText(r4b, L("类型", "Type"), 34)
	_ = lightType
	newFixedDarkText(r4b, L("方向", "Dir"), 28)
	_ = lightDir
	newFixedDarkText(r4b, L("色温", "Temp"), 34)
	_ = colorTemp
	newFixedDarkText(r4b, L("质感", "Quality"), 42)
	_ = lightQuality
	_, _ = walk.NewHSpacer(r4b)

	p5 := w.addStep(L("第 5 步：动作与微表情", "Step 5: Action & Micro-expression"),
		L("写动作链（触发→动作→物理反馈→结束姿态）和微表情/情绪变化。", "Write the action chain (trigger→action→physical feedback→end pose) and micro-expressions/emotion changes."),
		L("越具体越好：手怎么动、衣物/头发如何反馈、眼神与表情如何变化。", "Be specific: hand motion, cloth/hair feedback, gaze and facial expression changes."))
	action := newMultiText(p5, 90)
	_ = action.SetText(L("主体先保持起始姿态，然后出现明确触发动作，接着完成主要动作并产生真实物理反馈（衣物/头发/接触/重量感），最后稳定在结束姿态。", "The subject starts from a clear pose, reacts to a trigger, performs the main action with real physical feedback (cloth/hair/contact/weight), then settles into a final pose."))
	_, _ = wizardLabelRow(p5, L("动作链", "Action"), 84)
	expr := newMultiText(p5, 60)
	_ = expr.SetText(L("微表情：眼神先聚焦，再轻微放松；嘴角与眉眼有细微变化，情绪自然过渡。", "Micro-expression: gaze focuses then slightly relaxes; subtle mouth/eyebrow changes; emotion transitions naturally."))
	_, _ = wizardLabelRow(p5, L("微表情", "Expression"), 84)
	p5.Layout().(*walk.BoxLayout).SetStretchFactor(action, 2)
	p5.Layout().(*walk.BoxLayout).SetStretchFactor(expr, 1)

	p6 := w.addStep(L("第 6 步：对白（可选）", "Step 6: Dialogue (optional)"),
		L("填写对白（可选）。支持 S1/S2 多行轮次；留空则无对白。", "Optional dialogue. Supports multi-line S1/S2 turns; leave empty for no dialogue."),
		L("每行一句。可写 `S1: ...` / `S2: ...`。未写前缀且启用 S2 时按行交替。", "One line per utterance. Optional `S1: ...` / `S2: ...`; if S2 enabled and no prefix, lines alternate."))
	dialogue := newMultiText(p6, 110)
	_ = dialogue.SetToolTipText("S1: We should leave now.\nS2: Give me one more minute.")
	_, _ = wizardLabelRow(p6, L("对白", "Dialogue"), 84)
	p6.Layout().(*walk.BoxLayout).SetStretchFactor(dialogue, 1)

	p7 := w.addStep(L("第 7 步：音效/音乐/补充", "Step 7: Sound / Music / Extras"),
		L("填写环境声、配乐与补充细节，最后点击“生成提示词”。", "Fill soundscape, music and extra details, then click Generate."),
		L("无配乐请保留 N/A；对白留空则不生成对白行。", "Keep N/A when there is no music; empty dialogue produces no dialogue lines."))
	sound := newWizardLine(p7, 0)
	sound.SetText("room tone, light cloth rustle, footsteps or contact sounds, close-mic presence")
	r7a, _ := wizardLabelRow(p7, L("环境声", "Sound"), 84)
	_ = sound
	_, _ = walk.NewHSpacer(r7a)
	music := newWizardLine(p7, 0)
	music.SetText("N/A")
	r7b, _ := wizardLabelRow(p7, L("配乐", "Music"), 84)
	_ = music
	_, _ = walk.NewHSpacer(r7b)
	extra := newMultiText(p7, 90)
	_, _ = wizardLabelRow(p7, L("补充细节", "Extra"), 84)
	p7.Layout().(*walk.BoxLayout).SetStretchFactor(extra, 1)

	w.onSkip = func(i int) {
		switch i {
		case 1:
			_ = s2Enable.SetCurrentIndex(0)
			_ = s2RefA.SetCurrentIndex(0)
			_ = s2RefB.SetCurrentIndex(0)
			_ = s2Audio.SetCurrentIndex(0)
			_ = s2Name.SetText("S2")
			_ = s2Desc.SetText("")
		case 2:
			_ = sceneRef.SetCurrentIndex(0)
			_ = sceneDesc.SetText("")
			_ = props.SetText("")
		case 5:
			_ = dialogue.SetText("")
		}
	}
	w.onGen = func() {
		if !wizardConfirmReplace(w.te) {
			return
		}
		s2On := wizardComboText(s2Enable) != L("无 S2（跳过）", "No S2 (skip)")
		out := buildRefWizardPrompt(
			wizardLineText(s1Name), wizardComboText(s1RefA), wizardComboText(s1RefB), wizardLineText(s1Desc), wizardComboText(s1Audio), wizardComboText(s1AudioUse),
			s2On, wizardLineText(s2Name), wizardComboText(s2RefA), wizardComboText(s2RefB), wizardLineText(s2Desc), wizardComboText(s2Audio), wizardComboText(s2AudioUse),
			wizardLineText(sceneName), wizardComboText(sceneRef), wizardLineText(sceneDesc), wizardLineText(props),
			wizardLineText(summary),
			wizardComboText(shotSize), wizardComboText(angle), wizardComboText(lens), wizardComboText(movement),
			wizardComboText(lightType), wizardComboText(lightDir), wizardComboText(colorTemp), wizardComboText(lightQuality),
			wizardTextEditText(action), wizardTextEditText(expr), wizardTextEditText(dialogue), wizardLineText(sound), wizardLineText(music), wizardTextEditText(extra),
		)
		_ = w.te.SetText(out)
		w.dlg.Accept()
	}
}
func fmtSubjectLine(name, refA, refB, desc string) string {
	name = pickOr(name, "subject")
	desc = pickOr(desc, "clear appearance and consistent identity")
	refs := make([]string, 0, 2)
	for _, r := range []string{strings.TrimSpace(refA), strings.TrimSpace(refB)} {
		if r != "" && r != "none" {
			refs = append(refs, r)
		}
	}
	if len(refs) == 0 {
		return fmt.Sprintf("<%s> is the main subject. %s", name, desc)
	}
	if len(refs) == 1 {
		return fmt.Sprintf("<%s> is the person/object shown in %s. %s", name, refs[0], desc)
	}
	return fmt.Sprintf("<%s> is the person/object shown in %s (same identity across references). %s", name, strings.Join(refs, ", "), desc)
}

func fmtAudioLine(name, audioRef, use string) string {
	audioRef = strings.TrimSpace(audioRef)
	if audioRef == "" || audioRef == "none" {
		return ""
	}
	return fmt.Sprintf("<%s voice> uses %s as %s.", name, audioRef, pickOr(use, "timbre reference"))
}

func fmtDialogueBlock(raw string, hasS2 bool) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	lines := strings.Split(raw, "\n")
	out := make([]string, 0, len(lines))
	for i, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		speaker := "S1"
		text := line
		up := strings.ToUpper(line)
		if strings.HasPrefix(up, "S2:") || strings.HasPrefix(up, "S2：") {
			speaker = "S2"
			text = strings.TrimSpace(line[3:])
		} else if strings.HasPrefix(up, "S1:") || strings.HasPrefix(up, "S1：") {
			speaker = "S1"
			text = strings.TrimSpace(line[3:])
		} else if hasS2 && i%2 == 1 {
			speaker = "S2"
		}
		text = strings.TrimSpace(text)
		if text == "" {
			continue
		}
		if strings.Contains(text, "<d>") {
			out = append(out, fmt.Sprintf("(%s) says: %s", speaker, text))
		} else {
			out = append(out, fmt.Sprintf("(%s) says naturally: <d>[English] %s</d>", speaker, text))
		}
	}
	return strings.Join(out, " ")
}

func buildRefWizardPrompt(s1Name, s1RefA, s1RefB, s1Desc, s1Audio, s1AudioUse string, s2Enabled bool, s2Name, s2RefA, s2RefB, s2Desc, s2Audio, s2AudioUse string, sceneName, sceneRef, sceneDesc, props, summary, shotSize, angle, lens, movement, lightType, lightDir, colorTemp, lightQuality, action, expr, dialogue, sound, music, extra string) string {
	s1Name = pickOr(s1Name, "S1")
	subjectLines := []string{fmtSubjectLine(s1Name, s1RefA, s1RefB, s1Desc)}
	retention := []string{fmt.Sprintf("<%s> (throughout [Shot 1]): fully_preserved", s1Name)}

	if s2Enabled {
		s2Name = pickOr(s2Name, "S2")
		subjectLines = append(subjectLines, fmtSubjectLine(s2Name, s2RefA, s2RefB, s2Desc))
		retention = append(retention, fmt.Sprintf("<%s> (throughout [Shot 1]): fully_preserved", s2Name))
	}

	sceneName = pickOr(sceneName, "Scene")
	sceneLine := fmt.Sprintf("<%s> is the environment. %s", sceneName, pickOr(sceneDesc, "realistic environment"))
	if strings.TrimSpace(sceneRef) != "" && sceneRef != "none" {
		sceneLine = fmt.Sprintf("<%s> is the environment shown in %s. %s", sceneName, sceneRef, pickOr(sceneDesc, "realistic environment"))
	}
	if strings.TrimSpace(props) != "" {
		sceneLine += " Props: " + strings.TrimSpace(props) + "."
	}
	subjectLines = append(subjectLines, sceneLine)
	retention = append(retention, fmt.Sprintf("<%s> (throughout [Shot 1]): partially_preserved", sceneName))

	if a := fmtAudioLine(s1Name, s1Audio, s1AudioUse); a != "" {
		subjectLines = append(subjectLines, a)
	}
	if s2Enabled {
		if a := fmtAudioLine(pickOr(s2Name, "S2"), s2Audio, s2AudioUse); a != "" {
			subjectLines = append(subjectLines, a)
		}
	}

	camera := joinParts([]string{shotSize, angle, lens + " lens feel"}, ", ")
	move := pickOr(movement, "static tripod")
	light := joinParts([]string{lightType, lightDir, colorTemp, lightQuality}, ", ")
	act := pickOr(action, "The subject performs a clear action chain with visible physical feedback and a stable ending pose.")
	exprLine := strings.TrimSpace(expr)
	sum := pickOr(summary, "The subject performs a coherent action and settles into a clear final pose.")
	snd := pickOr(sound, "natural room tone and subtle diegetic sounds")
	mus := pickOr(music, "N/A")

	detail := fmt.Sprintf("[Shot 1] %s. Starting state: the subject is clearly visible and ready for action. Action: %s", camera, act)
	if exprLine != "" {
		detail += " Micro-expression: " + exprLine
	}
	detail += fmt.Sprintf(" The camera uses %s, keeping the subject readable in frame. Lighting: %s.", move, light)
	if d := fmtDialogueBlock(dialogue, s2Enabled); d != "" {
		detail += " Dialogue: " + d
	}
	if strings.TrimSpace(extra) != "" {
		detail += " Extra details: " + strings.TrimSpace(extra)
	}

	parts := []string{
		"subject_definitions:\n" + strings.Join(subjectLines, "\n"),
		"summary:\n[reference generation] " + sum,
		"retention_analysis:\n" + strings.Join(retention, "\n"),
		"detailed_description:\n" + detail,
		"overall_soundscape:\n" + snd,
		"non_diegetic_music:\n" + mus,
	}
	return strings.Join(parts, "\n\n\n")
}

func (a *App) buildFLWizard(w *promptWizard, host walk.Container) {
	p1 := w.addStep(L("第 1 步：角色 S1（首尾帧主体）", "Step 1: Character S1 (first/last frame subject)"),
		L("定义首尾帧里的主体 S1。首帧/尾帧是关键帧，不用 <Picture N>；这里的参考图是下方“参考素材”里的可选补充。", "Define S1 shown in first/last frames. First/last frames are keyframes (no <Picture N>); refs here are optional assets from References."),
		L("可绑定 1~2 张参考图（如全身+大头）和可选语音参考/配音。无则选 none。", "Bind 1-2 reference images (e.g. full-body + close-up) and optional voice reference/dubbing. Use none if absent."))
	s1Name := newWizardLine(p1, 120)
	s1Name.SetText("S1")
	s1RefA := newWizardCombo(p1, wizardRefOptions(), 96)
	s1RefB := newWizardCombo(p1, wizardRefOptions(), 96)
	s1Desc := newWizardLine(p1, 0)
	s1Desc.SetText(L("与首/尾帧一致的主体身份、外貌、服装、辨识特征", "identity/appearance/outfit consistent with first/last frames"))
	r1, _ := wizardLabelRow(p1, L("主体S1", "Subject S1"), 84)
	newFixedDarkText(r1, L("名称", "Name"), 34)
	_ = s1Name
	newFixedDarkText(r1, L("参考图A", "Ref A"), 52)
	_ = s1RefA
	newFixedDarkText(r1, L("参考图B", "Ref B"), 52)
	_ = s1RefB
	newFixedDarkText(r1, L("描述", "Desc"), 34)
	_ = s1Desc
	s1Desc.SetMinMaxSize(walk.Size{Width: 220}, walk.Size{})
	_, _ = walk.NewHSpacer(r1)
	s1Audio := newWizardCombo(p1, wizardAudioOptions(), 92)
	s1AudioUse := newWizardCombo(p1, wizardVoiceUseOptions(), 156)
	r1b, _ := wizardLabelRow(p1, L("S1语音", "S1 voice"), 84)
	newFixedDarkText(r1b, L("参考音频", "Audio"), 50)
	_ = s1Audio
	newFixedDarkText(r1b, L("用途", "Use"), 30)
	_ = s1AudioUse
	_ = newDarkText(r1b, L("（可选）", "(optional)"))
	_, _ = walk.NewHSpacer(r1b)

	p2 := w.addStep(L("第 2 步：角色 S2（可选）", "Step 2: Character S2 (optional)"),
		L("如有第二个角色/说话人，填写本页；没有可点“跳过”。", "Fill this page if there is a second character/speaker. Otherwise click Skip."),
		L("跳过后不会写入 S2，也不会生成 S2 对白。", "Skipping will omit S2 from the prompt and S2 dialogue."))
	s2Enable := newWizardCombo(p2, []string{L("无 S2（跳过）", "No S2 (skip)"), L("启用 S2", "Enable S2")}, 108)
	s2Name := newWizardLine(p2, 120)
	s2Name.SetText("S2")
	s2RefA := newWizardCombo(p2, wizardRefOptions(), 96)
	s2RefB := newWizardCombo(p2, wizardRefOptions(), 96)
	s2Desc := newWizardLine(p2, 0)
	s2Desc.SetText(L("第二个角色的外貌、服装、辨识特征", "appearance, outfit, distinguishing details"))
	r2, _ := wizardLabelRow(p2, L("主体S2", "Subject S2"), 84)
	_ = s2Enable
	newFixedDarkText(r2, L("名称", "Name"), 34)
	_ = s2Name
	newFixedDarkText(r2, L("参考图A", "Ref A"), 52)
	_ = s2RefA
	newFixedDarkText(r2, L("参考图B", "Ref B"), 52)
	_ = s2RefB
	_, _ = walk.NewHSpacer(r2)
	r2b, _ := wizardLabelRow(p2, L("S2描述", "S2 desc"), 84)
	_ = s2Desc
	_, _ = walk.NewHSpacer(r2b)
	s2Audio := newWizardCombo(p2, wizardAudioOptions(), 92)
	s2AudioUse := newWizardCombo(p2, wizardVoiceUseOptions(), 156)
	r2c, _ := wizardLabelRow(p2, L("S2语音", "S2 voice"), 84)
	newFixedDarkText(r2c, L("参考音频", "Audio"), 50)
	_ = s2Audio
	newFixedDarkText(r2c, L("用途", "Use"), 30)
	_ = s2AudioUse
	_, _ = walk.NewHSpacer(r2c)

	p3 := w.addStep(L("第 3 步：场景/道具", "Step 3: Scene / Props"),
		L("定义场景与道具。场景图可有可无，没有就选 none。首尾帧已提供场景时可只做补充。", "Define scene and props. Scene ref is optional (none if absent). If first/last frames already show the scene, add only补充 details."),
		L("不要把首帧/尾帧写成 <Picture N>；<Picture N> 只指下方参考素材图片。", "Do not call first/last frame <Picture N>; <Picture N> only refers to reference images below."))
	sceneName := newWizardLine(p3, 120)
	sceneName.SetText(L("场景", "Scene"))
	sceneRef := newWizardCombo(p3, wizardRefOptions(), 96)
	sceneDesc := newWizardLine(p3, 0)
	sceneDesc.SetText(L("地点、时间、实用光源、环境氛围（与首/尾帧一致）", "location, time of day, practical lights, atmosphere (consistent with frames)"))
	r3, _ := wizardLabelRow(p3, L("场景", "Scene"), 84)
	newFixedDarkText(r3, L("名称", "Name"), 34)
	_ = sceneName
	newFixedDarkText(r3, L("参考图", "Ref"), 42)
	_ = sceneRef
	newFixedDarkText(r3, L("描述", "Desc"), 34)
	_ = sceneDesc
	sceneDesc.SetMinMaxSize(walk.Size{Width: 260}, walk.Size{})
	_, _ = walk.NewHSpacer(r3)
	props := newWizardLine(p3, 0)
	r3b, _ := wizardLabelRow(p3, L("道具", "Props"), 84)
	_ = props
	_, _ = walk.NewHSpacer(r3b)
	props.SetToolTipText(L("例如：木桌上的玻璃杯、手中的手机（可留空）", "e.g. glass cup on wooden table, phone in hand (optional)"))

	p4 := w.addStep(L("第 4 步：摄影与灯光", "Step 4: Camera & Lighting"),
		L("选择景别、机位、镜头、运镜、色温、光照方向、灯光类型与光质。", "Choose shot size, angle, lens, movement, color temperature, light direction, type and quality."),
		L("这些导演术语会写入 detailed_description / lighting。", "These directing terms are written into detailed_description / lighting."))
	summary := newWizardLine(p4, 0)
	summary.SetText(L("从首帧平滑过渡到尾帧，动作自然连贯，保持主体与场景连续性", "Smooth transition from first frame to last frame with natural coherent motion and visual continuity."))
	r4s, _ := wizardLabelRow(p4, L("概述", "Summary"), 84)
	_ = summary
	_, _ = walk.NewHSpacer(r4s)
	shotSize := newWizardCombo(p4, []string{"close-up", "close shot", "medium close-up", "medium shot", "medium long shot", "full shot", "long shot", "extreme long shot"}, 128)
	_ = shotSize.SetCurrentIndex(3)
	angle := newWizardCombo(p4, []string{"eye-level", "high angle", "low angle", "bird's-eye/top-down", "low camera height", "over-the-shoulder", "side view", "back view", "three-quarter view"}, 138)
	lens := newWizardCombo(p4, []string{"24mm wide", "35mm documentary", "50mm standard", "85mm portrait", "telephoto compression", "macro", "anamorphic feel"}, 140)
	_ = lens.SetCurrentIndex(2)
	movement := newWizardCombo(p4, []string{"static tripod", "slow push in", "slow pull out", "pan left", "pan right", "tilt up", "tilt down", "dolly/track", "follow shot", "orbit around subject", "subtle handheld", "crane up/down", "zoom in/out"}, 138)
	_ = movement.SetCurrentIndex(1)
	r4a, _ := wizardLabelRow(p4, L("镜头", "Camera"), 84)
	newFixedDarkText(r4a, L("景别", "Size"), 34)
	_ = shotSize
	newFixedDarkText(r4a, L("机位", "Angle"), 34)
	_ = angle
	newFixedDarkText(r4a, L("镜头", "Lens"), 34)
	_ = lens
	newFixedDarkText(r4a, L("运镜", "Move"), 34)
	_ = movement
	_, _ = walk.NewHSpacer(r4a)
	lightType := newWizardCombo(p4, []string{"natural daylight", "window light", "softbox", "hard direct light", "practical lamp", "neon light", "candlelight", "moonlight", "volumetric light", "screen light"}, 126)
	_ = lightType.SetCurrentIndex(1)
	lightDir := newWizardCombo(p4, []string{"front light", "front-side 45°", "side light", "side backlight", "rim/backlight", "top light", "underlight", "two-side lighting"}, 126)
	_ = lightDir.SetCurrentIndex(1)
	colorTemp := newWizardCombo(p4, []string{"2700K candle warm", "3200K tungsten warm", "4000K neutral warm", "5000K natural white", "5600K daylight", "6500K cool white", "7000K+ overcast cool"}, 146)
	_ = colorTemp.SetCurrentIndex(4)
	lightQuality := newWizardCombo(p4, []string{"soft diffused", "hard high-contrast", "low-contrast", "cinematic soft light", "volumetric haze"}, 136)
	r4b, _ := wizardLabelRow(p4, L("灯光", "Lighting"), 84)
	newFixedDarkText(r4b, L("类型", "Type"), 34)
	_ = lightType
	newFixedDarkText(r4b, L("方向", "Dir"), 28)
	_ = lightDir
	newFixedDarkText(r4b, L("色温", "Temp"), 34)
	_ = colorTemp
	newFixedDarkText(r4b, L("质感", "Quality"), 42)
	_ = lightQuality
	_, _ = walk.NewHSpacer(r4b)

	p5 := w.addStep(L("第 5 步：动作与微表情", "Step 5: Action & Micro-expression"),
		L("写首帧到尾帧的动作链（触发→动作→物理反馈→落到尾帧姿态）和微表情变化。", "Write the action chain from first frame to last frame (trigger→action→physical feedback→settle into last-frame pose) and micro-expressions."),
		L("重点描述“中间怎么变”，不要只重复首尾帧静态画面。", "Focus on how it changes in between; do not just repeat static first/last frame descriptions."))
	action := newMultiText(p5, 90)
	_ = action.SetText(L("主体从首帧姿态自然过渡，出现明确触发动作，完成主要动作并产生真实物理反馈（衣物/头发/接触/重量感），最后稳定落到尾帧姿态。", "The subject transitions naturally from the first-frame pose, reacts to a trigger, performs the main action with real physical feedback (cloth/hair/contact/weight), then settles into the last-frame pose."))
	_, _ = wizardLabelRow(p5, L("动作链", "Action"), 84)
	expr := newMultiText(p5, 60)
	_ = expr.SetText(L("微表情：眼神先聚焦，再轻微放松；嘴角与眉眼有细微变化，情绪自然过渡。", "Micro-expression: gaze focuses then slightly relaxes; subtle mouth/eyebrow changes; emotion transitions naturally."))
	_, _ = wizardLabelRow(p5, L("微表情", "Expression"), 84)
	p5.Layout().(*walk.BoxLayout).SetStretchFactor(action, 2)
	p5.Layout().(*walk.BoxLayout).SetStretchFactor(expr, 1)

	p6 := w.addStep(L("第 6 步：对白（可选）", "Step 6: Dialogue (optional)"),
		L("填写对白（可选）。支持 S1/S2 多行轮次；留空则无对白。", "Optional dialogue. Supports multi-line S1/S2 turns; leave empty for no dialogue."),
		L("每行一句。可写 `S1: ...` / `S2: ...`。未写前缀且启用 S2 时按行交替。", "One line per utterance. Optional `S1: ...` / `S2: ...`; if S2 enabled and no prefix, lines alternate."))
	dialogue := newMultiText(p6, 110)
	_ = dialogue.SetToolTipText("S1: We should leave now.\nS2: Give me one more minute.")
	_, _ = wizardLabelRow(p6, L("对白", "Dialogue"), 84)
	p6.Layout().(*walk.BoxLayout).SetStretchFactor(dialogue, 1)

	p7 := w.addStep(L("第 7 步：音效/音乐/补充", "Step 7: Sound / Music / Extras"),
		L("填写环境声、配乐与补充细节，最后点击“生成提示词”。", "Fill soundscape, music and extra details, then click Generate."),
		L("无配乐请保留 N/A；对白留空则不生成对白行。", "Keep N/A when there is no music; empty dialogue produces no dialogue lines."))
	sound := newWizardLine(p7, 0)
	sound.SetText("natural ambience and subtle action sounds, realistic presence")
	r7a, _ := wizardLabelRow(p7, L("环境声", "Sound"), 84)
	_ = sound
	_, _ = walk.NewHSpacer(r7a)
	music := newWizardLine(p7, 0)
	music.SetText("N/A")
	r7b, _ := wizardLabelRow(p7, L("配乐", "Music"), 84)
	_ = music
	_, _ = walk.NewHSpacer(r7b)
	extra := newMultiText(p7, 90)
	_, _ = wizardLabelRow(p7, L("补充细节", "Extra"), 84)
	p7.Layout().(*walk.BoxLayout).SetStretchFactor(extra, 1)

	w.onSkip = func(i int) {
		switch i {
		case 1:
			_ = s2Enable.SetCurrentIndex(0)
			_ = s2RefA.SetCurrentIndex(0)
			_ = s2RefB.SetCurrentIndex(0)
			_ = s2Audio.SetCurrentIndex(0)
			_ = s2Name.SetText("S2")
			_ = s2Desc.SetText("")
		case 2:
			_ = sceneRef.SetCurrentIndex(0)
			_ = sceneDesc.SetText("")
			_ = props.SetText("")
		case 5:
			_ = dialogue.SetText("")
		}
	}
	w.onGen = func() {
		if !wizardConfirmReplace(w.te) {
			return
		}
		s2On := wizardComboText(s2Enable) != L("无 S2（跳过）", "No S2 (skip)")
		out := buildFLWizardPrompt(
			wizardLineText(s1Name), wizardComboText(s1RefA), wizardComboText(s1RefB), wizardLineText(s1Desc), wizardComboText(s1Audio), wizardComboText(s1AudioUse),
			s2On, wizardLineText(s2Name), wizardComboText(s2RefA), wizardComboText(s2RefB), wizardLineText(s2Desc), wizardComboText(s2Audio), wizardComboText(s2AudioUse),
			wizardLineText(sceneName), wizardComboText(sceneRef), wizardLineText(sceneDesc), wizardLineText(props),
			wizardLineText(summary),
			wizardComboText(shotSize), wizardComboText(angle), wizardComboText(lens), wizardComboText(movement),
			wizardComboText(lightType), wizardComboText(lightDir), wizardComboText(colorTemp), wizardComboText(lightQuality),
			wizardTextEditText(action), wizardTextEditText(expr), wizardTextEditText(dialogue), wizardLineText(sound), wizardLineText(music), wizardTextEditText(extra),
		)
		_ = w.te.SetText(out)
		w.dlg.Accept()
	}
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
		out := strings.Join([]string{
			"subject:\n" + sub,
			"composition:\n" + camera,
			"lighting:\n" + light,
			"style:\n" + st,
		}, "\n\n\n")
		if strings.TrimSpace(ex) != "" {
			out += "\n\n\nextra_details:\n" + strings.TrimSpace(ex)
		}
		_ = w.te.SetText(out)
		w.dlg.Accept()
	}
}

func buildFLWizardPrompt(s1Name, s1RefA, s1RefB, s1Desc, s1Audio, s1AudioUse string, s2Enabled bool, s2Name, s2RefA, s2RefB, s2Desc, s2Audio, s2AudioUse string, sceneName, sceneRef, sceneDesc, props, summary, shotSize, angle, lens, movement, lightType, lightDir, colorTemp, lightQuality, action, expr, dialogue, sound, music, extra string) string {
	s1Name = pickOr(s1Name, "S1")
	subjectLines := []string{fmtSubjectLine(s1Name, s1RefA, s1RefB, s1Desc) + " Keep identity consistent with the provided first/last frame(s)."}
	retention := []string{fmt.Sprintf("<%s> (throughout [Shot 1]): fully_preserved", s1Name)}

	if s2Enabled {
		s2Name = pickOr(s2Name, "S2")
		subjectLines = append(subjectLines, fmtSubjectLine(s2Name, s2RefA, s2RefB, s2Desc)+" Keep identity consistent with the provided first/last frame(s).")
		retention = append(retention, fmt.Sprintf("<%s> (throughout [Shot 1]): fully_preserved", s2Name))
	}

	sceneName = pickOr(sceneName, "Scene")
	sceneLine := fmt.Sprintf("<%s> is the environment shown in the provided first/last frame(s). %s", sceneName, pickOr(sceneDesc, "realistic environment"))
	if strings.TrimSpace(sceneRef) != "" && sceneRef != "none" {
		sceneLine = fmt.Sprintf("<%s> is the environment shown in the provided first/last frame(s) and reference %s. %s", sceneName, sceneRef, pickOr(sceneDesc, "realistic environment"))
	}
	if strings.TrimSpace(props) != "" {
		sceneLine += " Props: " + strings.TrimSpace(props) + "."
	}
	subjectLines = append(subjectLines, sceneLine)
	retention = append(retention, fmt.Sprintf("<%s> (throughout [Shot 1]): partially_preserved", sceneName))

	if a := fmtAudioLine(s1Name, s1Audio, s1AudioUse); a != "" {
		subjectLines = append(subjectLines, a)
	}
	if s2Enabled {
		if a := fmtAudioLine(pickOr(s2Name, "S2"), s2Audio, s2AudioUse); a != "" {
			subjectLines = append(subjectLines, a)
		}
	}

	camera := joinParts([]string{shotSize, angle, lens + " lens feel"}, ", ")
	move := pickOr(movement, "static tripod")
	light := joinParts([]string{lightType, lightDir, colorTemp, lightQuality}, ", ")
	act := pickOr(action, "The subject transitions naturally from the first-frame pose to the last-frame pose with clear physical feedback.")
	exprLine := strings.TrimSpace(expr)
	sum := pickOr(summary, "A smooth natural transition from first frame to last frame with coherent motion.")
	snd := pickOr(sound, "natural ambience and subtle diegetic sounds")
	mus := pickOr(music, "N/A")

	detail := fmt.Sprintf("[Shot 1] %s. Starting state: follow the provided first frame as the opening composition and pose. Action: %s", camera, act)
	if exprLine != "" {
		detail += " Micro-expression: " + exprLine
	}
	detail += fmt.Sprintf(" End state: settle into the provided last frame pose/composition. The camera uses %s, keeping motion smooth and readable. Lighting: %s.", move, light)
	if d := fmtDialogueBlock(dialogue, s2Enabled); d != "" {
		detail += " Dialogue: " + d
	}
	if strings.TrimSpace(extra) != "" {
		detail += " Extra details: " + strings.TrimSpace(extra)
	}

	parts := []string{
		"subject_definitions:\n" + strings.Join(subjectLines, "\n"),
		"summary:\n[video generation] " + sum,
		"retention_analysis:\n" + strings.Join(retention, "\n"),
		"detailed_description:\n" + detail,
		"overall_soundscape:\n" + snd,
		"non_diegetic_music:\n" + mus,
	}
	return strings.Join(parts, "\n\n\n")
}
