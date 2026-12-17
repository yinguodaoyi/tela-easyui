package main

import (
	"crypto/sha1"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"github.com/lxn/walk"
)

const (
	tileWidth  = 104
	tileHeight = 116
	thumbW     = 88
	thumbH     = 56
	// Thumbnails are generated at 2x so they stay sharp at 150% scaling.
	thumbScale = 2
)

var (
	tileCardBg    = walk.RGB(58, 61, 67)
	tileCardLine  = walk.RGB(92, 96, 103)
	tileThumbBg   = walk.RGB(43, 46, 51)
	tileTextColor = walk.RGB(226, 228, 232)
	tileHintColor = walk.RGB(174, 178, 185)
	tileAccent    = walk.RGB(190, 194, 200)
)

// mediaTile is a clickable rectangular reference card showing a thumbnail.
// Empty tiles open a file picker; filled tiles preview, play or audition the
// file, and the small × clears the slot.
type mediaTile struct {
	app   *App
	cw    *walk.CustomWidget
	kind  string
	title string
	path  string

	thumb       *walk.Bitmap
	thumbKey    string
	thumbHeight int
}

func (a *App) newMediaTile(parent walk.Container, title, kind string) *mediaTile {
	t := &mediaTile{app: a, kind: kind, title: title, thumbHeight: thumbH}
	cw, err := walk.NewCustomWidget(parent, 0, t.paint)
	if err != nil {
		panic(err)
	}
	t.cw = cw
	_ = cw.SetMinMaxSize(walk.Size{Width: tileWidth, Height: tileHeight}, walk.Size{Width: tileWidth, Height: tileHeight})
	cw.SetCursor(walk.CursorHand())
	cw.MouseDown().Attach(t.onMouseDown)
	t.updateTooltip()
	a.tiles = append(a.tiles, t)
	return t
}

func (t *mediaTile) Path() string { return t.path }

func (t *mediaTile) SetPath(p string) {
	p = strings.TrimSpace(p)
	if p == t.path {
		return
	}
	t.path = p
	t.thumbKey = ""
	if !fileExists(p) {
		t.path = ""
	}
	t.updateTooltip()
	t.cw.Invalidate()
	if t.app != nil {
		t.app.refreshMediaTitles()
		if t.app.upscale != nil && t == t.app.upscale.input {
			t.app.refreshUpscaleSize()
		}
	}
	t.requestThumb()
}

func (t *mediaTile) thumbStateKey() string {
	if t.path == "" {
		return ""
	}
	if st, err := os.Stat(t.path); err == nil {
		return fmt.Sprintf("%s|%d|%d", t.path, st.ModTime().UnixNano(), st.Size())
	}
	return t.path
}

// requestThumb builds the thumbnail off the UI thread: video frames need a
// short ffmpeg run and large stills can take a moment to decode, so neither
// may happen inside a paint or drop handler.
func (t *mediaTile) requestThumb() {
	if t.path == "" || t.app == nil || t.app.mw == nil {
		return
	}
	key := t.thumbStateKey()
	path, kind := t.path, t.kind
	go func() {
		if kind == "video" {
			if frame, err := t.app.videoThumbFile(path); err == nil {
				path = frame
			}
		}
		img, err := decodeImageFile(path)
		var rgba *image.RGBA
		if err == nil && img != nil {
			rgba = letterbox(img, thumbW*thumbScale, thumbH*thumbScale)
		}
		t.app.mw.Synchronize(func() {
			deferLogPanic("tile.thumb")
			if t.path == "" || t.thumbStateKey() != key {
				return
			}
			if rgba == nil {
				t.cw.Invalidate()
				return
			}
			bmp, berr := walk.NewBitmapFromImage(rgba)
			if berr != nil {
				return
			}
			if t.thumb != nil {
				t.thumb.Dispose()
			}
			t.thumb = bmp
			t.thumbKey = key
			t.cw.Invalidate()
		})
	}()
}

func (t *mediaTile) Clear() { t.SetPath("") }

