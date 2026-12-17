package main

import (
	"fmt"
	"strings"

	"github.com/lxn/walk"
)

const refSlotCount = 5

const (
	refPromptHintZH = "标签按已填写顺序编号：图片 <Picture N>、视频 <Video N>、音频 <Audio N>。\n人物说话要写 (S1) + <d>[English] ...</d>，语速约 2–3 词/秒。"
	refPromptHintEN = "Tags follow the filled order: images <Picture N>, videos <Video N>, audio <Audio N>.\nSpoken lines use (S1) + <d>[English] ...</d> at roughly 2–3 words per second."
	flPromptHintZH  = "首帧/尾帧是不带标签的关键帧，提示词里不要写 <Picture 1>。\n首帧、尾帧都留空时就是纯文生视频。"
	flPromptHintEN  = "First/last frames are untagged keyframes; do not write <Picture 1> in the prompt.\nLeave both empty for pure text-to-video."
	imgPromptHintZH = "图片提示词：主体 → 构图/景别 → 光线 → 风格与细节。\n有参考图时用 <Picture 1> 指代，输出为单张 PNG。"
	imgPromptHintEN = "Image prompt: subject → composition/shot → lighting → style and detail.\nUse <Picture 1> for references; the output is a single PNG."
)

const imgPromptTemplateZH = `subject:
<画面中呈现什么；使用参考图时，说明来自 <Picture 1> 的人物或物体，以及需要保留的特征>

composition:
<景别、相机角度、镜头感，以及主体在画面中的位置>

lighting:
<具体光源、光线质感与方向、时间段>

style:
<媒介与色彩、细节程度、氛围；避免文字和水印>`

const imgPromptTemplateEN = `subject:
<what is shown; when a reference is used: the person/object from <Picture 1>, with the details worth keeping>

composition:
<shot size, camera angle, lens feel, where the subject sits in the frame>

lighting:
<concrete light source, quality and direction, time of day>

style:
<medium and palette, level of detail, mood; avoid text and watermarks>`

const refPromptTemplateZH = `subject_definitions:
<Subject 1> 是 <Picture 1> 中的人物。<脸部、头发、体型、服装和辨识特征>
<Scene 1> 是 <Picture 2> 中的环境。<地点、时间和实际光源>

summary:
[reference generation] <用一段话描述发生的事情、发展过程和最终状态。>

retention_analysis:
<Subject 1> (throughout [Shot 1]): fully_preserved
<Scene 1> (throughout [Shot 1]): partially_preserved

detailed_description:
[Shot 1] <景别和相机位置>，<开始状态>，然后 <动作链：触发、加速、接触、物理反馈、稳定姿势>，同时相机 <运动方式、方向、速度，以及跟随对象>。Lighting: <具体光源和质感>。<如果有人说话：(S1) says warmly: <d>[Chinese] 在此填写台词。</d>>

overall_soundscape:
<环境底噪、脚步、衣物摩擦、近距离收音感和场景内音效>

non_diegetic_music:
N/A`

const refPromptTemplateEN = `subject_definitions:
<Subject 1> is the person shown in <Picture 1>. <face, hair, body type, clothing, distinguishing details>
<Scene 1> is the environment shown in <Picture 2>. <location, time of day, practical light sources>

summary:
[reference generation] <one paragraph: what happens, how it develops, and the final state.>

retention_analysis:
<Subject 1> (throughout [Shot 1]): fully_preserved
<Scene 1> (throughout [Shot 1]): partially_preserved

detailed_description:
[Shot 1] <shot size and camera position>, <starting state>, then <action chain: trigger, acceleration, contact, physical feedback, settling pose>, while the camera <move + direction + speed + subject followed>. Lighting: <concrete source and quality>. <If someone speaks: (S1) says warmly: <d>[English] exact words here.</d>>

overall_soundscape:
<room tone, footsteps, cloth rustle, close microphone presence, diegetic effects>

non_diegetic_music:
N/A`

const flPromptTemplateZH = `[Shot 1] <景别和相机位置>，<开始状态>，相机 <运动方式、方向和速度>，同时 <主体动作链及物理反馈>。Lighting: <具体光源和质感>。<如果有人说话：(S1) says: <d>[Chinese] 在此填写台词。</d>> Overall sound: <环境底噪和场景内音效>。`

const flPromptTemplateEN = `[Shot 1] <shot size and camera position>, <starting state>, the camera <move + direction + speed> as <subject action chain with physical feedback>. Lighting: <concrete light source and quality>. <If someone speaks: (S1) says: <d>[English] exact words here.</d>> Overall sound: <ambient tone and diegetic sounds>.`

