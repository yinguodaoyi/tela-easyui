package main

import (
	"bufio"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const (
	checkpointFL2VA  = "minimax_h3_fl2va_pruned_int8_convrot.safetensors"
	checkpointRef2VA = "minimax_h3_ref2va_pruned_int8_convrot.safetensors"
	lora8Step        = "minimax_h3_fl2v_turbo_8step_v1.0_comfyui_bf16.safetensors"
	lora4Step        = "minimax_h3_ref2v_turbo_4step_v0.1_comfyui_bf16.safetensors"
	lora4StepFL768   = "minimax_h3_fl2v_turbo_4step_v1.0_768p_comfyui_bf16.safetensors"
	knots8Step       = "1.0,0.976744,0.947368,0.909091,0.857143,0.782609,0.666667,0.461538,0.0"
	// Four eval points on the shift-6/3 grid: q = 1, .75, .5, .25, then 0.
	knots4StepFL768 = "1.0,0.947368,0.857143,0.666667,0.0"

	createNoWindow        = 0x08000000
	createNewProcessGroup = 0x00000200
)

type planInput struct {
	mode        string // "ref2v" | "fl2va" | "image"
	prompt      string
	images      []string
	videos      []string
	audios      []string
	firstFrame  string
	lastFrame   string
	size        string
	orientation string
	vram        string
	frames      int
	seed        int
	audio       bool
	extraArgs   string
	prefix      string
	lora        loraOption
}

type plan struct {
	Exe        string
	Args       []string
	Display    string
	OutPath    string
	PromptPath string
	Mode       string
}

type finalInfo struct {
	text    string
	status  string
	success bool
	outPath string
}

type logEvent struct {
	text  string
	last  string
	final *finalInfo
}

// buildPlan validates everything and assembles the tela render command line.
func buildPlan(s Settings, in planInput) (*plan, error) {
	exe := s.exePath()
	if !fileExists(exe) {
		return nil, fmt.Errorf(L("找不到 tela 可执行文件：\n%s\n\n请在设置里检查“工作目录”（默认应为 <工作目录>\\bin\\tela.exe）",
			"tela executable not found:\n%s\n\nCheck the work directory in Settings (expected: <work dir>\\bin\\tela.exe)"), exe)
	}
	if !dirExists(s.WorkDir) {
		return nil, fmt.Errorf(L("工作目录不存在：\n%s", "Work directory does not exist:\n%s"), s.WorkDir)
	}
	if strings.TrimSpace(s.OutputDir) == "" {
		return nil, fmt.Errorf(L("视频输出目录为空，请先在设置里填写", "Video output folder is empty; set it in Settings"))
	}
	if err := ensureDir(s.OutputDir); err != nil {
		return nil, fmt.Errorf(L("无法创建输出目录 %s：%v", "Could not create output folder %s: %v"), s.OutputDir, err)
	}
	prompt := strings.TrimSpace(in.prompt)
	if prompt == "" {
		return nil, fmt.Errorf(L("提示词不能为空", "Prompt cannot be empty"))
	}
	isImage := in.mode == modeImg
	size := applyOrientation(strings.TrimSpace(in.size), in.orientation)
	if err := validateSize(size); err != nil {
		return nil, err
	}
	if !isImage {
		if err := validateFrames(in.frames); err != nil {
			return nil, err
		}
	}

	var missing []string
	checkFile := func(label, p string) {
		if strings.TrimSpace(p) != "" && !fileExists(p) {
			missing = append(missing, label+": "+p)
		}
	}
	for i, p := range in.images {
		checkFile(fmt.Sprintf(L("参考图片 %d", "Reference image %d"), i+1), p)
	}
	for i, p := range in.videos {
		checkFile(fmt.Sprintf(L("参考视频 %d", "Reference video %d"), i+1), p)
	}
	for i, p := range in.audios {
		checkFile(fmt.Sprintf(L("参考音频 %d", "Reference audio %d"), i+1), p)
	}
	checkFile(L("首帧", "First frame"), in.firstFrame)
	checkFile(L("尾帧", "Last frame"), in.lastFrame)
	if len(missing) > 0 {
		return nil, fmt.Errorf(L("以下文件不存在：\n%s", "These files do not exist:\n%s"), strings.Join(missing, "\n"))
	}

	ckpt := checkpointFL2VA
	if in.mode == "ref2v" {
		ckpt = checkpointRef2VA
	}
	if findModelFile(s, "diffusion_models", ckpt) == "" {
		return nil, fmt.Errorf(L("找不到模型 %s\n\n已查找：\n  %s\n  %s", "Model not found: %s\n\nSearched:\n  %s\n  %s"), ckpt,
			filepath.Join(s.WorkDir, "models", "diffusion_models"),
			filepath.Join(s.ComfyModelsDir, "diffusion_models"))
	}
	lora := in.lora
	if lora.File != "" && findModelFile(s, "loras", lora.File) == "" {
		return nil, fmt.Errorf(L("找不到 LoRA %s\n\n已查找：\n  %s\n  %s", "LoRA not found: %s\n\nSearched:\n  %s\n  %s"), lora.File,
			filepath.Join(s.WorkDir, "models", "loras"),
			filepath.Join(s.ComfyModelsDir, "loras"))
	}

	promptPath, err := writePromptFile(s, in.mode, prompt)
	if err != nil {
		return nil, fmt.Errorf(L("写入提示词文件失败：%v", "Could not write prompt file: %v"), err)
	}

	args := []string{
		"render",
		"--checkpoint", ckpt,
		"--spark", "on",
	}
	args = append(args, loraArgs(lora)...)
	if te := findTextEncoder(s); te != "" {
		args = append(args, "--text-encoder", te)
	}
	args = append(args, "--size", size)
	// A still is a single-frame render: tela writes a .png instead of a video.
	frames := in.frames
	if isImage {
		frames = 1
	}
	args = append(args, "--frames", strconv.Itoa(frames))
	args = append(args, "--seed", strconv.Itoa(in.seed))
	if !in.audio || isImage {
		args = append(args, "--audio", "none")
	}

	args = appendRefs(args, in.images)
	args = appendRefs(args, in.videos)
	args = appendRefs(args, in.audios)
	if in.mode == "fl2va" {
		if strings.TrimSpace(in.firstFrame) != "" {
			args = append(args, "--first-frame", strings.TrimSpace(in.firstFrame))
		}
		if strings.TrimSpace(in.lastFrame) != "" {
			args = append(args, "--last-frame", strings.TrimSpace(in.lastFrame))
		}
	}
	args = append(args, "--prompt", "@"+promptPath)
	args = append(args, vramArgs(in.vram)...)

	extra, err := splitArgs(in.extraArgs)
	if err != nil {
		return nil, err
	}
	args = append(args, extra...)

	outPath, err := nextOutputPath(s.OutputDir, in.prefix, outputExt(isImage))
	if err != nil {
		return nil, err
	}
	args = append(args, "-o", outPath)

	return &plan{
		Exe:        exe,
		Args:       args,
		Display:    joinCommand(exe, args),
		OutPath:    outPath,
		PromptPath: promptPath,
		Mode:       in.mode,
	}, nil
}

// loraArgs builds the sampler/schedule flags for the chosen acceleration LoRA.
func loraArgs(lora loraOption) []string {
	if lora.File == "" {
		// Base checkpoint, no distiller: native 25-step schedule.
		return []string{"--lora", "none", "--sampler", "euler", "--cfg", "1.0",
			"--shift", "6/3", "--steps", "25"}
	}
	weight := lora.Weight
	if weight == "" {
		weight = ":1.0"
	}
	args := []string{"--lora", lora.File + weight,
		"--sampler", lora.Sampler, "--cfg", "1.0", "--shift", lora.Shift}
	if lora.Knots != "" {
		args = append(args, "--knots", lora.Knots)
	} else if lora.Steps > 0 {
		args = append(args, "--steps", strconv.Itoa(lora.Steps))
	}
	return args
}

func appendRefs(args []string, paths []string) []string {
	for _, p := range paths {
		p = strings.TrimSpace(p)
		if p != "" {
			args = append(args, "--ref", p)
		}
	}
	return args
}

func findModelFile(s Settings, subdir, name string) string {
	roots := []string{filepath.Join(s.WorkDir, "models"), s.ComfyModelsDir}
	for _, root := range roots {
		if strings.TrimSpace(root) == "" {
			continue
		}
		p := filepath.Join(root, subdir, name)
		if fileExists(p) {
			return p
		}
	}
	return ""
}

// findTextEncoder prefers a local W4A8/INT4 encoder (fast on sm_86) over the
// ComfyUI NVFP4 one, which would have to be dequantized on every run. A plain
// int8 or fp16 encoder still works; it is passed explicitly so tela never
// picks an unrelated text encoder that happens to sit in the same folder.
func findTextEncoder(s Settings) string {
	roots := []string{filepath.Join(s.WorkDir, "models"), s.ComfyModelsDir}
	var best []string
	for _, root := range roots {
		if strings.TrimSpace(root) == "" {
			continue
		}
		dir := filepath.Join(root, "text_encoders")
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			n := strings.ToLower(e.Name())
			if e.IsDir() || !strings.HasSuffix(n, ".safetensors") || !strings.Contains(n, "minimax_h3") {
				continue
			}
			best = append(best, filepath.Join(dir, e.Name()))
		}
	}
	rank := func(p string) int {
		n := strings.ToLower(p)
		switch {
		case strings.Contains(n, "int4"), strings.Contains(n, "w4a8"):
			return 0
		case strings.Contains(n, "int8"), strings.Contains(n, "w8a8"):
			return 1
		case strings.Contains(n, "nvfp4"):
			return 2
		}
		return 3
	}
	sort.SliceStable(best, func(i, j int) bool { return rank(best[i]) < rank(best[j]) })
	if len(best) > 0 {
		return best[0]
	}
	return ""
}

