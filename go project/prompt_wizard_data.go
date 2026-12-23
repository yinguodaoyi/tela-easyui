package main

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"
)

// This file holds the prompt-building logic for the rebuilt 11-step wizard.
// It deliberately has no walk dependency so the generated prompt can be
// unit-tested without opening a GUI.

type wiz2Character struct {
	Enabled    bool
	Name       string
	Desc       string
	RefA       string
	RefB       string
	Audio      string
	AudioUse   string
	ActionRef  string
	ActionOpt  string
	ActionText string
	Expression string
}

type wiz2Scene struct {
	Enabled  bool
	Name     string
	Desc     string
	ImageRef string
	VideoRef string
}

type wiz2Camera struct {
	Mode         string
	ShotSize     string
	Angle        string
	Movement     string
	Tonality     string
	KeyLight     string
	LightForm    string
	CameraHeight string
	Lens         string
	DepthOfField string
	LineArt      string
	ColorFill    string
	Palette      string
	AnimeExtra   string
}

type wiz2Dialogue struct {
	Speaker  string
	Language string
	Text     string
}

type wiz2Data struct {
	Kind       promptWizardKind
	WorkType   string
	Style      string
	StyleExtra string
	Characters [4]wiz2Character
	Scenes     [2]wiz2Scene
	Camera     wiz2Camera
	Dialogue   wiz2Dialogue
	Sound      string
	Music      string
	Extra      string
}

type wiz2Section struct {
	Name  string
	Lines []string
}

func wiz2Clean(v string) string {
	return strings.TrimSpace(v)
}

func wiz2Pick(v, fallback string) string {
	v = wiz2Clean(v)
	if v == "" {
		return fallback
	}
	return v
}

func wiz2Ref(v string) string {
	v = wiz2Clean(v)
	switch v {
	case "", "none", "N/A (none)", "无 / none", "无", "跳过", "无（跳过）", "None":
		return ""
	default:
		return v
	}
}

func wiz2JoinNonEmpty(parts []string, sep string) string {
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = wiz2Clean(p); p != "" {
			out = append(out, p)
		}
	}
	return strings.Join(out, sep)
}

func wiz2CharName(c wiz2Character, fallback string) string {
	return "<" + wiz2Pick(c.Name, fallback) + ">"
}

func wiz2SceneName(s wiz2Scene, fallback string) string {
	return "<" + wiz2Pick(s.Name, fallback) + ">"
}

func wiz2ZH() bool { return isZH() }

// dialogueTiming counts non-space characters and estimates seconds at the
// user-requested rate of five characters per second. Overlong dialogue is
// reported but never rejected by the wizard.
func dialogueTiming(text string) (chars int, seconds int, overlong bool) {
	for _, r := range text {
		if !unicode.IsSpace(r) {
			chars++
		}
	}
	if chars == 0 {
		return 0, 0, false
	}
	seconds = (chars + 4) / 5
	return chars, seconds, seconds > 15
}

func wiz2CameraText(d wiz2Data) string {
	c := d.Camera
	mode := strings.ToLower(wiz2Clean(c.Mode))
	isAnim := strings.Contains(mode, "anim") || strings.Contains(wiz2Clean(c.Mode), "动画")
	if isAnim {
		if wiz2ZH() {
			parts := []string{
				"动画风格",
				wiz2Pick(c.LineArt, "干净线描"),
				wiz2Pick(c.ColorFill, "均匀涂色"),
			}
			if palette := wiz2Pick(c.Palette, ""); palette != "" {
				parts = append(parts, "色彩风格："+palette)
			}
			if extra := wiz2Pick(c.AnimeExtra, ""); extra != "" {
				parts = append(parts, extra)
			}
			return strings.Join(parts, "，")
		}
		parts := []string{
			"animation style",
			wiz2Pick(c.LineArt, "clean line art"),
			wiz2Pick(c.ColorFill, "even color fill"),
		}
		if palette := wiz2Pick(c.Palette, ""); palette != "" {
			parts = append(parts, "palette: "+palette)
		}
		if extra := wiz2Pick(c.AnimeExtra, ""); extra != "" {
			parts = append(parts, extra)
		}
		return strings.Join(parts, ", ")
	}
	if wiz2ZH() {
		parts := []string{
			wiz2Pick(c.ShotSize, "中景"),
			wiz2Pick(c.Angle, "平视"),
			wiz2Pick(c.Movement, ""),
			wiz2Pick(c.Tonality, "自然影调"),
			wiz2Pick(c.KeyLight, "窗光"),
			wiz2Pick(c.LightForm, "前侧45°"),
			wiz2Pick(c.CameraHeight, "站立机位高度"),
			wiz2Pick(c.Lens, "50mm 标准") + " 镜头感",
			wiz2Pick(c.DepthOfField, "浅景深"),
		}
		return wiz2JoinNonEmpty(parts, "，")
	}
	parts := []string{
		wiz2Pick(c.ShotSize, "medium shot"),
		wiz2Pick(c.Angle, "eye-level"),
		wiz2Pick(c.Movement, ""),
		wiz2Pick(c.Tonality, "natural tonal range"),
		wiz2Pick(c.KeyLight, "window light"),
		wiz2Pick(c.LightForm, "front-side 45°"),
		wiz2Pick(c.CameraHeight, "standing camera height"),
		wiz2Pick(c.Lens, "50mm standard") + " lens feel",
		wiz2Pick(c.DepthOfField, "shallow depth of field"),
	}
	return wiz2JoinNonEmpty(parts, ", ")
}