// mediaPanel holds the five optional reference cards of each media type.
type mediaPanel struct {
	tabButtons []*walk.PushButton
	tabPages   []*walk.Composite
	tabIndex   int
	images     []*mediaTile
	videos     []*mediaTile
	audios     []*mediaTile
}

type RefPanel struct {
	mediaPanel
	page   *walk.Composite
	prompt *walk.TextEdit
}

type FLPanel struct {
	mediaPanel
	page       *walk.Composite
	firstFrame *mediaTile
	lastFrame  *mediaTile
	prompt     *walk.TextEdit
}

// ImgPanel is the still-image tab: reference pictures plus a prompt. A still
// is a single-frame render, so there are no length or audio controls here.
type ImgPanel struct {
	page      *walk.Composite
	tabButton *walk.PushButton
	tiles     []*mediaTile
	prompt    *walk.TextEdit
}

func newRefPanel(a *App, parent walk.Container) *RefPanel {
	p := &RefPanel{}
	page := a.newWorkflowPage(parent, modeRef)
	p.page = page

	refBox, _ := a.newAccentGroup(page, L("参考素材（点卡片选择文件，或把文件拖进窗口；留空表示不提供）",
		"References (click a card to pick a file, or drag files in; leave empty to omit)"))
	a.buildMediaTabs(refBox, &p.mediaPanel)
	_ = refBox.SetMinMaxSize(walk.Size{}, walk.Size{Height: 216})

	prBox, prLayout := a.newAccentGroup(page, L("提示词（六段式，可用中文或英文）", "Prompt (six sections; Chinese or English)"))
	_ = prBox.SetMinMaxSize(walk.Size{Height: 300}, walk.Size{})
	p.prompt = a.buildPromptEditor(prBox, L(refPromptHintZH, refPromptHintEN), L(refPromptTemplateZH, refPromptTemplateEN), wizardRef)
	_ = prLayout.SetStretchFactor(p.prompt, 1)
	_ = page.Layout().(*walk.BoxLayout).SetStretchFactor(prBox, 1)

	return p
}

func newFLPanel(a *App, parent walk.Container) *FLPanel {
	p := &FLPanel{}
	page := a.newWorkflowPage(parent, modeFL)
	p.page = page

	frameBox, _ := a.newAccentGroup(page, L("首尾帧（点卡片选择；可都留空，留空即纯文生视频）",
		"First/last frame (click a card; both optional, empty = text-to-video)"))
	frameRow, _ := newRow(frameBox)
	_ = frameRow.SetMinMaxSize(walk.Size{Height: tileHeight}, walk.Size{Height: tileHeight})
	p.firstFrame = a.newMediaTile(frameRow, L("首帧", "First frame"), "image")
	p.lastFrame = a.newMediaTile(frameRow, L("尾帧", "Last frame"), "image")
	frameHint := newDarkText(frameRow, L("首帧 = 视频起点，尾帧 = 视频终点。\n点击卡片可放大预览。",
		"First frame = start, last frame = end.\nClick a card to preview."))
	_ = frameHint
	_, _ = walk.NewHSpacer(frameRow)
	_ = frameBox.SetMinMaxSize(walk.Size{}, walk.Size{Height: 166})

	refBox, _ := a.newAccentGroup(page, L("参考素材（可选：点卡片选择文件，或把文件拖进窗口）",
		"Optional references (click a card to pick a file, or drag files in)"))
	a.buildMediaTabs(refBox, &p.mediaPanel)
	_ = refBox.SetMinMaxSize(walk.Size{}, walk.Size{Height: 216})

	prBox, prLayout := a.newAccentGroup(page, L("提示词（可用中文或英文，1–2 句描述运镜与声音）", "Prompt (Chinese or English; 1–2 sentences on camera and sound)"))
	_ = prBox.SetMinMaxSize(walk.Size{Height: 300}, walk.Size{})
	p.prompt = a.buildPromptEditor(prBox, L(flPromptHintZH, flPromptHintEN), L(flPromptTemplateZH, flPromptTemplateEN), wizardFL)
	_ = prLayout.SetStretchFactor(p.prompt, 1)
	_ = page.Layout().(*walk.BoxLayout).SetStretchFactor(prBox, 1)

	return p
}