func writePromptFile(s Settings, mode, prompt string) (string, error) {
	dir := filepath.Join(s.WorkDir, "prompts")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	base := fmt.Sprintf("prompt_%s_%s", mode, time.Now().Format("20060102_150405"))
	p := filepath.Join(dir, base+".txt")
	for i := 1; fileExists(p); i++ {
		p = filepath.Join(dir, fmt.Sprintf("%s_%02d.txt", base, i))
	}
	if !strings.HasSuffix(prompt, "\n") {
		prompt += "\n"
	}
	if err := os.WriteFile(p, []byte(prompt), 0o644); err != nil {
		return "", err
	}
	return p, nil
}

const (
	fpsH3        = 24
	maxSecondsH3 = 60
	// 1433 = 17*84+5, the last valid 17k+5 frame count within 60 s at 24 fps.
	maxFramesH3 = 17*84 + 5
)

// framesForSeconds converts a requested duration to the nearest legal 17k+5
// frame count (duration = (frames-1)/24) and returns the real duration.
func framesForSeconds(sec float64) (int, float64) {
	if sec < 0.1 {
		sec = 0.1
	}
	if sec > maxSecondsH3 {
		sec = maxSecondsH3
	}
	target := int(math.Round(sec*fpsH3)) + 1
	k := int(math.Round(float64(target-5) / 17))
	if k < 0 {
		k = 0
	}
	n := 17*k + 5
	if n > maxFramesH3 {
		n = maxFramesH3
	}
	return n, secondsForFrames(n)
}