func (t *mediaTile) updateTooltip() {
	var tip string
	if t.path == "" {
		tip = fmt.Sprintf(L("%s：点击选择文件，或把文件拖进窗口", "%s: click to choose a file, or drag one into the window"), t.title)
	} else {
		switch t.kind {
		case "image":
			tip = t.path + L("\n点击放大预览，右键清除", "\nClick to preview, right-click to clear")
		case "video":
			tip = t.path + L("\n点击用默认播放器播放，右键清除", "\nClick to play in the default player, right-click to clear")
		case "audio":
			tip = t.path + L("\n点击试听/停止，右键清除", "\nClick to audition/stop, right-click to clear")
		}
	}
	_ = t.cw.SetToolTipText(tip)
}

func (t *mediaTile) onMouseDown(x, y int, button walk.MouseButton) {
	deferLogPanic("tile.mouse")
	if button == walk.RightButton {
		if t.path != "" {
			t.Clear()
			t.app.setStatus(t.title + L(" 已清除", " cleared"))
		}
		return
	}
	if button != walk.LeftButton {
		return
	}
	if t.path == "" {
		t.browse()
		return
	}
	// Hit test the × in the upper right corner (native pixels).
	w, h := t.cw.WidthPixels(), t.cw.HeightPixels()
	if w > 0 && h > 0 && x >= w-w*20/100 && y <= h*24/100 {
		t.Clear()
		t.app.setStatus(t.title + L(" 已清除", " cleared"))
		return
	}
	switch t.kind {
	case "image":
		t.app.previewImage(t.path)
	case "video":
		openWithShell(t.path)
	case "audio":
		t.app.toggleAudio(t.path)
	}
}

func (t *mediaTile) browse() {
	p := t.app.pickFile(t.kind, t.path)
	if p != "" {
		t.SetPath(p)
	}
}

// --- painting ----------------------------------------------------------

func (t *mediaTile) paint(canvas *walk.Canvas, update walk.Rectangle) error {
	deferLogPanic("tile.paint")
	b := t.cw.ClientBounds()
	w, h := b.Width, b.Height

	brush, err := walk.NewSolidColorBrush(tileCardBg)
	if err != nil {
		return nil
	}
	defer brush.Dispose()
	pen, perr := walk.NewCosmeticPen(walk.PenSolid, tileCardLine)
	if perr != nil {
		return nil
	}
	defer pen.Dispose()
	if err := canvas.FillRoundedRectangle(brush, b, walk.Size{Width: 8, Height: 8}); err != nil {
		return nil
	}
	_ = canvas.DrawRoundedRectangle(pen, b, walk.Size{Width: 8, Height: 8})

	thumbHeight := t.thumbHeight
	if thumbHeight <= 0 {
		thumbHeight = thumbH
	}
	if available := h - 40; thumbHeight > available {
		thumbHeight = available
	}
	tr := walk.Rectangle{X: 8, Y: 8, Width: w - 16, Height: thumbHeight}
	if thumbBg, err := walk.NewSolidColorBrush(tileThumbBg); err == nil {
		_ = canvas.FillRectangle(thumbBg, tr)
		thumbBg.Dispose()
	}

	if t.path == "" {
		t.paintEmpty(canvas, tr)
	} else {
		t.paintFilled(canvas, tr)
	}

	if font := t.app.fontSmall; font != nil {
		_ = canvas.DrawText(t.title, font, tileTextColor,
			walk.Rectangle{X: 4, Y: tr.Y + tr.Height + 4, Width: w - 8, Height: 16},
			walk.TextCenter|walk.TextVCenter|walk.TextSingleLine|walk.TextEndEllipsis|walk.TextNoPrefix)
		name := L("未选择", "not set")
		if t.path != "" {
			name = filepath.Base(t.path)
		}
		_ = canvas.DrawText(name, font, tileHintColor,
			walk.Rectangle{X: 4, Y: h - 18, Width: w - 8, Height: 14},
			walk.TextCenter|walk.TextVCenter|walk.TextSingleLine|walk.TextEndEllipsis|walk.TextNoPrefix)
	}

	if t.path != "" && t.app.fontSmall != nil {
		cb := walk.Rectangle{X: w - 20, Y: 2, Width: 16, Height: 16}
		if cbg, err := walk.NewSolidColorBrush(walk.RGB(78, 81, 87)); err == nil {
			_ = canvas.FillEllipse(cbg, cb)
			cbg.Dispose()
		}
		_ = canvas.DrawText("×", t.app.fontSmall, tileHintColor, cb,
			walk.TextCenter|walk.TextVCenter|walk.TextSingleLine|walk.TextNoPrefix)
	}
	return nil
}