// newImgPanel builds the 生成图片 tab: up to five reference pictures and a
// prompt. Output is a single .png (frames = 1), so no length/audio controls.
func newImgPanel(a *App, parent walk.Container) *ImgPanel {
	p := &ImgPanel{}
	page := a.newWorkflowPage(parent, modeImg)
	p.page = page

	refBox, refLayout := a.newAccentGroup(page, L("参考图（可选：点卡片选择文件，或把文件拖进窗口；最多 5 张）",
		"Reference images (optional: click a card or drop files; up to 5)"))
	tabsRow, _ := newRow(refBox)
	p.tabButton = newButton(tabsRow, L("图片 0/5", "Images 0/5"), 120)
	p.tabButton.SetEnabled(false)
	_, _ = walk.NewHSpacer(tabsRow)

	assetPage, _ := walk.NewComposite(refBox)
	lay := walk.NewVBoxLayout()
	lay.SetMargins(walk.Margins{HNear: 0, VNear: 4, HFar: 0, VFar: 0})
	lay.SetSpacing(6)
	_ = assetPage.SetLayout(lay)
	row, _ := newRow(assetPage)
	_ = row.SetMinMaxSize(walk.Size{Height: tileHeight}, walk.Size{Height: tileHeight})
	for i := 0; i < refSlotCount; i++ {
		p.tiles = append(p.tiles, a.newMediaTile(row, fmt.Sprintf(L("参考图 %d", "Reference %d"), i+1), "image"))
	}
	_, _ = walk.NewHSpacer(row)
	hint := newDarkText(refBox, L("提示词里用 <Picture 1..5> 指代这些参考图；第 1 张通常作为主体。",
		"Refer to them in the prompt as <Picture 1..5>; the first is usually the subject."))
	_ = hint
	_ = refBox.SetMinMaxSize(walk.Size{}, walk.Size{Height: 200})
	_ = refLayout.SetStretchFactor(assetPage, 1)

	prBox, prLayout := a.newAccentGroup(page, L("提示词（可用中文或英文，描述主体、构图、光线与风格）",
		"Prompt (Chinese or English; subject, composition, lighting and style)"))
	_ = prBox.SetMinMaxSize(walk.Size{Height: 300}, walk.Size{})
	p.prompt = a.buildPromptEditor(prBox, L(imgPromptHintZH, imgPromptHintEN), L(imgPromptTemplateZH, imgPromptTemplateEN), wizardImg)
	_ = prLayout.SetStretchFactor(p.prompt, 1)
	_ = page.Layout().(*walk.BoxLayout).SetStretchFactor(prBox, 1)

	return p
}

// newPage adds a content page with a vertical layout and dark background.
func newPage(parent walk.Container) *walk.Composite {
	page, err := walk.NewComposite(parent)
	if err != nil {
		panic(err)
	}
	if brush, err := walk.NewSolidColorBrush(walk.RGB(46, 48, 53)); err == nil {
		page.SetBackground(brush)
		if form := parent.Form(); form != nil {
			form.AddDisposable(brush)
		}
	}

	lay := walk.NewVBoxLayout()
	lay.SetMargins(walk.Margins{HNear: 10, VNear: 8, HFar: 10, VFar: 8})
	lay.SetSpacing(8)
	_ = lay.SetAlignment(walk.AlignHNearVNear)
	_ = page.SetLayout(lay)
	return page
}

// newWorkflowPage creates one of the four primary workspaces. Workflow pages
// use standard Walk containers and a subtle solid background tint.
func (a *App) newWorkflowPage(parent walk.Container, mode string) *walk.Composite {
	a.buildingMode = mode
	page, err := walk.NewComposite(parent)
	if err != nil {
		panic(err)
	}
	lay := walk.NewVBoxLayout()
	lay.SetMargins(walk.Margins{HNear: 10, VNear: 8, HFar: 10, VFar: 8})
	lay.SetSpacing(8)
	_ = lay.SetAlignment(walk.AlignHNearVNear)
	_ = page.SetLayout(lay)

	if brush, err := walk.NewSolidColorBrush(walk.RGB(46, 48, 53)); err == nil {
		page.SetBackground(brush)
		a.mw.AddDisposable(brush)
	}
	a.workflowPages = append(a.workflowPages, page)
	return page
}