func secondsForFrames(n int) float64 {
	if n <= 1 {
		return 0
	}
	return float64(n-1) / fpsH3
}

func parseSecondsText(s string) (float64, error) {
	s = strings.TrimSpace(s)
	s = strings.TrimSuffix(s, "秒")
	s = strings.TrimSuffix(s, "s")
	s = strings.TrimSuffix(s, "S")
	s = strings.ReplaceAll(strings.TrimSpace(s), ",", ".")
	if s == "" {
		return 0, fmt.Errorf(L("时长不能为空", "Length cannot be empty"))
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0, fmt.Errorf(L("时长格式不对：%s（示例：3 或 4.5，单位秒）",
			"Invalid length: %s (example: 3 or 4.5, in seconds)"), s)
	}
	if v <= 0 {
		return 0, fmt.Errorf(L("时长必须大于 0 秒", "Length must be greater than 0 s"))
	}
	return v, nil
}

func formatSeconds(sec float64) string {
	return strings.TrimSuffix(strings.TrimSuffix(strconv.FormatFloat(sec, 'f', 1, 64), ".0"), ".") + L(" 秒", "s")
}

func validateFrames(n int) error {
	if n < 5 || (n-5)%17 != 0 {
		return fmt.Errorf(L("帧数必须是 17k+5（合法值：5, 22, 39, 56, 73, 90, 107, 124 …），当前为 %d",
			"Frame count must be 17k+5 (valid: 5, 22, 39, 56, 73, 90, 107, 124 …); got %d"), n)
	}
	if n > maxFramesH3 {
		return fmt.Errorf(L("最长 60 秒（24 fps 时最多 %d 帧），当前为 %d",
			"Maximum 60 s (%d frames at 24 fps); got %d"), maxFramesH3, n)
	}
	return nil
}

