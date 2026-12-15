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

const imgPromptTemplate = `subject:
<what is shown; when a reference is used: the person/object from <Picture 1>, with the details worth keeping>

composition:
<shot size, camera angle, lens feel, where the subject sits in the frame>

lighting:
<concrete light source, quality and direction, time of day>

style:
<medium and palette, level of detail, mood; avoid text and watermarks>`

const refPromptTemplate = `subject_definitions:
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

const flPromptTemplate = `[Shot 1] <shot size and camera position>, <starting state>, the camera <move + direction + speed> as <subject action chain with physical feedback>. Lighting: <concrete light source and quality>. <If someone speaks: (S1) says: <d>[English] exact words here.</d>> Overall sound: <ambient tone and diegetic sounds>.`

// mediaPanel holds the five optional reference cards of each media type.
type mediaPanel struct {
	tabs   *walk.TabWidget
	images []*mediaTile
	videos []*mediaTile
	audios []*mediaTile
}

type RefPanel struct {
	mediaPanel
	prompt *walk.TextEdit
}

type FLPanel struct {
	mediaPanel
	firstFrame *mediaTile
	lastFrame  *mediaTile
	prompt     *walk.TextEdit
}

// ImgPanel is the still-image tab: reference pictures plus a prompt. A still
// is a single-frame render, so there are no length or audio controls here.
type ImgPanel struct {
	tiles  []*mediaTile
	prompt *walk.TextEdit
}

func newRefPanel(a *App, tw *walk.TabWidget) *RefPanel {
	p := &RefPanel{}
	page := newPage(tw, L("参考模型 · Ref2V", "Reference · Ref2V"))

	refBox, _ := newGroup(page, L("参考素材（点卡片选择文件，或把文件拖进窗口；留空表示不提供）",
		"References (click a card to pick a file, or drag files in; leave empty to omit)"))
	a.buildMediaTabs(refBox, &p.mediaPanel)
	_ = refBox.SetMinMaxSize(walk.Size{}, walk.Size{Height: 216})

	prBox, prLayout := newGroup(page, L("提示词（六段式，英文）", "Prompt (six-section, English)"))
	p.prompt = a.buildPromptEditor(prBox, L(refPromptHintZH, refPromptHintEN), refPromptTemplate)
	_ = prLayout.SetStretchFactor(p.prompt, 1)
	_ = page.Layout().(*walk.BoxLayout).SetStretchFactor(prBox, 1)

	return p
}

func newFLPanel(a *App, tw *walk.TabWidget) *FLPanel {
	p := &FLPanel{}
	page := newPage(tw, L("首尾帧 · FL2V / T2V", "First/last frame · FL2V / T2V"))

	frameBox, _ := newGroup(page, L("首尾帧（点卡片选择；可都留空，留空即纯文生视频）",
		"First/last frame (click a card; both optional, empty = text-to-video)"))
	frameRow, _ := newRow(frameBox)
	_ = frameRow.SetMinMaxSize(walk.Size{Height: tileHeight}, walk.Size{Height: tileHeight})
	p.firstFrame = a.newMediaTile(frameRow, L("首帧", "First frame"), "image")
	p.lastFrame = a.newMediaTile(frameRow, L("尾帧", "Last frame"), "image")
	frameHint := newText(frameRow, L("首帧 = 视频起点，尾帧 = 视频终点。\n点击卡片可放大预览。",
		"First frame = start, last frame = end.\nClick a card to preview."))
	_ = frameHint
	_, _ = walk.NewHSpacer(frameRow)
	_ = frameBox.SetMinMaxSize(walk.Size{}, walk.Size{Height: 166})

	refBox, _ := newGroup(page, L("参考素材（可选：点卡片选择文件，或把文件拖进窗口）",
		"Optional references (click a card to pick a file, or drag files in)"))
	a.buildMediaTabs(refBox, &p.mediaPanel)
	_ = refBox.SetMinMaxSize(walk.Size{}, walk.Size{Height: 216})

	prBox, prLayout := newGroup(page, L("提示词（英文，1–2 句描述运镜与声音）", "Prompt (English; 1–2 sentences on camera and sound)"))
	p.prompt = a.buildPromptEditor(prBox, L(flPromptHintZH, flPromptHintEN), flPromptTemplate)
	_ = prLayout.SetStretchFactor(p.prompt, 1)
	_ = page.Layout().(*walk.BoxLayout).SetStretchFactor(prBox, 1)

	return p
}

// newImgPanel builds the 生成图片 tab: up to five reference pictures and a
// prompt. Output is a single .png (frames = 1), so no length/audio controls.
func newImgPanel(a *App, tw *walk.TabWidget) *ImgPanel {
	p := &ImgPanel{}
	page := newPage(tw, L("生成图片 · T2I", "Image · T2I"))

	refBox, _ := newGroup(page, L("参考图（可选：点卡片选择文件，或把文件拖进窗口；最多 5 张）",
		"Reference images (optional: click a card or drop files; up to 5)"))
	row, _ := newRow(refBox)
	_ = row.SetMinMaxSize(walk.Size{Height: tileHeight}, walk.Size{Height: tileHeight})
	for i := 0; i < refSlotCount; i++ {
		p.tiles = append(p.tiles, a.newMediaTile(row, fmt.Sprintf(L("参考图 %d", "Reference %d"), i+1), "image"))
	}
	_, _ = walk.NewHSpacer(row)
	hint := newText(refBox, L("提示词里用 <Picture 1..5> 指代这些参考图；第 1 张通常作为主体。",
		"Refer to them in the prompt as <Picture 1..5>; the first is usually the subject."))
	_ = hint
	_ = refBox.SetMinMaxSize(walk.Size{}, walk.Size{Height: 200})

	prBox, prLayout := newGroup(page, L("提示词（英文，描述主体、构图、光线与风格）",
		"Prompt (English; subject, composition, lighting and style)"))
	p.prompt = a.buildPromptEditor(prBox, L(imgPromptHintZH, imgPromptHintEN), imgPromptTemplate)
	_ = prLayout.SetStretchFactor(p.prompt, 1)
	_ = page.Layout().(*walk.BoxLayout).SetStretchFactor(prBox, 1)

	return p
}

// newPage adds a tab page with a vertical layout to tw.
func newPage(tw *walk.TabWidget, title string) *walk.TabPage {
	page, err := walk.NewTabPage()
	if err != nil {
		panic(err)
	}
	_ = page.SetTitle(title)
	_ = tw.Pages().Add(page)

	lay := walk.NewVBoxLayout()
	lay.SetMargins(walk.Margins{HNear: 10, VNear: 8, HFar: 10, VFar: 8})
	lay.SetSpacing(8)
	_ = lay.SetAlignment(walk.AlignHNearVNear)
	_ = page.SetLayout(lay)
	return page
}

// buildMediaTabs puts the image/video/audio cards on inner tabs so all three
// types are one click away instead of stacked below the fold.
func (a *App) buildMediaTabs(parent walk.Container, m *mediaPanel) *walk.TabWidget {
	tw, err := walk.NewTabWidget(parent)
	if err != nil {
		panic(err)
	}
	m.tabs = tw

	add := func(hint, label, kind string, dst *[]*mediaTile) {
		page := newPage(tw, label)
		if lay, ok := page.Layout().(*walk.BoxLayout); ok {
			lay.SetMargins(walk.Margins{HNear: 10, VNear: 6, HFar: 10, VFar: 8})
			lay.SetSpacing(6)
		}
		h := newText(page, hint)
		h.SetText(hint)
		strip, _ := newRow(page)
		// walk stretches HBox children to the row height on the cross axis, so
		// pin the row itself, otherwise the cards become tall instead of wide.
		_ = strip.SetMinMaxSize(walk.Size{Height: tileHeight}, walk.Size{Height: tileHeight})
		for i := 0; i < refSlotCount; i++ {
			*dst = append(*dst, a.newMediaTile(strip, fmt.Sprintf("%s %d", label, i+1), kind))
		}
		_, _ = walk.NewHSpacer(strip)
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

	m.refreshTitles()
	return tw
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
	if added > 0 && m.tabs != nil {
		_ = m.tabs.SetCurrentIndex(m.index(kind))
	}
	return added
}

func (m *mediaPanel) refreshTitles() {
	if m.tabs == nil {
		return
	}
	set := func(i int, label string, tiles []*mediaTile) {
		n := 0
		for _, t := range tiles {
			if t.Path() != "" {
				n++
			}
		}
		title := fmt.Sprintf("%s %d/%d", label, n, len(tiles))
		if p := m.tabs.Pages().At(i); p != nil {
			_ = p.SetTitle(title)
		}
	}
	set(0, L("图片", "Images"), m.images)
	set(1, L("视频", "Videos"), m.videos)
	set(2, L("音频", "Audio"), m.audios)
}

// refreshMediaTitles is called after any card changes so tab counters stay true.
func (a *App) refreshMediaTitles() {
	if a.ref != nil {
		a.ref.refreshTitles()
	}
	if a.fl != nil {
		a.fl.refreshTitles()
	}
}

// activeMediaPanel returns the reference panel of the visible mode tab. The
// image tab has no media tabs, so it returns nil and drops go to its own slots.
func (a *App) activeMediaPanel() *mediaPanel {
	if a.tabs == nil {
		return nil
	}
	switch a.tabs.CurrentIndex() {
	case 1:
		if a.fl != nil {
			return &a.fl.mediaPanel
		}
	case 2:
		return nil
	}
	if a.ref == nil {
		return nil
	}
	return &a.ref.mediaPanel
}

// buildPromptEditor builds the multi-line prompt box plus hint and template row.
func (a *App) buildPromptEditor(parent walk.Container, hint, template string) *walk.TextEdit {
	te := newMultiText(parent, 96)
	te.KeyDown().Attach(func(key walk.Key) {
		if key == walk.KeyReturn && walk.ControlDown() {
			a.startRender()
		}
	})
	_ = te.SetToolTipText(L("可直接多行粘贴；Ctrl+Enter 开始生成", "Multi-line paste is fine; Ctrl+Enter starts a render"))

	hintLabel := newText(parent, hint)
	_ = hintLabel

	row, _ := newRow(parent)
	tpl := newButton(row, L("插入提示词模板", "Insert prompt template"), 128)
	tpl.Clicked().Attach(func() {
		if strings.TrimSpace(te.Text()) != "" {
			if walk.MsgBox(te.Form(), L("插入模板", "Insert template"), L("当前提示词不为空，要替换成模板吗？", "The prompt is not empty. Replace it with the template?"), walk.MsgBoxYesNo|walk.MsgBoxIconQuestion) != walk.DlgCmdYes {
				return
			}
		}
		_ = te.SetText(template)
		te.SetFocus()
	})
	_, _ = walk.NewHSpacer(row)
	newText(row, L("Ctrl+Enter 开始生成", "Ctrl+Enter starts a render"))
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
	return added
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