func wiz2ActionText(d wiz2Data) string {
	zh := wiz2ZH()
	lines := make([]string, 0, 4)
	for i := range d.Characters {
		c := d.Characters[i]
		if !c.Enabled {
			continue
		}
		name := wiz2CharName(c, fmt.Sprintf("S%d", i+1))
		parts := []string{name}
		if ref := wiz2Ref(c.ActionRef); ref != "" {
			if zh {
				parts = append(parts, "参考 "+ref)
			} else {
				parts = append(parts, "using "+ref)
			}
		}
		motion := wiz2JoinNonEmpty([]string{wiz2Clean(c.ActionOpt), wiz2Clean(c.ActionText)}, "; ")
		if motion == "" {
			if zh {
				motion = "做出清晰的动作链，并产生真实的物理反馈"
			} else {
				motion = "performs a clear action with realistic physical feedback"
			}
		}
		if zh {
			parts = append(parts, "动作："+motion)
		} else {
			parts = append(parts, "performs: "+motion)
		}
		line := strings.Join(parts, " ")
		expr := wiz2Pick(c.Expression, "")
		if expr != "" {
			if zh {
				line += "。微表情：" + expr
			} else {
				line += ". Micro-expression: " + expr
			}
		}
		if zh {
			lines = append(lines, line+"。")
		} else {
			lines = append(lines, line+".")
		}
	}
	if len(lines) == 0 {
		if zh {
			return "主体完成连贯的动作链，具有可见的物理反馈，并稳定收束到最终姿态。"
		}
		return "The subject performs a coherent action chain with visible physical feedback and settles into a stable final pose."
	}
	return strings.Join(lines, " ")
}

type wiz2DialogueLine struct {
	Speaker string
	Text    string
	Seconds int
}

func wiz2DialogueLines(d wiz2Dialogue) []wiz2DialogueLine {
	raw := strings.TrimSpace(d.Text)
	if raw == "" {
		return nil
	}
	language := wiz2Pick(d.Language, "English")
	defaultSpeaker := wiz2Pick(d.Speaker, "S1")
	zh := wiz2ZH()
	lines := strings.Split(raw, "\n")
	out := make([]wiz2DialogueLine, 0, len(lines))
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		speaker := defaultSpeaker
		upper := strings.ToUpper(line)
		for i := 1; i <= 4; i++ {
			prefix := "S" + strconv.Itoa(i) + ":"
			fullPrefix := "S" + strconv.Itoa(i) + "："
			if strings.HasPrefix(upper, prefix) {
				speaker = "S" + strconv.Itoa(i)
				line = strings.TrimSpace(line[len(prefix):])
				break
			}
			if strings.HasPrefix(line, fullPrefix) {
				speaker = "S" + strconv.Itoa(i)
				line = strings.TrimSpace(strings.TrimPrefix(line, fullPrefix))
				break
			}
		}
		if line == "" {
			continue
		}
		_, seconds, _ := dialogueTiming(line)
		if seconds < 1 {
			seconds = 1
		}
		var text string
		if zh {
			text = fmt.Sprintf("(%s) 说：<d>[%s] %s</d>", speaker, language, line)
		} else {
			text = fmt.Sprintf("(%s) says: <d>[%s] %s</d>", speaker, language, line)
		}
		out = append(out, wiz2DialogueLine{Speaker: speaker, Text: text, Seconds: seconds})
	}
	return out
}

func wiz2DialogueText(d wiz2Dialogue) string {
	lines := wiz2DialogueLines(d)
	if len(lines) == 0 {
		return ""
	}
	parts := make([]string, 0, len(lines))
	for _, l := range lines {
		parts = append(parts, l.Text)
	}
	return strings.Join(parts, " ")
}