func validateSize(s string) error {
	v := strings.ToLower(strings.TrimSpace(s))
	if v == "" {
		return fmt.Errorf(L("分辨率不能为空", "Resolution cannot be empty"))
	}
	if strings.HasSuffix(v, "mp") {
		if _, err := strconv.ParseFloat(strings.TrimSuffix(v, "mp"), 64); err == nil {
			return nil
		}
		return fmt.Errorf(L("分辨率格式不对：%s（示例：0.92mp 或 1280x704）",
			"Invalid resolution: %s (example: 0.92mp or 1280x704)"), s)
	}
	parts := strings.Split(v, "x")
	if len(parts) != 2 {
		return fmt.Errorf(L("分辨率格式不对：%s（示例：0.92mp 或 1280x704）",
			"Invalid resolution: %s (example: 0.92mp or 1280x704)"), s)
	}
	w, err1 := strconv.Atoi(strings.TrimSpace(parts[0]))
	h, err2 := strconv.Atoi(strings.TrimSpace(parts[1]))
	if err1 != nil || err2 != nil || w <= 0 || h <= 0 {
		return fmt.Errorf(L("分辨率格式不对：%s（示例：1280x704）", "Invalid resolution: %s (example: 1280x704)"), s)
	}
	if w%32 != 0 || h%32 != 0 {
		return fmt.Errorf(L("宽高必须是 32 的倍数，当前为 %dx%d", "Width and height must be multiples of 32; got %dx%d"), w, h)
	}
	return nil
}

var invalidPrefix = regexp.MustCompile(`[\\/:*?"<>|\x00-\x1f]`)

func sanitizePrefix(s string) string {
	s = invalidPrefix.ReplaceAllString(strings.TrimSpace(s), "_")
	s = strings.Trim(s, " .")
	if r := []rune(s); len(r) > 80 {
		s = string(r[:80])
	}
	if s == "" {
		s = "h3"
	}
	return s
}

func nextOutputPath(dir, prefix, ext string) (string, error) {
	if strings.TrimSpace(ext) == "" {
		ext = ".mp4"
	}
	prefix = sanitizePrefix(prefix)
	re := regexp.MustCompile(`(?i)^` + regexp.QuoteMeta(prefix) + `_(\d+)` + regexp.QuoteMeta(ext) + `$`)
	max := 0
	entries, err := os.ReadDir(dir)
	if err != nil && !os.IsNotExist(err) {
		return "", err
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		m := re.FindStringSubmatch(e.Name())
		if m == nil {
			continue
		}
		if n, err := strconv.Atoi(m[1]); err == nil && n > max {
			max = n
		}
	}
	return filepath.Join(dir, fmt.Sprintf("%s_%04d%s", prefix, max+1, ext)), nil
}

// outputExt is the file extension a mode writes: stills are .png, videos .mp4.
func outputExt(isImage bool) string {
	if isImage {
		return ".png"
	}
	return ".mp4"
}