func (t *mediaTile) paintEmpty(canvas *walk.Canvas, tr walk.Rectangle) {
	if pen, err := walk.NewCosmeticPen(walk.PenSolid, walk.RGB(102, 106, 113)); err == nil {
		_ = canvas.DrawRectangle(pen, tr)
		pen.Dispose()
	}
	cx := tr.X + tr.Width/2
	cy := tr.Y + tr.Height/2
	plus, err := walk.NewCosmeticPen(walk.PenSolid, walk.RGB(164, 168, 175))
	if err != nil {
		return
	}
	defer plus.Dispose()
	_ = canvas.DrawLine(plus, walk.Point{X: cx - 9, Y: cy}, walk.Point{X: cx + 9, Y: cy})
	_ = canvas.DrawLine(plus, walk.Point{X: cx, Y: cy - 9}, walk.Point{X: cx, Y: cy + 9})
}

func (t *mediaTile) paintFilled(canvas *walk.Canvas, tr walk.Rectangle) {
	if bmp := t.thumbnail(); bmp != nil {
		_ = canvas.DrawImageStretched(bmp, tr)
	} else {
		t.paintGlyph(canvas, tr)
	}

	switch t.kind {
	case "video":
		cx := tr.X + tr.Width - 22
		cy := tr.Y + tr.Height - 22
		if cbg, err := walk.NewSolidColorBrush(walk.RGB(28, 32, 36)); err == nil {
			_ = canvas.FillEllipse(cbg, walk.Rectangle{X: cx, Y: cy, Width: 18, Height: 18})
			cbg.Dispose()
		}
		if tri, err := walk.NewSolidColorBrush(walk.RGB(255, 255, 255)); err == nil {
			_ = canvas.FillRectangle(tri, walk.Rectangle{X: cx + 6, Y: cy + 4, Width: 2, Height: 10})
			_ = canvas.FillRectangle(tri, walk.Rectangle{X: cx + 8, Y: cy + 6, Width: 2, Height: 6})
			_ = canvas.FillRectangle(tri, walk.Rectangle{X: cx + 10, Y: cy + 8, Width: 2, Height: 2})
			tri.Dispose()
		}
	case "audio":
		playing := audioIsPlaying(t.path)
		icon := walk.Rectangle{X: tr.X + tr.Width/2 - 14, Y: tr.Y + tr.Height/2 - 14, Width: 28, Height: 28}
		if ib, err := walk.NewSolidColorBrush(walk.RGB(73, 76, 82)); err == nil {
			_ = canvas.FillEllipse(ib, icon)
			ib.Dispose()
		}
		fg := tileAccent
		if playing {
			fg = walk.RGB(198, 62, 62)
		}
		if fb, err := walk.NewSolidColorBrush(fg); err == nil {
			if playing {
				_ = canvas.FillRectangle(fb, walk.Rectangle{X: icon.X + 9, Y: icon.Y + 8, Width: 4, Height: 12})
				_ = canvas.FillRectangle(fb, walk.Rectangle{X: icon.X + 15, Y: icon.Y + 8, Width: 4, Height: 12})
			} else {
				_ = canvas.FillRectangle(fb, walk.Rectangle{X: icon.X + 10, Y: icon.Y + 8, Width: 3, Height: 12})
				_ = canvas.FillRectangle(fb, walk.Rectangle{X: icon.X + 13, Y: icon.Y + 10, Width: 3, Height: 8})
				_ = canvas.FillRectangle(fb, walk.Rectangle{X: icon.X + 16, Y: icon.Y + 12, Width: 3, Height: 4})
			}
			fb.Dispose()
		}
		if t.app.fontSmall != nil {
			label := L("试听", "Play")
			if playing {
				label = L("停止试听", "Stop")
			}
			_ = canvas.DrawText(label, t.app.fontSmall, tileHintColor,
				walk.Rectangle{X: tr.X, Y: tr.Y + tr.Height - 18, Width: tr.Width, Height: 14},
				walk.TextCenter|walk.TextVCenter|walk.TextSingleLine|walk.TextNoPrefix)
		}
	}
}