// wizardStepTexts returns one snippet per wizard step. Optional skipped steps
// are empty; the section builder drops them while preserving step order.
func wizardStepTexts(d wiz2Data) []string {
	steps := make([]string, 11)
	zh := wiz2ZH()
	work := wiz2Pick(d.WorkType, map[bool]string{true: "摄影作品", false: "photographic work"}[zh])
	style := wiz2Pick(d.Style, map[bool]string{true: "写实", false: "realistic"}[zh])
	var step1 string
	if zh {
		step1 = "作品类型：" + work + "。风格：" + style + "。"
		if extra := wiz2Pick(d.StyleExtra, ""); extra != "" {
			step1 += " 补充风格：" + extra + "。"
		}
	} else {
		step1 = "Production type: " + work + ". Style: " + style + "."
		if extra := wiz2Pick(d.StyleExtra, ""); extra != "" {
			step1 += " Extra style notes: " + extra + "."
		}
	}
	steps[0] = step1

	for i := range d.Characters {
		c := d.Characters[i]
		if !c.Enabled {
			continue
		}
		name := wiz2CharName(c, fmt.Sprintf("S%d", i+1))
		refs := []string{}
		for _, r := range []string{c.RefA, c.RefB} {
			if ref := wiz2Ref(r); ref != "" {
				refs = append(refs, ref)
			}
		}
		var line string
		if zh {
			line = name + " 是主要主体。"
			if len(refs) > 0 {
				line = name + " 是 " + strings.Join(refs, "、") + " 中的主体。"
			}
			if d.Kind == wizardFL {
				line += " 与提供的首帧/尾帧保持身份一致。"
			}
			line += " " + wiz2Pick(c.Desc, "外观清晰、身份一致") + "。"
			if audio := wiz2Ref(c.Audio); audio != "" {
				line += fmt.Sprintf(" %s 的语音使用 %s 作为%s。", name, audio, wiz2Pick(c.AudioUse, "音色参考"))
			}
		} else {
			line = name + " is the main subject."
			if len(refs) > 0 {
				line = name + " is the subject shown in " + strings.Join(refs, ", ") + "."
			}
			if d.Kind == wizardFL {
				line += " Keep identity consistent with the provided first/last frame(s)."
			}
			line += " " + wiz2Pick(c.Desc, "clear appearance and consistent identity") + "."
			if audio := wiz2Ref(c.Audio); audio != "" {
				line += fmt.Sprintf(" %s voice uses %s as %s.", name, audio, wiz2Pick(c.AudioUse, "timbre reference"))
			}
		}
		steps[i+1] = strings.TrimSpace(line)
	}

	for i := range d.Scenes {
		s := d.Scenes[i]
		if !s.Enabled {
			continue
		}
		name := wiz2SceneName(s, fmt.Sprintf("Scene %d", i+1))
		refs := []string{}
		if ref := wiz2Ref(s.ImageRef); ref != "" {
			refs = append(refs, ref)
		}
		if ref := wiz2Ref(s.VideoRef); ref != "" {
			refs = append(refs, ref)
		}
		var line string
		if zh {
			line = name + " 是环境场景。"
			if len(refs) > 0 {
				line = name + " 是 " + strings.Join(refs, "、") + " 所示的环境。"
			}
			if d.Kind == wizardFL {
				line += " 与提供的首帧/尾帧保持环境一致。"
			}
			line += " " + wiz2Pick(s.Desc, "真实环境与合理实用光源") + "。"
		} else {
			line = name + " is the environment."
			if len(refs) > 0 {
				line = name + " is the environment shown in " + strings.Join(refs, ", ") + "."
			}
			if d.Kind == wizardFL {
				line += " Keep the environment consistent with the provided first/last frame(s)."
			}
			line += " " + wiz2Pick(s.Desc, "realistic environment with practical light sources") + "."
		}
		steps[5+i] = strings.TrimSpace(line)
	}

	steps[7] = wiz2CameraText(d)
	steps[8] = wiz2ActionText(d)
	steps[9] = wiz2DialogueText(d.Dialogue)
	if zh {
		steps[10] = "整体音效：" + wiz2Pick(d.Sound, "自然环境底噪与轻微拟音") + "。"
	} else {
		steps[10] = "Overall sound: " + wiz2Pick(d.Sound, "natural room tone and subtle diegetic effects") + "."
	}
	return steps
}

func newWiz2Section(name string, lines ...string) wiz2Section {
	return wiz2Section{Name: name, Lines: lines}
}

func (s wiz2Section) format() string {
	body := wiz2JoinNonEmpty(s.Lines, "\n\n")
	if body == "" {
		body = "N/A"
	}
	return s.Name + ":\n" + body
}