// splitArgs parses the "extra args" line the way a Windows command line would.
func splitArgs(s string) ([]string, error) {
	var args []string
	var cur strings.Builder
	inQuotes := false
	has := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c == '\\' && i+1 < len(s) && s[i+1] == '"':
			cur.WriteByte('"')
			i++
			has = true
		case c == '"':
			inQuotes = !inQuotes
			has = true
		case (c == ' ' || c == '\t' || c == '\r' || c == '\n') && !inQuotes:
			if has {
				args = append(args, cur.String())
				cur.Reset()
				has = false
			}
		default:
			cur.WriteByte(c)
			has = true
		}
	}
	if inQuotes {
		return nil, fmt.Errorf(L("“额外参数”里的引号没有闭合", "Unclosed quote in extra args"))
	}
	if has {
		args = append(args, cur.String())
	}
	return args, nil
}

// --- execution ---------------------------------------------------------

var ansiRe = regexp.MustCompile(`\x1b\[[0-9;?]*[a-zA-Z]`)

func cleanLine(s string) string {
	s = ansiRe.ReplaceAllString(s, "")
	s = strings.ReplaceAll(s, "\t", "    ")
	return strings.TrimRight(s, " ")
}

func (a *App) currentInput() (planInput, error) {
	idx := a.tabs.CurrentIndex()
	in := planInput{
		size:        resolveSizeValue(a.sizeCombo.Text()),
		orientation: orientationValueAt(a.orientCombo.CurrentIndex()),
		vram:        vramValueAt(a.vramCombo.CurrentIndex()),
		seed:        int(a.seedEdit.Value()),
		audio:       a.audioChk.Checked(),
		extraArgs:   a.extraEdit.Text(),
		prefix:      a.prefixEdit.Text(),
		lora:        a.selectedLora(),
	}
	frames, err := strconv.Atoi(strings.TrimSpace(a.framesCombo.Text()))
	if err != nil {
		return in, fmt.Errorf(L("帧数不是整数", "Frame count is not an integer"))
	}
	in.frames = frames

	switch idx {
	case 1:
		st := a.fl.State()
		in.mode = modeFL
		in.prompt = st.Prompt
		in.images = st.Images
		in.videos = st.Videos
		in.audios = st.Audios
		in.firstFrame = st.FirstFrame
		in.lastFrame = st.LastFrame
	case 2:
		st := a.img.State()
		in.mode = modeImg
		in.prompt = st.Prompt
		in.images = st.Images
	default:
		st := a.ref.State()
		in.mode = modeRef
		in.prompt = st.Prompt
		in.images = st.Images
		in.videos = st.Videos
		in.audios = st.Audios
	}
	if a.guiTest {
		in.prompt = "A red apple on a wooden table, slow push in, soft window light."
		in.size = "640x384"
		in.frames = 22
		in.seed = 1
		in.prefix = "guitest"
		in.extraArgs = ""
		in.audio = true
	}
	return in, nil
}

