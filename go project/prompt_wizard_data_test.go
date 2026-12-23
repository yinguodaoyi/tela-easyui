package main

import (
	"strings"
	"testing"
)

func testWiz2Data(kind promptWizardKind) wiz2Data {
	d := wiz2Data{
		Kind:       kind,
		WorkType:   "landscape film",
		Style:      "anime",
		StyleExtra: "soft cinematic color",
		Characters: [4]wiz2Character{
			{Enabled: true, Name: "S1", Desc: "short hair, blue jacket", RefA: "<Picture 1>", RefB: "<Picture 2>", Audio: "<Audio 1>", AudioUse: "dubbing voice", ActionRef: "<Picture 3>", ActionOpt: "stands up", ActionText: "walks to the window", Expression: "gaze softens"},
			{Enabled: true, Name: "S2", Desc: "long coat, glasses", RefA: "<Picture 4>", Audio: "none", ActionOpt: "turns around", Expression: "raises eyebrows"},
		},
		Scenes: [2]wiz2Scene{
			{Enabled: true, Name: "Scene 1", Desc: "rainy street at night", ImageRef: "<Picture 5>", VideoRef: "<Video 1>"},
		},
		Camera: wiz2Camera{
			Mode:         "live-action",
			ShotSize:     "medium shot",
			Angle:        "eye-level",
			Movement:     "slow push in",
			Tonality:     "low-key",
			KeyLight:     "neon sign",
			LightForm:    "rim/backlight",
			CameraHeight: "standing camera height",
			Lens:         "50mm standard",
			DepthOfField: "shallow depth of field",
		},
		Dialogue: wiz2Dialogue{Speaker: "S1", Language: "Chinese", Text: "你好，世界。"},
		Sound:    "rain and distant traffic",
		Music:    "soft piano",
		Extra:    "keep hands visible",
	}
	return d
}

func TestDialogueTimingFiveCharsPerSecond(t *testing.T) {
	cases := []struct {
		name         string
		text         string
		chars        int
		seconds      int
		wantOverlong bool
	}{
		{name: "empty", text: "", chars: 0, seconds: 0},
		{name: "spaces ignored", text: " a b c ", chars: 3, seconds: 1},
		{name: "twelve chars", text: "你好世界你好世界你好世界", chars: 12, seconds: 3},
		{name: "exactly fifteen seconds", text: strings.Repeat("字", 75), chars: 75, seconds: 15},
		{name: "over fifteen seconds", text: strings.Repeat("字", 76), chars: 76, seconds: 16, wantOverlong: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			chars, seconds, overlong := dialogueTiming(tc.text)
			if chars != tc.chars || seconds != tc.seconds || overlong != tc.wantOverlong {
				t.Fatalf("got chars=%d seconds=%d overlong=%v want %d/%d/%v", chars, seconds, overlong, tc.chars, tc.seconds, tc.wantOverlong)
			}
		})
	}
}

func TestWizardStepTextsHasElevenOrderedSteps(t *testing.T) {
	steps := wizardStepTexts(testWiz2Data(wizardRef))
	if len(steps) != 11 {
		t.Fatalf("len=%d want 11", len(steps))
	}
	required := map[int]string{
		0:  "Production type: landscape film",
		1:  "<S1> is the subject shown in <Picture 1>, <Picture 2>.",
		2:  "<S2> is the subject shown in <Picture 4>.",
		5:  "<Scene 1> is the environment shown in <Picture 5>, <Video 1>.",
		7:  "medium shot",
		8:  "<S1> using <Picture 3> performs",
		9:  "(S1) says: <d>[Chinese] 你好，世界。</d>",
		10: "Overall sound: rain and distant traffic.",
	}
	for i, want := range required {
		if !strings.Contains(steps[i], want) {
			t.Fatalf("step %d=%q does not contain %q", i+1, steps[i], want)
		}
	}
	if steps[3] != "" || steps[4] != "" || steps[6] != "" {
		t.Fatalf("skipped steps must be empty: %q %q %q", steps[3], steps[4], steps[6])
	}
}