// paintGlyph draws a placeholder when a thumbnail cannot be decoded.
func (t *mediaTile) paintGlyph(canvas *walk.Canvas, tr walk.Rectangle) {
	pen, err := walk.NewCosmeticPen(walk.PenSolid, walk.RGB(112, 116, 123))
	if err != nil {
		return
	}
	defer pen.Dispose()
	inner := walk.Rectangle{X: tr.X + 10, Y: tr.Y + 8, Width: tr.Width - 20, Height: tr.Height - 16}
	_ = canvas.DrawRectangle(pen, inner)
	_ = canvas.DrawLine(pen, walk.Point{X: inner.X, Y: inner.Y}, walk.Point{X: inner.X + inner.Width, Y: inner.Y + inner.Height})
	_ = canvas.DrawLine(pen, walk.Point{X: inner.X + inner.Width, Y: inner.Y}, walk.Point{X: inner.X, Y: inner.Y + inner.Height})
}

// thumbnail returns the cached bitmap for the current path, if it has been
// built already. Slow work happens in requestThumb.
func (t *mediaTile) thumbnail() *walk.Bitmap {
	if t.path == "" || t.thumb == nil {
		return nil
	}
	if t.thumbKey != t.thumbStateKey() {
		return nil
	}
	return t.thumb
}

func decodeImageFile(path string) (image.Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	img, _, derr := image.Decode(f)
	f.Close()
	if derr == nil {
		return img, nil
	}
	// BMP/TIFF/WEBP-ish fallbacks: let GDI+ try, we only need a thumbnail.
	bmp, berr := walk.NewBitmapFromFile(path)
	if berr != nil {
		return nil, derr
	}
	defer bmp.Dispose()
	return bmp.ToImage()
}

// letterbox scales src to fit inside w×h and centers it on a light background.
func letterbox(src image.Image, w, h int) *image.RGBA {
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	bg := color.RGBA{R: 243, G: 244, B: 246, A: 255}
	draw.Draw(dst, dst.Bounds(), &image.Uniform{C: bg}, image.Point{}, draw.Src)

	sb := src.Bounds()
	sw, sh := sb.Dx(), sb.Dy()
	if sw <= 0 || sh <= 0 {
		return dst
	}
	scale := math.Min(float64(w)/float64(sw), float64(h)/float64(sh))
	dw := int(math.Round(float64(sw) * scale))
	dh := int(math.Round(float64(sh) * scale))
	if dw < 1 {
		dw = 1
	}
	if dh < 1 {
		dh = 1
	}
	ox, oy := (w-dw)/2, (h-dh)/2
	for y := 0; y < dh; y++ {
		sy := sb.Min.Y + y*sh/dh
		for x := 0; x < dw; x++ {
			sx := sb.Min.X + x*sw/dw
			r, g, b, a := src.At(sx, sy).RGBA()
			if a == 0 {
				continue
			}
			dst.SetRGBA(ox+x, oy+y, color.RGBA{R: uint8(r >> 8), G: uint8(g >> 8), B: uint8(b >> 8), A: 255})
		}
	}
	return dst
}

// --- ffmpeg / video thumbnails ----------------------------------------

var (
	ffmpegOnce sync.Once
	ffmpegBin  string
)

func findFFmpeg() string {
	ffmpegOnce.Do(func() {
		exe, err := os.Executable()
		if err == nil {
			dir := filepath.Dir(exe)
			for _, cand := range []string{
				filepath.Join(dir, "ffmpeg.exe"),
				filepath.Join(dir, "bin", "ffmpeg.exe"),
			} {
				if fileExists(cand) {
					ffmpegBin = cand
					return
				}
			}
		}
		if p, err := exec.LookPath("ffmpeg"); err == nil {
			ffmpegBin = p
		}
	})
	return ffmpegBin
}