func (a *App) startRender() {
	if a.isRunning() {
		walkMsgInfo(a, L("正在生成", "Already rendering"), L("当前已有一条视频在生成，请先等待完成或点击“停止”。",
			"A video is already rendering. Wait for it to finish or click Stop."))
		return
	}
	in, err := a.currentInput()
	if err != nil {
		if a.guiTest {
			a.finishGuiTest(false, "参数有误："+err.Error(), "")
			return
		}
		walkMsgErr(a, L("参数有误", "Invalid settings"), err.Error())
		return
	}
	p, err := buildPlan(a.cfg.Settings, in)
	if err != nil {
		if a.guiTest {
			a.finishGuiTest(false, "无法生成："+err.Error(), "")
			return
		}
		walkMsgErr(a, L("无法生成", "Cannot render"), err.Error())
		return
	}

	if miss := missingVCRuntime(a.cfg.Settings); len(miss) > 0 {
		msg := L("渲染引擎无法启动：缺少 Microsoft C++ 运行库。",
			"The render engine cannot start: Microsoft C++ runtime files are missing.") + vcRuntimeHint(miss)
		if a.guiTest {
			a.finishGuiTest(false, msg, "")
			return
		}
		walkMsgErr(a, L("缺少运行库", "Missing runtime"), msg)
		return
	}

	a.collectUI()
	_ = saveConfig(a.cfgPath, a.cfg)

	a.setRunButtons(true)
	a.beginProgress()
	a.mu.Lock()
	a.running = true
	a.stopping = false
	a.runStart = time.Now()
	a.lastLine = L("已启动，正在加载权重…", "Started, loading weights…")
	a.mu.Unlock()

	a.enqueue(logEvent{text: "\r\n===== " + time.Now().Format("15:04:05") + L(" 开始生成 =====\r\n", " render started =====\r\n"), last: L("开始生成", "Render started")})
	a.enqueue(logEvent{text: "> " + p.Display + "\r\n" + L("提示词文件：", "Prompt file: ") + p.PromptPath + "\r\n" + L("输出文件：", "Output file: ") + p.OutPath + "\r\n\r\n", last: L("启动 tela", "Starting tela")})

	cmd := exec.Command(p.Exe, p.Args...)
	cmd.Dir = a.cfg.Settings.WorkDir
	cmd.Env = a.cfg.Settings.env()
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: createNoWindow | createNewProcessGroup,
	}

	pr, pw := io.Pipe()
	cmd.Stdout = pw
	cmd.Stderr = pw

	if err := cmd.Start(); err != nil {
		pw.Close()
		a.mu.Lock()
		a.running = false
		a.cmd = nil
		a.mu.Unlock()
		a.setRunButtons(false)
		a.enqueue(logEvent{final: &finalInfo{status: L("启动失败：", "Startup failed: ") + err.Error(), text: "\r\n" + L("启动失败：", "Startup failed: ") + err.Error() + "\r\n"}})
		return
	}

	a.mu.Lock()
	a.cmd = cmd
	a.mu.Unlock()

	pumpDone := make(chan struct{})
	go func() {
		a.pumpOutput(pr)
		close(pumpDone)
	}()
	go func() {
		err := cmd.Wait()
		pw.Close()
		<-pumpDone
		a.finishRun(p, err)
	}()
}

func (a *App) pumpOutput(r io.Reader) {
	br := bufio.NewReaderSize(r, 64*1024)
	for {
		chunk, err := br.ReadString('\n')
		if chunk != "" {
			for _, line := range strings.FieldsFunc(chunk, func(c rune) bool { return c == '\r' || c == '\n' }) {
				line = cleanLine(line)
				if line == "" {
					continue
				}
				a.enqueue(logEvent{text: "  " + line + "\r\n", last: line})
			}
		}
		if err != nil {
			return
		}
	}
}

func (a *App) finishRun(p *plan, err error) {
	code := 0
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else {
			code = -1
		}
	}
	a.mu.Lock()
	stopped := a.stopping
	a.running = false
	a.cmd = nil
	elapsed := time.Since(a.runStart)
	a.mu.Unlock()

	el := elapsed.Round(time.Second)
	status := ""
	text := ""
	success := false
	switch {
	case stopped:
		status = fmt.Sprintf(L("已停止 · 用时 %s", "Stopped · %s elapsed"), shortDuration(el))
		text = "\r\n===== " + L("已手动停止（", " stopped manually (") + shortDuration(el) + L("） =====", ") =====") + "\r\n"
	case code == 0:
		success = true
		info := ""
		if st, e := os.Stat(p.OutPath); e == nil {
			info = fmt.Sprintf(" · %.2f MB", float64(st.Size())/(1024*1024))
		}
		status = L("完成", "Done") + fmt.Sprintf(" · exit=0 · ") + L("用时 ", "elapsed ") + shortDuration(el) + info + " · " + p.OutPath
		text = "\r\n===== " + L("完成", "Done") + " · exit=0 · " + L("用时 ", "elapsed ") + shortDuration(el) + info + " =====" + "\r\n"
	default:
		status = L("失败", "Failed") + fmt.Sprintf(" · exit=%d · ", code) + L("用时 ", "elapsed ") + shortDuration(el) + L("（详见上方日志）", " (see the log above)")
		text = fmt.Sprintf("\r\n===== %s · exit=%d · ", L("结束", "Finished"), code) + L("用时 ", "elapsed ") + shortDuration(el) + " =====\r\n"
	}
	a.enqueue(logEvent{final: &finalInfo{text: text, status: status, success: success, outPath: p.OutPath}})
}

