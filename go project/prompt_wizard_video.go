package main

import (
	"fmt"
	"strings"

	"github.com/lxn/walk"
)

// buildVideoWizard wires the 11-step ref/FL video wizard into the walk UI.
// The generated prompt is produced by the walk-independent builder in
// prompt_wizard_data.go so the layout can be unit-tested without a GUI.
//
// Steps: 1 production/style, 2-5 characters S1-S4, 6-7 scenes, 8 camera or
// animation style, 9 per-character action/micro-expression, 10 dialogue with
// a 5-chars/sec timing estimate, 11 soundscape/music/extras.
func (a *App) buildVideoWizard(w *promptWizard, host walk.Container) {
	d := wiz2Data{Kind: w.kind}
	skipLabel := L("跳过", "Skip")

	// Step 1: production type / work style.
	p1 := w.addStep(
		L("第 1 步：作品类型与风格", "Step 1: Production type & style"),
		L("先定义这是什么作品、整体风格与补充风格说明。", "Define the production type, overall style and extra style notes."),
		L("这一步会写入 summary 的 production/style 说明。", "This step feeds the summary production/style notes."))
	r1, _ := wizardLabelRow(p1, L("作品", "Production"), 70)
	workType := newWizardCombo(r1, []string{
		L("摄影作品", "photographic work"),
		L("手绘美术作品", "hand-drawn artwork"),
		L("横屏影视作品", "landscape film"),
		L("横屏三维动画", "landscape 3D animation"),
		L("横屏二维动画", "landscape 2D animation"),
	}, 170)
	newFixedDarkText(r1, L("风格", "Style"), 34)
	style := newWizardCombo(r1, []string{
		L("写实", "realistic"),
		L("夸张", "exaggerated"),
		L("日漫", "anime"),
		L("美漫", "comic"),
		L("中式漫画", "Chinese comic"),
	}, 110)
	r1b, _ := wizardLabelRow(p1, L("补充风格", "Style+"), 70)
	styleExtra := newWizardLine(r1b, 0)

	// Steps 2-5: characters S1-S4.
	type characterPage struct {
		enabled  *walk.ComboBox
		name     *walk.LineEdit
		refA     *walk.ComboBox
		refB     *walk.ComboBox
		audio    *walk.ComboBox
		audioUse *walk.ComboBox
		desc     *walk.LineEdit
	}
	charPages := make([]*characterPage, 4)
	for i := 0; i < 4; i++ {
		nameDefault := fmt.Sprintf("S%d", i+1)
		p := w.addStep(
			fmt.Sprintf(L("第 %d 步：角色 %s", "Step %d: character %s"), i+2, nameDefault),
			L("设置角色启用状态、参考图、参考语音用途与描述。", "Set whether the character is enabled, reference images, audio role and description."),
			L("参考图编号对应素材区已填顺序；跳过则不写入提示词。", "Picture numbers follow filled reference slots; skipping omits this character."))
		c := &characterPage{}
		r, _ := wizardLabelRow(p, L("角色", "Character"), 70)
		newFixedDarkText(r, L("启用", "Enable"), 34)
		c.enabled = newWizardCombo(r, []string{L("启用", "Enable"), skipLabel}, 90)
		if i == 0 {
			_ = c.enabled.SetCurrentIndex(0)
		} else {
			_ = c.enabled.SetCurrentIndex(1)
		}
		newFixedDarkText(r, L("名称", "Name"), 34)
		c.name = newWizardLine(r, 70)
		_ = c.name.SetText(nameDefault)
		newFixedDarkText(r, L("参考图A", "Ref A"), 44)
		c.refA = newWizardCombo(r, wizardRefOptions(), 90)
		newFixedDarkText(r, L("参考图B", "Ref B"), 44)
		c.refB = newWizardCombo(r, wizardRefOptions(), 90)
		rr, _ := wizardLabelRow(p, L("语音", "Voice"), 70)
		newFixedDarkText(rr, L("参考音频", "Audio"), 44)
		c.audio = newWizardCombo(rr, wizardAudioOptions(), 86)
		newFixedDarkText(rr, L("用途", "Use"), 30)
		c.audioUse = newWizardCombo(rr, wizardVoiceUseOptions(), 150)
		rd, _ := wizardLabelRow(p, L("描述", "Description"), 70)
		c.desc = newWizardLine(rd, 0)
		charPages[i] = c
	}

	// Steps 6-7: scenes.
	type scenePage struct {
		enabled  *walk.ComboBox
		name     *walk.LineEdit
		imageRef *walk.ComboBox
		videoRef *walk.ComboBox
		desc     *walk.LineEdit
	}
	scenePages := make([]*scenePage, 2)
	for i := 0; i < 2; i++ {
		nameDefault := fmt.Sprintf("Scene %d", i+1)
		p := w.addStep(
			fmt.Sprintf(L("第 %d 步：%s", "Step %d: %s"), i+6, nameDefault),
			L("设置场景启用状态、参考图、参考视频与描述。", "Set whether the scene is enabled, reference image/video and description."),
			L("视频参考使用 <Video N>；无参考图/视频就选 none。", "Use <Video N> for video references; keep none when unused."))
		s := &scenePage{}
		r, _ := wizardLabelRow(p, L("场景", "Scene"), 70)
		newFixedDarkText(r, L("启用", "Enable"), 34)
		s.enabled = newWizardCombo(r, []string{L("启用", "Enable"), skipLabel}, 90)
		if i == 0 {
			_ = s.enabled.SetCurrentIndex(0)
		} else {
			_ = s.enabled.SetCurrentIndex(1)
		}
		newFixedDarkText(r, L("名称", "Name"), 34)
		s.name = newWizardLine(r, 80)
		_ = s.name.SetText(nameDefault)
		newFixedDarkText(r, L("参考图", "Image"), 40)
		s.imageRef = newWizardCombo(r, wizardRefOptions(), 90)
		newFixedDarkText(r, L("参考视频", "Video"), 40)
		s.videoRef = newWizardCombo(r, wizardVideoOptions(), 90)
		rd, _ := wizardLabelRow(p, L("描述", "Description"), 70)
		s.desc = newWizardLine(rd, 0)
		scenePages[i] = s
	}

	// Step 8: camera or animation style.
	p8 := w.addStep(
		L("第 8 步：摄影/动画风格", "Step 8: camera / animation style"),
		L("选择实拍摄影参数或动画风格补充。", "Choose live-action camera parameters or animation style notes."),
		L("切换模式会启用对应行：实拍=灯光参数，动画=动画风格参数。", "Switching Mode enables the matching row: live-action = Light, animation = Anime."))
	ra, _ := wizardLabelRow(p8, L("模式", "Mode"), 70)
	cameraMode := newWizardCombo(ra, []string{L("实拍摄影", "live-action"), L("动画风格", "animation")}, 110)
	newFixedDarkText(ra, L("景别", "Size"), 34)
	shotSize := newWizardEditableCombo(ra, []string{
		L("特写", "close-up"), L("近景", "close shot"), L("中近景", "medium close-up"), L("中景", "medium shot"),
		L("中远景", "medium long shot"), L("全景", "full shot"), L("远景", "long shot"), L("大远景", "extreme long shot"),
	}, 130)
	_ = shotSize.SetCurrentIndex(3)
	newFixedDarkText(ra, L("机位", "Angle"), 34)
	angle := newWizardEditableCombo(ra, []string{
		L("平视", "eye-level"), L("俯拍", "high angle"), L("仰拍", "low angle"), L("鸟瞰/俯视", "bird's-eye/top-down"),
		L("低机位", "low camera height"), L("过肩", "over-the-shoulder"), L("侧面", "side view"), L("背面", "back view"), L("四分之三侧", "three-quarter view"),
	}, 140)
	rb, _ := wizardLabelRow(p8, L("镜头", "Lens"), 70)
	newFixedDarkText(rb, L("高度", "Height"), 34)
	cameraHeight := newWizardEditableCombo(rb, []string{
		L("站立高度", "standing camera height"), L("坐姿高度", "seated camera height"), L("低机位", "low camera height"), L("高机位", "high camera height"), L("无人机高度", "drone height"), L("手持高度", "handheld height"),
	}, 130)
	newFixedDarkText(rb, L("镜头", "Lens"), 34)
	lens := newWizardEditableCombo(rb, []string{
		L("24mm 广角", "24mm wide"), L("35mm 纪实", "35mm documentary"), L("50mm 标准", "50mm standard"), L("85mm 人像", "85mm portrait"), L("长焦压缩", "telephoto compression"), L("微距", "macro"), L("变形宽银幕感", "anamorphic feel"),
	}, 130)
	_ = lens.SetCurrentIndex(2)
	newFixedDarkText(rb, L("景深", "DOF"), 34)
	depth := newWizardEditableCombo(rb, []string{
		L("深焦", "deep focus"), L("浅景深", "shallow depth of field"), L("转焦", "rack focus"), L("移轴微缩", "tilt-shift miniature"), L("柔和背景虚化", "soft background blur"),
	}, 130)
	rm, _ := wizardLabelRow(p8, L("运镜", "Move"), 70)
	newFixedDarkText(rm, L("运镜方式", "Movement"), 52)
	movement := newWizardEditableCombo(rm, []string{
		L("固定镜头", "static shot"),
		L("推镜头", "push in"),
		L("拉镜头", "pull out"),
		L("摇镜头", "pan"),
		L("移镜头", "truck"),
		L("跟拍", "tracking shot"),
		L("环绕", "orbit"),
		L("手持", "handheld"),
		L("升降", "crane"),
		L("变焦", "zoom"),
		L("希区柯克变焦", "dolly zoom"),
	}, 160)
	_, _ = walk.NewHSpacer(rm)
	rc, _ := wizardLabelRow(p8, L("灯光", "Light"), 70)
	newFixedDarkText(rc, L("影调", "Tone"), 34)
	tone := newWizardLine(rc, 180)
	_ = tone.SetText("natural tonal range")
	newFixedDarkText(rc, L("主光", "Key"), 34)
	keyLight := newWizardLine(rc, 180)
	_ = keyLight.SetText("window light")
	newFixedDarkText(rc, L("光型", "Form"), 34)
	lightForm := newWizardLine(rc, 180)
	_ = lightForm.SetText("front-side 45°")
	_, _ = walk.NewHSpacer(rc)
	rd8, _ := wizardLabelRow(p8, L("动画", "Anime"), 70)
	newFixedDarkText(rd8, L("线描", "Line"), 34)
	lineArt := newWizardLine(rd8, 180)
	_ = lineArt.SetText("clean line art")
	newFixedDarkText(rd8, L("涂色", "Fill"), 34)
	colorFill := newWizardLine(rd8, 180)
	_ = colorFill.SetText("even color fill")
	newFixedDarkText(rd8, L("色彩", "Color"), 34)
	palette := newWizardLine(rd8, 180)
	_ = palette.SetText("soft cinematic palette")
	_, _ = walk.NewHSpacer(rd8)
	re8, _ := wizardLabelRow(p8, L("补充", "Extra"), 70)
	animeExtra := newWizardLine(re8, 0)
	_ = animeExtra.SetText("smooth motion and stylized background")

	// Only one style family is active for a given mode: live-action uses the
	// lighting row, animation uses the anime rows. Enabled fields remain editable.
	syncCameraMode := func() {
		live := cameraMode.CurrentIndex() == 0
		rc.SetEnabled(live)
		for _, le := range []*walk.LineEdit{tone, keyLight, lightForm} {
			le.SetEnabled(live)
		}
		rd8.SetEnabled(!live)
		re8.SetEnabled(!live)
		for _, le := range []*walk.LineEdit{lineArt, colorFill, palette, animeExtra} {
			le.SetEnabled(!live)
		}
	}
	cameraMode.CurrentIndexChanged().Attach(syncCameraMode)
	syncCameraMode()

	// Step 9: per-character action / micro-expression (single page, S1-S4).
	type actionPage struct {
		ref  *walk.ComboBox
		opt  *walk.ComboBox
		text *walk.LineEdit
		expr *walk.ComboBox
	}
	actionPages := make([]*actionPage, 4)
	p9 := w.addStep(
		L("第 9 步：演员动作与微表情", "Step 9: actor action & micro-expression"),
		L("为 S1-S4 填写动作链、参考图与微表情；角色已跳过时可留空。", "Set action chain, reference image and micro-expression for S1-S4; leave skipped characters empty."),
		L("每个角色一行：动作参考图 + 动作选项 + 动作描述 + 微表情。", "One row per character: action ref + action option + action text + micro-expression."))
	for i := 0; i < 4; i++ {
		ap := &actionPage{}
		r, _ := wizardLabelRow(p9, fmt.Sprintf("S%d", i+1), 70)
		newFixedDarkText(r, L("动作图", "Ref"), 40)
		ap.ref = newWizardCombo(r, wizardRefOptions(), 86)
		newFixedDarkText(r, L("动作", "Move"), 30)
		ap.opt = newWizardCombo(r, []string{
			"", L("站起", "stands up"), L("向前走", "walks forward"), L("转身", "turns around"), L("伸手", "reaches out"), L("拿起物品", "picks up object"), L("坐下", "sits down"), L("看向镜头", "looks at camera"), L("做手势", "gestures"), L("跑步", "runs"), L("点头", "nods"), L("摇头", "shakes head"),
		}, 110)
		newFixedDarkText(r, L("微表情", "Expr"), 36)
		ap.expr = newWizardCombo(r, []string{
			"", L("平静", "neutral"), L("微笑", "smile"), L("皱眉", "frown"), L("惊讶", "surprise"), L("专注", "focused"), L("冷静", "calm"), L("担忧", "worried"), L("兴奋", "excited"), L("严肃", "serious"), L("温柔", "tender"),
		}, 90)
		rt, _ := wizardLabelRow(p9, L("动作描述", "Action+"), 70)
		ap.text = newWizardLine(rt, 0)
		actionPages[i] = ap
	}

	// Step 10: dialogue with a live timing estimate.
	p10 := w.addStep(
		L("第 10 步：台词", "Step 10: dialogue"),
		L("填写说话人、语种与文本；系统按 5 字/秒估算时长。", "Enter speaker, language and text; duration is estimated at 5 characters/second."),
		L("超过 15 秒会给出超时提醒，但仍允许提交。", "Over 15 seconds shows a warning but submission is still allowed."))
	r10, _ := wizardLabelRow(p10, L("台词", "Dialogue"), 70)
	newFixedDarkText(r10, L("说话人", "Speaker"), 40)
	speaker := newWizardCombo(r10, []string{"S1", "S2", "S3", "S4"}, 70)
	newFixedDarkText(r10, L("语种", "Lang"), 34)
	language := newWizardCombo(r10, []string{"Chinese", "English", "Japanese", "Korean", "Spanish", "French", "German"}, 110)
	dialogueText := newMultiText(p10, 120)
	countLabel := newDarkText(p10, "")
	timeLabel := newDarkText(p10, "")
	updateTiming := func() {
		chars, seconds, overlong := dialogueTiming(dialogueText.Text())
		_ = countLabel.SetText(fmt.Sprintf(L("字数：%d", "Characters: %d"), chars))
		if chars == 0 {
			_ = timeLabel.SetText("")
			return
		}
		text := fmt.Sprintf(L("预计时长：%d 秒（按 5 字/秒）", "Estimated duration: %d seconds (5 chars/sec)"), seconds)
		if overlong {
			text += L("；超过 15 秒，建议拆分或精简", "; over 15 seconds, consider splitting or trimming")
			timeLabel.SetTextColor(walk.RGB(220, 120, 120))
		} else {
			timeLabel.SetTextColor(walk.RGB(170, 176, 184))
		}
		_ = timeLabel.SetText(text)
	}
	updateTiming()
	dialogueText.TextChanged().Attach(updateTiming)

	// Step 11: soundscape / music / extras.
	p11 := w.addStep(
		L("第 11 步：音效/配乐/补充", "Step 11: sound / music / extras"),
		L("填写环境声、配乐与补充细节。", "Fill soundscape, music and extra details."),
		L("无配乐请保留 N/A；补充细节会写入 detailed_description。", "Keep N/A when there is no music; extras feed detailed_description."))
	rSound, _ := wizardLabelRow(p11, L("环境声", "Sound"), 70)
	sound := newWizardLine(rSound, 0)
	_ = sound.SetText(L("自然环境底噪与轻微拟音", "natural room tone and subtle diegetic effects"))
	rMusic, _ := wizardLabelRow(p11, L("配乐/BGM", "Music/BGM"), 70)
	music := newWizardLine(rMusic, 0)
	_ = music.SetText("N/A")
	rExtra, _ := wizardLabelRow(p11, L("补充", "Extra"), 70)
	extra := newMultiText(rExtra, 90)

	w.onSkip = func(i int) {
		switch {
		case i >= 1 && i <= 4:
			c := charPages[i-1]
			_ = c.enabled.SetCurrentIndex(1)
			_ = c.refA.SetCurrentIndex(0)
			_ = c.refB.SetCurrentIndex(0)
			_ = c.audio.SetCurrentIndex(0)
			_ = c.audioUse.SetCurrentIndex(0)
			_ = c.desc.SetText("")
		case i == 5 || i == 6:
			s := scenePages[i-5]
			_ = s.enabled.SetCurrentIndex(1)
			_ = s.imageRef.SetCurrentIndex(0)
			_ = s.videoRef.SetCurrentIndex(0)
			_ = s.desc.SetText("")
		case i == 8:
			for _, ap := range actionPages {
				_ = ap.ref.SetCurrentIndex(0)
				_ = ap.opt.SetCurrentIndex(0)
				_ = ap.expr.SetCurrentIndex(0)
				_ = ap.text.SetText("")
			}
		case i == 9:
			_ = dialogueText.SetText("")
			updateTiming()
		}
	}

	w.onGen = func() {
		if !wizardConfirmReplace(w.te) {
			return
		}
		d.WorkType = wizardComboText(workType)
		d.Style = wizardComboText(style)
		d.StyleExtra = wizardLineText(styleExtra)

		for i := 0; i < 4; i++ {
			c := charPages[i]
			ap := actionPages[i]
			d.Characters[i] = wiz2Character{
				Enabled:    wizardComboText(c.enabled) != skipLabel,
				Name:       wizardLineText(c.name),
				Desc:       wizardLineText(c.desc),
				RefA:       wizardComboText(c.refA),
				RefB:       wizardComboText(c.refB),
				Audio:      wizardComboText(c.audio),
				AudioUse:   wizardComboText(c.audioUse),
				ActionRef:  wizardComboText(ap.ref),
				ActionOpt:  wizardComboText(ap.opt),
				ActionText: wizardLineText(ap.text),
				Expression: wizardComboText(ap.expr),
			}
		}

		for i := 0; i < 2; i++ {
			s := scenePages[i]
			d.Scenes[i] = wiz2Scene{
				Enabled:  wizardComboText(s.enabled) != skipLabel,
				Name:     wizardLineText(s.name),
				Desc:     wizardLineText(s.desc),
				ImageRef: wizardComboText(s.imageRef),
				VideoRef: wizardComboText(s.videoRef),
			}
		}

		d.Camera = wiz2Camera{
			Mode:         wizardComboText(cameraMode),
			ShotSize:     wizardComboText(shotSize),
			Angle:        wizardComboText(angle),
			Movement:     wizardComboText(movement),
			Tonality:     wizardLineText(tone),
			KeyLight:     wizardLineText(keyLight),
			LightForm:    wizardLineText(lightForm),
			CameraHeight: wizardComboText(cameraHeight),
			Lens:         wizardComboText(lens),
			DepthOfField: wizardComboText(depth),
			LineArt:      wizardLineText(lineArt),
			ColorFill:    wizardLineText(colorFill),
			Palette:      wizardLineText(palette),
			AnimeExtra:   wizardLineText(animeExtra),
		}

		d.Dialogue = wiz2Dialogue{
			Speaker:  wizardComboText(speaker),
			Language: wizardComboText(language),
			Text:     wizardTextEditText(dialogueText),
		}
		d.Sound = wizardLineText(sound)
		d.Music = wizardLineText(music)
		d.Extra = wizardTextEditText(extra)

		out := buildVideoWizardPrompt(d)
		out = strings.ReplaceAll(strings.ReplaceAll(out, "\r\n", "\n"), "\n", "\r\n")
		_ = w.te.SetText(out)
		w.dlg.Accept()
	}
}

func wizardVideoOptions() []string {
	return []string{"none", "<Video 1>", "<Video 2>", "<Video 3>", "<Video 4>", "<Video 5>"}
}