func (a *App) videoThumbFile(video string) (string, error) {
	dir := filepath.Join(a.cfg.Settings.WorkDir, "cache", "thumbs")
	if strings.TrimSpace(a.cfg.Settings.WorkDir) == "" {
		return "", fmt.Errorf(L("工作目录为空", "Work directory is empty"))
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	sum := sha1.Sum([]byte(video))
	out := filepath.Join(dir, fmt.Sprintf("%x.png", sum[:8]))
	if fileExists(out) {
		return out, nil
	}
	ff := findFFmpeg()
	if ff == "" {
		return "", fmt.Errorf(L("未找到 ffmpeg", "ffmpeg not found"))
	}
	args := []string{
		"-hide_banner", "-loglevel", "error", "-y",
		"-ss", "0.2", "-i", video, "-frames:v", "1",
		"-vf", fmt.Sprintf("scale=%d:-2", thumbW*thumbScale), out,
	}
	cmd := exec.Command(ff, args...)
	cmd.SysProcAttr = hiddenProcAttr()
	if err := cmd.Run(); err != nil || !fileExists(out) {
		// Some containers refuse seeking before the first keyframe.
		args = []string{
			"-hide_banner", "-loglevel", "error", "-y",
			"-i", video, "-frames:v", "1",
			"-vf", fmt.Sprintf("scale=%d:-2", thumbW*thumbScale), out,
		}
		cmd = exec.Command(ff, args...)
		cmd.SysProcAttr = hiddenProcAttr()
		if err2 := cmd.Run(); err2 != nil || !fileExists(out) {
			return "", fmt.Errorf(L("无法提取视频首帧", "Could not extract the first video frame"))
		}
	}
	return out, nil
}

// --- open / preview ----------------------------------------------------

var procShellExecute = syscall.NewLazyDLL("shell32.dll").NewProc("ShellExecuteW")

func openWithShell(path string) {
	verb, _ := syscall.UTF16PtrFromString("open")
	file, _ := syscall.UTF16PtrFromString(path)
	procShellExecute.Call(0,
		uintptr(unsafe.Pointer(verb)),
		uintptr(unsafe.Pointer(file)),
		0, 0, 1 /* SW_SHOWNORMAL */)
}

func (a *App) previewImage(path string) {
	bmp, err := walk.NewBitmapFromFile(path)
	if err != nil {
		walkMsgErr(a, L("无法预览", "Cannot preview"), L("这个图片格式无法解码：\n", "This image format cannot be decoded:\n")+path+"\n\n"+err.Error())
		return
	}
	dlg, err := walk.NewDialog(a.mw)
	if err != nil {
		bmp.Dispose()
		return
	}
	dlg.SetTitle(filepath.Base(path) + L(" — 预览", " — Preview"))
	_ = dlg.SetSize(walk.Size{Width: 1000, Height: 700})
	_ = dlg.SetMinMaxSize(walk.Size{Width: 520, Height: 380}, walk.Size{})
	root := walk.NewVBoxLayout()
	root.SetMargins(walk.Margins{HNear: 10, VNear: 10, HFar: 10, VFar: 10})
	root.SetSpacing(8)
	_ = dlg.SetLayout(root)

	iv, err := walk.NewImageView(dlg)
	if err != nil {
		bmp.Dispose()
		return
	}
	iv.SetMode(walk.ImageViewModeShrink)
	_ = iv.SetImage(bmp)
	_ = root.SetStretchFactor(iv, 1)

	row, _ := newRow(dlg)
	_, _ = walk.NewHSpacer(row)
	openBtn := newButton(row, L("用默认程序打开", "Open with default app"), 144)
	closeBtn := newButton(row, L("关闭", "Close"), 88)
	_ = dlg.SetDefaultButton(closeBtn)
	_ = dlg.SetCancelButton(closeBtn)
	openBtn.Clicked().Attach(func() { openWithShell(path) })
	closeBtn.Clicked().Attach(func() { dlg.Accept() })
	dlg.Closing().Attach(func(canceled *bool, reason walk.CloseReason) {
		_ = iv.SetImage(nil)
		bmp.Dispose()
	})
	dlg.Run()
}

// --- audio audition (MCI) ---------------------------------------------

var (
	procMciSendString     = syscall.NewLazyDLL("winmm.dll").NewProc("mciSendStringW")
	procMciGetErrorString = syscall.NewLazyDLL("winmm.dll").NewProc("mciGetErrorStringW")

	audioMu      sync.Mutex
	audioPlaying string
)

func mciCmd(cmd string) error {
	p, err := syscall.UTF16PtrFromString(cmd)
	if err != nil {
		return err
	}
	r, _, _ := procMciSendString.Call(uintptr(unsafe.Pointer(p)), 0, 0, 0)
	if r == 0 {
		return nil
	}
	buf := make([]uint16, 256)
	procMciGetErrorString.Call(r, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	return fmt.Errorf("MCI %d: %s", r, syscall.UTF16ToString(buf))
}

// mciQuery runs an MCI query (e.g. "status h3aud mode") and returns its answer.
func mciQuery(cmd string) string {
	buf := make([]uint16, 128)
	p, err := syscall.UTF16PtrFromString(cmd)
	if err != nil {
		return ""
	}
	r, _, _ := procMciSendString.Call(uintptr(unsafe.Pointer(p)), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), 0)
	if r != 0 {
		return ""
	}
	return strings.ToLower(strings.TrimSpace(syscall.UTF16ToString(buf)))
}

func stopAudioMCI() {
	_ = mciCmd("stop h3aud")
	_ = mciCmd("close h3aud")
}

func playAudioFile(path string) error {
	stopAudioMCI()
	quoted := `"` + path + `"`
	if err := mciCmd("open " + quoted + " alias h3aud"); err != nil {
		if e2 := mciCmd("open " + quoted + " type mpegvideo alias h3aud"); e2 != nil {
			if e3 := mciCmd("open " + quoted + " type waveaudio alias h3aud"); e3 != nil {
				return err
			}
		}
	}
	if err := mciCmd("play h3aud"); err != nil {
		stopAudioMCI()
		return err
	}
	return nil
}

func audioIsPlaying(path string) bool {
	audioMu.Lock()
	defer audioMu.Unlock()
	return path != "" && audioPlaying == path
}

func (a *App) toggleAudio(path string) {
	audioMu.Lock()
	already := audioPlaying == path
	audioMu.Unlock()
	if already {
		a.stopAudio()
		return
	}
	a.stopAudio()
	if err := playAudioFile(path); err != nil {
		// m4a/flac/ogg often fail in MCI; fall back to the default player.
		openWithShell(path)
		a.setStatus(L("已用系统播放器打开：", "Opened in the system player: ") + filepath.Base(path))
		return
	}
	audioMu.Lock()
	audioPlaying = path
	audioMu.Unlock()
	a.setStatus(L("试听中：", "Auditioning: ") + filepath.Base(path) + L("（再点一次停止）", " (click again to stop)"))
	a.invalidateTiles()
}

func (a *App) stopAudio() {
	stopAudioMCI()
	audioMu.Lock()
	had := audioPlaying != ""
	audioPlaying = ""
	audioMu.Unlock()
	if had {
		a.setStatus(L("已停止试听", "Audition stopped"))
	}
	a.invalidateTiles()
}

func (a *App) invalidateTiles() {
	for _, t := range a.tiles {
		t.cw.Invalidate()
	}
}

// checkAudioState clears the "playing" badge once MCI reaches the end.
func (a *App) checkAudioState() {
	deferLogPanic("audio.watch")
	audioMu.Lock()
	cur := audioPlaying
	audioMu.Unlock()
	if cur == "" {
		return
	}
	switch mciQuery("status h3aud mode") {
	case "playing", "paused", "seeking":
		return
	}
	stopAudioMCI()
	audioMu.Lock()
	audioPlaying = ""
	audioMu.Unlock()
	a.invalidateTiles()
}

func (a *App) audioWatch() {
	for {
		time.Sleep(900 * time.Millisecond)
		if a.closing {
			return
		}
		a.mw.Synchronize(a.checkAudioState)
		if a.closing {
			return
		}
	}
}