// newAccentGroup uses only built-in Walk containers to frame a readable card
// with neutral gray edges and alternating light-gray surfaces.
func (a *App) newAccentGroup(parent walk.Container, title string, modeOverride ...string) (*walk.GroupBox, *walk.BoxLayout) {
	mode := a.buildingMode
	if len(modeOverride) > 0 {
		mode = modeOverride[0]
	}
	frame, err := walk.NewComposite(parent)
	if err != nil {
		panic(err)
	}
	frameLay := walk.NewVBoxLayout()
	frameLay.SetMargins(walk.Margins{HNear: 2, VNear: 2, HFar: 2, VFar: 2})
	frameLay.SetSpacing(0)
	_ = frameLay.SetAlignment(walk.AlignHNearVNear)
	_ = frame.SetLayout(frameLay)
	if brush, err := walk.NewSolidColorBrush(workflowEdge(mode)); err == nil {
		frame.SetBackground(brush)
		a.mw.AddDisposable(brush)
	}
	box, layout := newGroup(frame, "")
	_ = layout.SetAlignment(walk.AlignHNearVNear)
	_ = frameLay.SetStretchFactor(box, 1)
	cardShades := []walk.Color{
		walk.RGB(54, 57, 63),
		walk.RGB(59, 62, 68),
		walk.RGB(49, 52, 58),
		walk.RGB(64, 67, 73),
	}
	shade := cardShades[a.cardStyleIndex%len(cardShades)]
	a.cardStyleIndex++
	if brush, err := walk.NewSolidColorBrush(shade); err == nil {
		box.SetBackground(brush)
		a.mw.AddDisposable(brush)
	}
	titleLabel := newDarkText(box, title)
	if f, err := walk.NewFont(preferredUIFontFamily(), 9, walk.FontBold); err == nil {
		titleLabel.SetFont(f)
		a.mw.AddDisposable(f)
	}
	return box, layout
}

func workflowEdge(mode string) walk.Color {
	switch mode {
	case modeImg:
		return walk.RGB(83, 86, 92)
	case modeRef:
		return walk.RGB(88, 91, 97)
	case modeFL:
		return walk.RGB(93, 96, 102)
	case modeUpscale:
		return walk.RGB(78, 81, 87)
	default:
		return walk.RGB(85, 88, 94)
	}
}

// buildMediaTabs puts the image/video/audio cards on button-switched pages so
// all three types are one click away (replaces TabWidget for readability).
func (a *App) buildMediaTabs(parent walk.Container, m *mediaPanel) {
	tabRow, _ := newRow(parent)
	pagesHost, err := walk.NewComposite(parent)
	if err != nil {
		panic(err)
	}
	pagesLay := walk.NewVBoxLayout()
	pagesLay.SetMargins(walk.Margins{})
	pagesLay.SetSpacing(0)
	_ = pagesHost.SetLayout(pagesLay)

	add := func(hint, label, kind string, dst *[]*mediaTile) {
		idx := len(m.tabButtons)
		btn := newButton(tabRow, label, 120)
		_ = btn.SetMinMaxSize(walk.Size{Width: 120, Height: 30}, walk.Size{Width: 120, Height: 30})
		m.tabButtons = append(m.tabButtons, btn)

		page := newPage(pagesHost)
		if lay, ok := page.Layout().(*walk.BoxLayout); ok {
			lay.SetMargins(walk.Margins{HNear: 10, VNear: 6, HFar: 10, VFar: 8})
			lay.SetSpacing(6)
		}
		m.tabPages = append(m.tabPages, page)
		h := newDarkText(page, hint)
		h.SetText(hint)
		strip, _ := newRow(page)
		// walk stretches HBox children to the row height on the cross axis, so
		// pin the row itself, otherwise the cards become tall instead of wide.
		_ = strip.SetMinMaxSize(walk.Size{Height: tileHeight}, walk.Size{Height: tileHeight})
		for i := 0; i < refSlotCount; i++ {
			*dst = append(*dst, a.newMediaTile(strip, fmt.Sprintf("%s %d", label, i+1), kind))
		}
		_, _ = walk.NewHSpacer(strip)
		btn.Clicked().Attach(func() { m.setActiveTab(idx) })
	}

	add(L("编号 <Picture 1..5>，第 1 张通常作为人物主体。点击卡片预览，右键清除。",
		"Numbered <Picture 1..5>; the first is usually the subject. Click to preview, right-click to clear."),
		L("图片", "Images"), "image", &m.images)
	add(L("编号 <Video 1..5>，视频原声同时成为 <Audio K> 参考。点击卡片播放。",
		"Numbered <Video 1..5>; a video's own audio also becomes an <Audio K> reference. Click to play."),
		L("视频", "Videos"), "video", &m.videos)
	add(L("编号 <Audio 1..5>，用于音色、节奏或环境声参考。点击卡片试听。",
		"Numbered <Audio 1..5>, for timbre, rhythm or ambience. Click to audition."),
		L("音频", "Audio"), "audio", &m.audios)
	_, _ = walk.NewHSpacer(tabRow)

	m.setActiveTab(0)
	m.refreshTitles()
}