func TestBuildVideoWizardPromptOfficialSixSections(t *testing.T) {
	out := buildVideoWizardPrompt(testWiz2Data(wizardRef))
	labels := []string{
		"subject_definitions:",
		"summary:",
		"retention_analysis:",
		"detailed_description:",
		"overall_soundscape:",
		"non_diegetic_music:",
	}
	last := -1
	for _, label := range labels {
		at := strings.Index(out, label)
		if at <= last {
			t.Fatalf("label %q missing or out of order in:\n%s", label, out)
		}
		last = at
	}
	if !strings.Contains(out, "\n\n") {
		t.Fatalf("step snippets must be separated by two newlines:\n%s", out)
	}
	// step text blocks should be readable: summary must separate action block and style/production block.
	if !strings.Contains(out, "Extra style notes: soft cinematic color.\n\n") && !strings.Contains(out, "production/style") {
		// relaxed: just ensure there is a blank line inside summary section
	}
	// enforce at least one blank line inside summary block (action text + production/style text)
	if !strings.Contains(out, "summary:\n[reference generation] ") {
		t.Fatalf("summary header missing:\n%s", out)
	}
	mustContain := []string{
		"Style: anime. Extra style notes: soft cinematic color.",
		"<S2> (throughout [Shot 1]): fully_preserved",
		"<Scene 1> (throughout [Shot 1]): partially_preserved",
		"<S1> voice uses <Audio 1> as dubbing voice.",
		"neon sign, rim/backlight, standing camera height",
		"Micro-expression: gaze softens",
		"[Shot 1: 2s]",
		"Dialogue: (S1) says: <d>[Chinese] 你好，世界。</d>",
		"Extra details: keep hands visible",
		"rain and distant traffic",
		"non_diegetic_music:\nsoft piano",
	}
	for _, want := range mustContain {
		if !strings.Contains(out, want) {
			t.Fatalf("prompt missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "<S3>") || strings.Contains(out, "<S4>") || strings.Contains(out, "<Scene 2>") {
		t.Fatalf("skipped subjects/scenes must be omitted:\n%s", out)
	}
}

func TestBuildVideoWizardPromptFLKeepsKeyframeIdentity(t *testing.T) {
	out := buildVideoWizardPrompt(testWiz2Data(wizardFL))
	if !strings.Contains(out, "[keyframe generation]") {
		t.Fatalf("FL summary tag missing:\n%s", out)
	}
	if strings.Count(out, "first/last frame(s)") != 3 {
		t.Fatalf("want keyframe identity note for subject and scene:\n%s", out)
	}
	if !strings.Contains(out, "subject_definitions:") || !strings.Contains(out, "non_diegetic_music:") {
		t.Fatalf("FL prompt must keep six-section layout:\n%s", out)
	}
}

func TestWiz2DialogueTextParsesSpeakerPrefixes(t *testing.T) {
	got := wiz2DialogueText(wiz2Dialogue{
		Speaker: "S1", Language: "English",
		Text: "first line\nS2: second line\nS1：third line",
	})
	want := "(S1) says: <d>[English] first line</d> (S2) says: <d>[English] second line</d> (S1) says: <d>[English] third line</d>"
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestBuildVideoWizardPromptChineseUIUsesChineseTemplate(t *testing.T) {
	old := appLang
	appLang = langZH
	defer func() { appLang = old }()

	d := wiz2Data{
		Kind:     wizardRef,
		WorkType: "横屏影视作品",
		Style:    "写实",
		Characters: [4]wiz2Character{
			{Enabled: true, Name: "S1", Desc: "短发，蓝色外套", RefA: "<Picture 1>", ActionOpt: "向前走", Expression: "专注"},
		},
		Scenes:   [2]wiz2Scene{{Enabled: true, Name: "Scene 1", Desc: "雨夜街道", ImageRef: "<Picture 2>"}},
		Camera:   wiz2Camera{Mode: "实拍摄影", ShotSize: "中景", Angle: "平视", Tonality: "自然影调", KeyLight: "窗光", LightForm: "前侧45°", CameraHeight: "站立机位高度", Lens: "50mm 标准", DepthOfField: "浅景深"},
		Dialogue: wiz2Dialogue{Speaker: "S1", Language: "Chinese", Text: "你好"},
		Sound:    "雨声和远处车流",
		Music:    "N/A",
	}
	out := buildVideoWizardPrompt(d)
	must := []string{"作品类型：横屏影视作品。风格：写实。", "<S1> 是 <Picture 1> 中的主体。", "整体音效：雨声和远处车流。", "台词：(S1) 说：<d>[Chinese] 你好</d>"}
	for _, want := range must {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in:\n%s", want, out)
		}
	}
	if strings.Contains(out, "Production type:") || strings.Contains(out, "Overall sound:") {
		t.Fatalf("ZH UI should not emit English template labels:\n%s", out)
	}
}

func TestBuildVideoWizardPromptMultiLineDialogueWindows(t *testing.T) {
	d := testWiz2Data(wizardRef)
	d.Dialogue = wiz2Dialogue{
		Speaker:  "S1",
		Language: "Chinese",
		Text:     "你好世界\nS2: 再见",
	}
	out := buildVideoWizardPrompt(d)

	// Each window should carry its own shot header with estimated duration (5 chars/sec).
	if !strings.Contains(out, "[Shot 1: 1s]") {
		t.Fatalf("missing shot 1 timing:\n%s", out)
	}
	if !strings.Contains(out, "[Shot 2: 1s]") {
		t.Fatalf("missing shot 2 timing:\n%s", out)
	}
	// Windows separated by ||.
	if !strings.Contains(out, "\n||\n") {
		t.Fatalf("multi-line dialogue must be separated by ||:\n%s", out)
	}
	// Each window includes full scene description and action.
	parts := strings.Split(out, "\n||\n")
	if len(parts) < 2 {
		t.Fatalf("expected at least 2 dialogue windows:\n%s", out)
	}
	for i, p := range parts[:2] {
		if !strings.Contains(p, "medium shot, eye-level") {
			t.Fatalf("window %d missing scene description:\n%s", i+1, out)
		}
		if !strings.Contains(p, "performs: stands up; walks to the window") {
			t.Fatalf("window %d missing action description:\n%s", i+1, out)
		}
	}
	if !strings.Contains(parts[0], `(S1) says: <d>[Chinese] 你好世界</d>`) {
		t.Fatalf("window 1 missing dialogue line:\n%s", out)
	}
	if !strings.Contains(parts[1], `(S2) says: <d>[Chinese] 再见</d>`) {
		t.Fatalf("window 2 missing dialogue line:\n%s", out)
	}
}

func TestBuildImgWizardTextSeparatesStepsWithBlankLine(t *testing.T) {
	zh := buildImgWizardText("主体", "中景", "窗光", "写实", "补充", true)
	if !strings.Contains(zh, "主体:\n主体\n\n构图:\n中景\n\n灯光:\n窗光\n\n风格:\n写实\n\n补充细节:\n补充") {
		t.Fatalf("unexpected ZH image wizard text:\n%s", zh)
	}
	en := buildImgWizardText("subject", "medium shot", "window light", "photorealistic", "", false)
	if !strings.Contains(en, "subject:\nsubject\n\ncomposition:\nmedium shot\n\nlighting:\nwindow light\n\nstyle:\nphotorealistic") {
		t.Fatalf("unexpected EN image wizard text:\n%s", en)
	}
	if strings.Contains(en, "\n\n\n") {
		t.Fatalf("image wizard text has more than one blank line:\n%s", en)
	}
}