func (a *App) stopRun() {
	a.mu.Lock()
	cmd := a.cmd
	if cmd == nil || cmd.Process == nil || a.stopping {
		a.mu.Unlock()
		return
	}
	a.stopping = true
	pid := cmd.Process.Pid
	a.mu.Unlock()

	a.enqueue(logEvent{text: "\r\n" + L("正在停止（taskkill /T /F）…", "Stopping (taskkill /T /F)…") + "\r\n", last: L("正在停止", "Stopping")})
	kill := exec.Command("taskkill", "/PID", strconv.Itoa(pid), "/T", "/F")
	kill.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
	if err := kill.Run(); err != nil {
		_ = cmd.Process.Kill()
	}
}

func (a *App) killForExit() {
	a.mu.Lock()
	cmd := a.cmd
	a.stopping = true
	a.mu.Unlock()
	if cmd == nil || cmd.Process == nil {
		return
	}
	kill := exec.Command("taskkill", "/PID", strconv.Itoa(cmd.Process.Pid), "/T", "/F")
	kill.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
	_ = kill.Run()
}

func (a *App) isRunning() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.running
}

// finishGuiTest writes the automated smoke-test verdict and closes the window.
func (a *App) finishGuiTest(ok bool, status, outPath string) {
	dir := a.cfg.Settings.OutputDir
	_ = os.MkdirAll(dir, 0o755)
	res := fmt.Sprintf("success=%v\nstatus=%s\noutput=%s\n", ok, status, outPath)
	_ = os.WriteFile(filepath.Join(dir, "guitest-result.txt"), []byte(res), 0o644)
	go func() {
		time.Sleep(600 * time.Millisecond)
		a.mw.Synchronize(func() {
			a.closing = true
			a.mw.Close()
		})
	}()
}

func (a *App) enqueue(ev logEvent) {
	select {
	case a.logCh <- ev:
	default:
		go func() {
			select {
			case a.logCh <- ev:
			case <-time.After(5 * time.Second):
			}
		}()
	}
}

func (a *App) startLogPump() {
	go func() {
		var buf strings.Builder
		flush := func() {
			if buf.Len() == 0 {
				return
			}
			s := buf.String()
			buf.Reset()
			a.mw.Synchronize(func() { a.appendLogUI(s) })
		}
		applyFinal := func(f *finalInfo) {
			a.mw.Synchronize(func() {
				if f.text != "" {
					a.appendLogUI(f.text)
				}
				a.setRunButtons(false)
				a.setStatus(f.status)
				a.endProgress(f.success, f.status)
				if f.success && f.outPath != "" {
					a.refreshOutputPreview()
				}
				if a.guiTest {
					a.finishGuiTest(f.success, f.status, f.outPath)
				}
			})
		}
		ticker := time.NewTicker(150 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case ev, ok := <-a.logCh:
				if !ok {
					flush()
					return
				}
				if ev.text != "" {
					buf.WriteString(ev.text)
				}
				if ev.last != "" {
					a.mu.Lock()
					a.lastLine = ev.last
					a.mu.Unlock()
				}
				if ev.final != nil {
					flush()
					applyFinal(ev.final)
				}
				if buf.Len() > 64*1024 {
					flush()
				}
			case <-ticker.C:
				flush()
				a.mw.Synchronize(a.refreshRunStatus)
			}
		}
	}()
}

func shortDuration(d time.Duration) string {
	d = d.Round(time.Second)
	if d < time.Minute {
		return fmt.Sprintf(L("%d 秒", "%ds"), int(d.Seconds()))
	}
	return fmt.Sprintf(L("%d 分 %02d 秒", "%dm %02ds"), int(d/time.Minute), int(d/time.Second)%60)
}

func hiddenProcAttr() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: createNoWindow | createNewProcessGroup,
	}
}
