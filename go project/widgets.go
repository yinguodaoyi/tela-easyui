package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/lxn/walk"
	"github.com/lxn/win"
)

// newRow creates a horizontal strip used to line up label + control + button.
func newRow(parent walk.Container) (*walk.Composite, *walk.BoxLayout) {
	row, _ := walk.NewComposite(parent)
	box := walk.NewHBoxLayout()
	box.SetMargins(walk.Margins{})
	box.SetSpacing(6)
	_ = row.SetLayout(box)
	return row, box
}

func newGroup(parent walk.Container, title string) (*walk.GroupBox, *walk.BoxLayout) {
	gb, err := walk.NewGroupBox(parent)
	if err != nil {
		panic(err)
	}
	_ = gb.SetTitle(title)
	box := walk.NewVBoxLayout()
	box.SetMargins(walk.Margins{HNear: 9, VNear: 7, HFar: 9, VFar: 8})
	box.SetSpacing(5)
	_ = gb.SetLayout(box)
	return gb, box
}

func newText(parent walk.Container, text string) *walk.Label {
	lbl, _ := walk.NewLabel(parent)
	_ = lbl.SetText(text)
	return lbl
}

func newDarkText(parent walk.Container, text string) *walk.Label {
	lbl := newText(parent, text)
	lbl.SetTextColor(walk.RGB(222, 225, 230))
	return lbl
}

func newFixedText(parent walk.Container, text string, width int) *walk.Label {
	lbl := newText(parent, text)
	_ = lbl.SetMinMaxSize(walk.Size{Width: width}, walk.Size{Width: width})
	return lbl
}

func newFixedDarkText(parent walk.Container, text string, width int) *walk.Label {
	lbl := newDarkText(parent, text)
	_ = lbl.SetMinMaxSize(walk.Size{Width: width}, walk.Size{Width: width})
	return lbl
}

func applyDarkForm(form walk.Form) {
	if form == nil {
		return
	}
	if brush, err := walk.NewSolidColorBrush(walk.RGB(43, 45, 49)); err == nil {
		form.SetBackground(brush)
		form.AddDisposable(brush)
	}
}

func newDarkGroup(parent walk.Container, title string) (*walk.GroupBox, *walk.BoxLayout) {
	gb, layout := newGroup(parent, "")
	if brush, err := walk.NewSolidColorBrush(walk.RGB(54, 57, 63)); err == nil {
		gb.SetBackground(brush)
		if form := parent.Form(); form != nil {
			form.AddDisposable(brush)
		}
	}
	label := newDarkText(gb, title)
	if f, err := walk.NewFont(preferredUIFontFamily(), 9, walk.FontBold); err == nil {
		label.SetFont(f)
		if form := parent.Form(); form != nil {
			form.AddDisposable(f)
		}
	}
	return gb, layout
}

func newButton(parent walk.Container, text string, width int) *walk.PushButton {
	btn, _ := walk.NewPushButton(parent)
	_ = btn.SetText(text)
	if width > 0 {
		// Fixing the max size keeps the HBoxLayout from inflating buttons.
		_ = btn.SetMinMaxSize(walk.Size{Width: width}, walk.Size{Width: width})
	}
	return btn
}

func applyDarkInput(form walk.Form, input interface{ SetBackground(walk.Brush) }) {
	brush, err := walk.NewSolidColorBrush(walk.RGB(39, 41, 46))
	if err == nil {
		input.SetBackground(brush)
		if form != nil {
			form.AddDisposable(brush)
		}
	}
	if text, ok := input.(interface{ SetTextColor(walk.Color) }); ok {
		text.SetTextColor(walk.RGB(229, 231, 235))
	}
}

func newMultiText(parent walk.Container, minHeight int) *walk.TextEdit {
	te, _ := walk.NewTextEditWithStyle(parent, win.WS_VSCROLL|win.ES_AUTOVSCROLL)
	if brush, err := walk.NewSolidColorBrush(walk.RGB(39, 41, 46)); err == nil {
		te.SetBackground(brush)
		if form := parent.Form(); form != nil {
			form.AddDisposable(brush)
		}
	}
	te.SetTextColor(walk.RGB(229, 231, 235))
	_ = te.SetMinMaxSize(walk.Size{Height: minHeight}, walk.Size{})
	return te
}

func newMonoFont() *walk.Font {
	f, err := walk.NewFont("Consolas", 9, 0)
	if err != nil {
		return nil
	}
	return f
}

// browseInto opens the matching file picker and writes the result into edit.
func (a *App) browseInto(edit *walk.LineEdit, kind string) {
	if p := a.pickFile(kind, edit.Text()); p != "" {
		_ = edit.SetText(p)
	}
}