func (m *mediaPanel) setActiveTab(idx int) {
	if idx < 0 || idx >= len(m.tabPages) {
		idx = 0
	}
	m.tabIndex = idx
	for i, p := range m.tabPages {
		p.SetVisible(i == idx)
	}
	for i, b := range m.tabButtons {
		label := m.tabBaseLabel(i)
		if i == idx {
			_ = b.SetText("✓ " + label)
		} else {
			_ = b.SetText(label)
		}
	}
}

func (m *mediaPanel) tabBaseLabel(i int) string {
	switch i {
	case 0:
		return fmt.Sprintf("%s %d/%d", L("图片", "Images"), m.filledCount(m.images), refSlotCount)
	case 1:
		return fmt.Sprintf("%s %d/%d", L("视频", "Videos"), m.filledCount(m.videos), refSlotCount)
	default:
		return fmt.Sprintf("%s %d/%d", L("音频", "Audio"), m.filledCount(m.audios), refSlotCount)
	}
}

func (m *mediaPanel) filledCount(tiles []*mediaTile) int {
	n := 0
	for _, t := range tiles {
		if t != nil && t.Path() != "" {
			n++
		}
	}
	return n
}

func (m *mediaPanel) list(kind string) []*mediaTile {
	switch kind {
	case "image":
		return m.images
	case "video":
		return m.videos
	case "audio":
		return m.audios
	}
	return nil
}

func (m *mediaPanel) index(kind string) int {
	switch kind {
	case "image":
		return 0
	case "video":
		return 1
	}
	return 2
}

func (m *mediaPanel) Values(kind string) []string {
	tiles := m.list(kind)
	out := make([]string, len(tiles))
	for i, t := range tiles {
		out[i] = t.Path()
	}
	return out
}

// AddFiles fills the first empty slots of the given kind and returns how many
// files were accepted.
func (m *mediaPanel) AddFiles(kind string, files []string) int {
	tiles := m.list(kind)
	if len(tiles) == 0 {
		return 0
	}
	added := 0
	for _, f := range files {
		f = strings.TrimSpace(f)
		if f == "" || !fileExists(f) {
			continue
		}
		dup := false
		for _, t := range tiles {
			if strings.EqualFold(t.Path(), f) {
				dup = true
				break
			}
		}
		if dup {
			continue
		}
		for _, t := range tiles {
			if t.Path() == "" {
				t.SetPath(f)
				added++
				break
			}
		}
	}
	m.refreshTitles()
	if added > 0 {
		m.setActiveTab(m.index(kind))
	}
	return added
}

func (m *mediaPanel) refreshTitles() {
	if len(m.tabButtons) == 0 {
		return
	}
	for i, b := range m.tabButtons {
		label := m.tabBaseLabel(i)
		if i == m.tabIndex {
			_ = b.SetText("✓ " + label)
		} else {
			_ = b.SetText(label)
		}
	}
}

// refreshMediaTitles is called after any card changes so tab counters stay true.
func (a *App) refreshMediaTitles() {
	if a.ref != nil {
		a.ref.refreshTitles()
	}
	if a.fl != nil {
		a.fl.refreshTitles()
	}
	if a.img != nil {
		a.img.refreshTitle()
	}
}

// activeMediaPanel returns the reference panel of the visible mode tab. The
// image tab has no media tabs, so it returns nil and drops go to its own slots.
func (a *App) activeMediaPanel() *mediaPanel {
	switch a.mode() {
	case modeRef:
		if a.ref != nil {
			return &a.ref.mediaPanel
		}
	case modeFL:
		if a.fl != nil {
			return &a.fl.mediaPanel
		}
	}
	return nil
}