// buildVideoWizardPrompt emits the official six-section H3 prompt layout.
// Non-empty wizard step snippets are separated by two newlines for readability.
func buildVideoWizardPrompt(d wiz2Data) string {
	steps := wizardStepTexts(d)
	zh := wiz2ZH()

	subjectLines := make([]string, 0, 6)
	for _, i := range []int{1, 2, 3, 4, 5, 6} {
		subjectLines = append(subjectLines, steps[i])
	}

	retention := make([]string, 0, 6)
	for i := range d.Characters {
		if d.Characters[i].Enabled {
			retention = append(retention,
				fmt.Sprintf("%s (throughout [Shot 1]): fully_preserved", wiz2CharName(d.Characters[i], fmt.Sprintf("S%d", i+1))))
		}
	}
	for i := range d.Scenes {
		if d.Scenes[i].Enabled {
			retention = append(retention,
				fmt.Sprintf("%s (throughout [Shot 1]): partially_preserved", wiz2SceneName(d.Scenes[i], fmt.Sprintf("Scene %d", i+1))))
		}
	}
	if len(retention) == 0 {
		retention = append(retention, "<subject> (throughout [Shot 1]): fully_preserved")
	}

	tag := "[reference generation] "
	if d.Kind == wizardFL {
		tag = "[keyframe generation] "
	}
	// Keep step 1 and step 8 as separate readable blocks (blank line between).
	summaryLines := []string{tag + steps[8], steps[0]}

	dialogueLines := wiz2DialogueLines(d.Dialogue)
	detailParts := []string{}
	if len(dialogueLines) > 1 {
		// Multi-line dialogue: split into windowed shots separated by "||".
		// Each window keeps full scene description + action + the current dialogue line,
		// and carries an estimated duration (5 Chinese chars/sec).
		baseScene := wiz2Clean(steps[7])
		baseAction := wiz2Clean(steps[8])
		for i, dl := range dialogueLines {
			secLabel := fmt.Sprintf("%ds", dl.Seconds)
			if zh {
				secLabel = fmt.Sprintf("%d秒", dl.Seconds)
			}
			header := fmt.Sprintf("[Shot %d: %s]", i+1, secLabel)
			parts := []string{header}
			if baseScene != "" {
				parts = append(parts, baseScene)
			}
			if baseAction != "" {
				parts = append(parts, baseAction)
			}
			parts = append(parts, dl.Text)
			detailParts = append(detailParts, strings.Join(parts, "\n"))
		}
		if extra := wiz2Pick(d.Extra, ""); extra != "" {
			if zh {
				detailParts = append(detailParts, "补充细节："+extra)
			} else {
				detailParts = append(detailParts, "Extra details: "+extra)
			}
		}
		detailBody := strings.Join(detailParts, "\n||\n")
		sound := steps[10]
		music := wiz2Pick(d.Music, "N/A")
		sections := []wiz2Section{
			newWiz2Section("subject_definitions", subjectLines...),
			newWiz2Section("summary", summaryLines...),
			newWiz2Section("retention_analysis", retention...),
			newWiz2Section("detailed_description", detailBody),
			newWiz2Section("overall_soundscape", sound),
			newWiz2Section("non_diegetic_music", music),
		}
		formatted := make([]string, 0, len(sections))
		for _, section := range sections {
			formatted = append(formatted, section.format())
		}
		return strings.Join(formatted, "\n\n")
	}

	shotHeader := "[Shot 1]"
	if len(dialogueLines) == 1 {
		secLabel := fmt.Sprintf("%ds", dialogueLines[0].Seconds)
		if zh {
			secLabel = fmt.Sprintf("%d秒", dialogueLines[0].Seconds)
		}
		shotHeader = fmt.Sprintf("[Shot 1: %s]", secLabel)
	}
	detailParts = append(detailParts, shotHeader+" "+steps[7], steps[8])
	if len(dialogueLines) == 1 {
		if zh {
			detailParts = append(detailParts, "台词："+dialogueLines[0].Text)
		} else {
			detailParts = append(detailParts, "Dialogue: "+dialogueLines[0].Text)
		}
	} else if dialogue := wiz2Clean(steps[9]); dialogue != "" {
		if zh {
			detailParts = append(detailParts, "台词："+dialogue)
		} else {
			detailParts = append(detailParts, "Dialogue: "+dialogue)
		}
	}
	if extra := wiz2Pick(d.Extra, ""); extra != "" {
		if zh {
			detailParts = append(detailParts, "补充细节："+extra)
		} else {
			detailParts = append(detailParts, "Extra details: "+extra)
		}
	}

	sound := steps[10]
	music := wiz2Pick(d.Music, "N/A")

	sections := []wiz2Section{
		newWiz2Section("subject_definitions", subjectLines...),
		newWiz2Section("summary", summaryLines...),
		newWiz2Section("retention_analysis", retention...),
		newWiz2Section("detailed_description", detailParts...),
		newWiz2Section("overall_soundscape", sound),
		newWiz2Section("non_diegetic_music", music),
	}

	formatted := make([]string, 0, len(sections))
	for _, section := range sections {
		formatted = append(formatted, section.format())
	}
	return strings.Join(formatted, "\n\n")
}