// pickFile opens the file picker for the given media kind and returns the
// chosen path, or "" when the user cancels.
func (a *App) pickFile(kind, current string) string {
	dlg := &walk.FileDialog{}
	dlg.Title = L("选择", "Choose ") + kindLabel(kind)
	switch kind {
	case "image":
		dlg.Filter = L("图片 (*.png;*.jpg;*.jpeg;*.webp;*.bmp)|*.png;*.jpg;*.jpeg;*.webp;*.bmp|所有文件 (*.*)|*.*",
			"Images (*.png;*.jpg;*.jpeg;*.webp;*.bmp)|*.png;*.jpg;*.jpeg;*.webp;*.bmp|All files (*.*)|*.*")
	case "video":
		dlg.Filter = L("视频 (*.mp4;*.mov;*.mkv;*.webm;*.avi)|*.mp4;*.mov;*.mkv;*.webm;*.avi|所有文件 (*.*)|*.*",
			"Videos (*.mp4;*.mov;*.mkv;*.webm;*.avi)|*.mp4;*.mov;*.mkv;*.webm;*.avi|All files (*.*)|*.*")
	case "audio":
		dlg.Filter = L("音频 (*.wav;*.mp3;*.flac;*.m4a;*.ogg;*.aac)|*.wav;*.mp3;*.flac;*.m4a;*.ogg;*.aac|所有文件 (*.*)|*.*",
			"Audio (*.wav;*.mp3;*.flac;*.m4a;*.ogg;*.aac)|*.wav;*.mp3;*.flac;*.m4a;*.ogg;*.aac|All files (*.*)|*.*")
	default:
		dlg.Filter = L("所有文件 (*.*)|*.*", "All files (*.*)|*.*")
	}
	dlg.FilterIndex = 1
	if cur := strings.TrimSpace(current); cur != "" {
		dlg.InitialDirPath = filepath.Dir(cur)
	} else if dirExists(a.cfg.Settings.WorkDir) {
		dlg.InitialDirPath = a.cfg.Settings.WorkDir
	}
	accepted, err := dlg.ShowOpen(a.mw)
	if err != nil {
		walk.MsgBox(a.mw, L("选择文件失败", "File picker failed"), err.Error(), walk.MsgBoxIconError)
		return ""
	}
	if accepted {
		return dlg.FilePath
	}
	return ""
}

func kindLabel(kind string) string {
	switch kind {
	case "image":
		return L("参考图片", "reference image")
	case "video":
		return L("参考视频", "reference video")
	case "audio":
		return L("参考音频", "reference audio")
	}
	return L("文件", "file")
}

// browseDir opens the folder picker owned by owner.
func browseDir(owner walk.Form, edit *walk.LineEdit) {
	dlg := &walk.FileDialog{}
	dlg.Title = L("选择文件夹", "Choose folder")
	if cur := strings.TrimSpace(edit.Text()); cur != "" {
		dlg.InitialDirPath = cur
	}
	accepted, err := dlg.ShowBrowseFolder(owner)
	if err != nil {
		walk.MsgBox(owner, L("选择文件夹失败", "Folder picker failed"), err.Error(), walk.MsgBoxIconError)
		return
	}
	if accepted && dlg.FilePath != "" {
		_ = edit.SetText(dlg.FilePath)
	}
}

// browseDirInto opens the folder picker for the main window.
func (a *App) browseDirInto(edit *walk.LineEdit) {
	browseDir(a.mw, edit)
}

// refRow builds "label [path edit] [浏览…]" and returns the edit.
func (a *App) refRow(parent walk.Container, label, kind string) *walk.LineEdit {
	row, box := newRow(parent)
	newFixedDarkText(row, label, 74)
	edit, _ := walk.NewLineEdit(row)
	applyDarkInput(parent.Form(), edit)
	_ = edit.SetMinMaxSize(walk.Size{Width: 120}, walk.Size{})
	btn := newButton(row, L("浏览…", "Browse…"), 62)
	btn.Clicked().Attach(func() { a.browseInto(edit, kind) })
	_ = box.SetStretchFactor(edit, 1)
	return edit
}

func quoteArg(s string) string {
	if s == "" {
		return `""`
	}
	if !strings.ContainsAny(s, " \t\"") {
		return s
	}
	var b strings.Builder
	b.WriteByte('"')
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == '"' {
			b.WriteString(`\"`)
		} else {
			b.WriteByte(c)
		}
	}
	b.WriteByte('"')
	return b.String()
}

func joinCommand(exe string, args []string) string {
	parts := make([]string, 0, len(args)+1)
	parts = append(parts, quoteArg(exe))
	for _, a := range args {
		parts = append(parts, quoteArg(a))
	}
	return strings.Join(parts, " ")
}

func truncateRunes(s string, max int) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) <= max {
		return string(r)
	}
	return string(r[:max-1]) + "…"
}

func ensureDir(path string) error {
	if path == "" {
		return fmt.Errorf(L("目录为空", "directory is empty"))
	}
	return os.MkdirAll(path, 0o755)
}