// buildPromptEditor builds the multi-line prompt box plus hint and template row.
func (a *App) buildPromptEditor(parent walk.Container, hint, template string, kind promptWizardKind) *walk.TextEdit {
	te := newMultiText(parent, 96)
	te.KeyDown().Attach(func(key walk.Key) {
		if key == walk.KeyReturn && walk.ControlDown() {
			a.startRender()
		}
	})
	_ = te.SetToolTipText(L("可直接多行粘贴；Ctrl+Enter 开始生成", "Multi-line paste is fine; Ctrl+Enter starts a render"))

	hintLabel := newDarkText(parent, hint)
	_ = hintLabel

	row, _ := newRow(parent)
	tpl := newButton(row, L("插入提示词模板", "Insert prompt template"), 184)
	tpl.Clicked().Attach(func() {
		if strings.TrimSpace(te.Text()) != "" {
			if walk.MsgBox(te.Form(), L("插入模板", "Insert template"), L("当前提示词不为空，要替换成模板吗？", "The prompt is not empty. Replace it with the template?"), walk.MsgBoxYesNo|walk.MsgBoxIconQuestion) != walk.DlgCmdYes {
				return
			}
		}
		_ = te.SetText(template)
		te.SetFocus()
	})
	wizBtn := newButton(row, L("提示词向导…", "Prompt wizard…"), 110)
	wizBtn.Clicked().Attach(func() { a.showPromptWizard(te.Form(), te, kind) })
	saveBtn := newButton(row, L("保存提示词", "Save prompt"), 96)
	saveBtn.Clicked().Attach(func() { a.savePromptText(te) })
	loadBtn := newButton(row, L("载入提示词", "Load prompt"), 96)
	loadBtn.Clicked().Attach(func() { a.loadPromptText(te) })
	_, _ = walk.NewHSpacer(row)
	newDarkText(row, L("Ctrl+Enter 开始生成", "Ctrl+Enter starts a render"))
	return te
}

func (p *RefPanel) State() RefState {
	return RefState{
		Images: p.Values("image"),
		Videos: p.Values("video"),
		Audios: p.Values("audio"),
		Prompt: p.prompt.Text(),
	}
}

func (p *RefPanel) Apply(st RefState) {
	setTiles(p.images, st.Images)
	setTiles(p.videos, st.Videos)
	setTiles(p.audios, st.Audios)
	_ = p.prompt.SetText(st.Prompt)
}

func (p *FLPanel) State() FLState {
	return FLState{
		FirstFrame: p.firstFrame.Path(),
		LastFrame:  p.lastFrame.Path(),
		Images:     p.Values("image"),
		Videos:     p.Values("video"),
		Audios:     p.Values("audio"),
		Prompt:     p.prompt.Text(),
	}
}

func (p *FLPanel) Apply(st FLState) {
	if fileExists(st.FirstFrame) {
		p.firstFrame.SetPath(st.FirstFrame)
	}
	if fileExists(st.LastFrame) {
		p.lastFrame.SetPath(st.LastFrame)
	}
	setTiles(p.images, st.Images)
	setTiles(p.videos, st.Videos)
	setTiles(p.audios, st.Audios)
	_ = p.prompt.SetText(st.Prompt)
}

func (p *ImgPanel) State() ImgState {
	return ImgState{
		Images: p.Values(),
		Prompt: p.prompt.Text(),
	}
}

func (p *ImgPanel) Apply(st ImgState) {
	setTiles(p.tiles, st.Images)
	_ = p.prompt.SetText(st.Prompt)
	p.refreshTitle()
}

// Values returns the filled reference paths in slot order.
func (p *ImgPanel) Values() []string {
	out := make([]string, len(p.tiles))
	for i, t := range p.tiles {
		out[i] = t.Path()
	}
	return out
}

// AddImageFiles fills the first empty slots and returns how many were accepted.
func (p *ImgPanel) AddImageFiles(files []string) int {
	added := 0
	for _, f := range files {
		f = strings.TrimSpace(f)
		if f == "" || !fileExists(f) {
			continue
		}
		dup := false
		for _, t := range p.tiles {
			if strings.EqualFold(t.Path(), f) {
				dup = true
				break
			}
		}
		if dup {
			continue
		}
		for _, t := range p.tiles {
			if t.Path() == "" {
				t.SetPath(f)
				added++
				break
			}
		}
	}
	p.refreshTitle()
	return added
}

func (p *ImgPanel) refreshTitle() {
	if p == nil || p.tabButton == nil {
		return
	}
	n := 0
	for _, tile := range p.tiles {
		if tile.Path() != "" {
			n++
		}
	}
	_ = p.tabButton.SetText(fmt.Sprintf(L("图片 %d/%d", "Images %d/%d"), n, len(p.tiles)))
}

func setTiles(tiles []*mediaTile, values []string) {
	for i, t := range tiles {
		v := ""
		if i < len(values) {
			v = values[i]
		}
		if fileExists(v) {
			t.SetPath(v)
		} else {
			t.SetPath("")
		}
	}
}
