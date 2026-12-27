package main

import (
	"context"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"

	"telah3/internal/core"
	"telah3/internal/engine"
	"telah3/internal/engine/oneshot"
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
	audio       bool   // legacy: kept for guiTest compat
	audioMode   string // none|generate|voiceRef|track (Phase 5.5)
	prefix      string
	lora        loraOption
	upscaleMode string
	videoPath   string
	outPath     string // fixed output path (queue tasks); empty = auto-number
}

type plan = core.RenderPlan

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
	if in.mode == modeUpscale {
		return buildUpscalePlan(s, in)
	}
	exe := s.ExePath()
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
	ckptPath := findModelFile(s, "diffusion_models", ckpt)
	if ckptPath == "" {
		return nil, fmt.Errorf(L("找不到模型 %s\n\n已查找：\n  %s\n  %s\n  %s", "Model not found: %s\n\nSearched:\n  %s\n  %s\n  %s"), ckpt,
			filepath.Join(s.WorkDir, "models", "diffusion_models"),
			filepath.Join(s.ComfyModelsDir, "diffusion_models"),
			L("扫描记录的路径（可在设置中执行“递归扫描模型”）", "Scanned model paths (use Recursive Model Scan in Settings)"))
	}
	lora := in.lora
	if lora.File != "" {
		loraPath := findModelFile(s, "loras", lora.File)
		if loraPath == "" {
			return nil, fmt.Errorf(L("找不到 LoRA %s\n\n已查找：\n  %s\n  %s\n  %s", "LoRA not found: %s\n\nSearched:\n  %s\n  %s\n  %s"), lora.File,
				filepath.Join(s.WorkDir, "models", "loras"),
				filepath.Join(s.ComfyModelsDir, "loras"),
				L("扫描记录的路径（可在设置中执行“递归扫描模型”）", "Scanned model paths (use Recursive Model Scan in Settings)"))
		}
		lora.File = loraPath
	}

	promptPath, err := writePromptFile(s, in.mode, prompt)
	if err != nil {
		return nil, fmt.Errorf(L("写入提示词文件失败：%v", "Could not write prompt file: %v"), err)
	}

	args := []string{
		"render",
		"--offline",
		"--checkpoint", ckptPath,
		"--spark", "on",
	}
	args = append(args, loraArgs(lora)...)
	// Audio mode (Phase 5.5):
	//   none     → --audio none
	//   generate → --audio generate (explicit T2V speech)
	//   voiceRef → audio files stay as --ref (timbre) + --audio generate
	//   track    → first audio file becomes --audio <path> (dubbing track)
	am := in.audioMode
	if am == "" {
		if in.audio {
			am = "generate"
		} else {
			am = "none"
		}
	}
	if isImage {
		am = "none"
	}
	// Pass every resolved component by absolute path (cross-drive scan results
	// included) so render never depends on flat --models defaults.
	compArgs, err := core.BuildComponentArgs(s, core.ComponentOptions{
		CheckpointPath: ckptPath,
		NeedAudio:      am != "none",
	})
	if err != nil {
		return nil, err
	}
	args = append(args, compArgs...)
	args = append(args, "--size", size)
	// A still is a single-frame render: tela writes a .png instead of a video.
	frames := in.frames
	if isImage {
		frames = 1
	}
	args = append(args, "--frames", strconv.Itoa(frames))
	args = append(args, "--seed", strconv.Itoa(in.seed))
	var trackAudioPath string // set when mode=track
	switch am {
	case "none":
		args = append(args, "--audio", "none")
	case "generate":
		args = append(args, "--audio", "generate")
	case "voiceRef":
		args = append(args, "--audio", "generate")
	case "track":
		// First audio file becomes the output track; rest ignored.
		for _, a := range in.audios {
			if strings.TrimSpace(a) != "" {
				trackAudioPath = strings.TrimSpace(a)
				break
			}
		}
		if trackAudioPath != "" {
			args = append(args, "--audio", trackAudioPath)
		} else {
			args = append(args, "--audio", "generate")
		}
	}

	args = appendRefs(args, in.images)
	args = appendRefs(args, in.videos)
	// In track mode, the audio file went to --audio, not --ref.
	if am != "track" {
		args = appendRefs(args, in.audios)
	}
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

	outPath := in.outPath
	if strings.TrimSpace(outPath) == "" {
		var err error
		outPath, err = nextOutputPath(s.OutputDir, in.prefix, outputExt(isImage))
		if err != nil {
			return nil, err
		}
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
	return core.FindModelFile(s, subdir, name)
}

// findTextEncoder prefers a local W4A8/INT4 encoder (fast on sm_86) over the
// ComfyUI NVFP4 one, which would have to be dequantized on every run. A plain
// int8 or fp16 encoder still works; it is passed explicitly so tela never
// picks an unrelated text encoder that happens to sit in the same folder.
func findTextEncoder(s Settings) string {
	return core.FindTextEncoder(s)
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

func sanitizePrefix(s string) string {
	return core.SanitizePrefix(s)
}

func nextOutputPath(dir, prefix, ext string) (string, error) {
	return core.NextOutputPath(dir, prefix, ext)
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
	mode := a.mode()
	if mode == modeUpscale {
		st := a.upscale.State()
		return planInput{
			mode: modeUpscale, videoPath: st.Input, upscaleMode: st.Mode,
			prefix: a.prefixEdit.Text(),
		}, nil
	}
	in := planInput{
		size:        resolveSizeValue(a.sizeCombo.Text()),
		orientation: orientationValueAt(a.orientCombo.CurrentIndex()),
		vram:        vramValueAt(a.vramCombo.CurrentIndex()),
		seed:        int(a.seedEdit.Value()),
		audio:       a.audioChk.Checked(),
		audioMode:   audioModeAtIndex(a.audioModeCombo.CurrentIndex()),
		prefix:      a.prefixEdit.Text(),
		lora:        a.selectedLora(),
	}
	frames, err := strconv.Atoi(strings.TrimSpace(a.framesEdit.Text()))
	if err != nil {
		return in, fmt.Errorf(L("帧数不是整数", "Frame count is not an integer"))
	}
	in.frames = frames

	switch mode {
	case modeFL:
		st := a.fl.State()
		in.mode = modeFL
		in.prompt = st.Prompt
		in.images = st.Images
		in.videos = st.Videos
		in.audios = st.Audios
		in.firstFrame = st.FirstFrame
		in.lastFrame = st.LastFrame
	case modeImg:
		st := a.img.State()
		in.mode = modeImg
		in.prompt = st.Prompt
		in.images = st.Images
	case modeRef:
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
		in.audio = true
		in.audioMode = "generate"
	}
	return in, nil
}

func (a *App) startRender() {
	if a.isRunning() {
		walkMsgInfo(a, L("姝ｅ湪鐢熸垚", "Already rendering"), L("褰撳墠宸叉湁涓€鏉¤棰戝湪鐢熸垚锛岃鍏堢瓑寰呭畬鎴愭垨鐐瑰嚮鈥滃仠姝⑩€濄€?",
			"A video is already rendering. Wait for it to finish or click Stop."))
		return
	}
	// Phase 5: block oneshot while queue is running.
	if a.queueSvc != nil {
		if st := a.queueSvc.Status(); !st.OneshotAllowed {
			walkMsgInfo(a, L("队列运行中", "Queue running"), L("任务队列正在运行，oneshot 渲染已禁用。请暂停队列后再手动生成。",
				"Task queue is running; oneshot render is disabled. Pause the queue first."))
			return
		}
	}
	// Phase 5.5: the queue page has no renderable input.
	if a.mode() == modeQueue {
		walkMsgInfo(a, L("任务队列", "Task queue"), L("队列页没有可生成的任务。请切到功能页（生成图片/参考视频/首尾帧/超分）再点“开始生成”。",
			"The queue page has no renderable task. Switch to a workflow page first."))
		return
	}
	in, err := a.currentInput()
	if err != nil {
		if a.guiTest {
			a.finishGuiTest(false, "鍙傛暟鏈夎锛?"+err.Error(), "")
			return
		}
		walkMsgErr(a, L("鍙傛暟鏈夎", "Invalid settings"), err.Error())
		return
	}
	p, err := buildPlan(a.cfg.Settings, in)
	if err != nil {
		if a.guiTest {
			a.finishGuiTest(false, "鏃犳硶鐢熸垚锛?"+err.Error(), "")
			return
		}
		walkMsgErr(a, L("鏃犳硶鐢熸垚", "Cannot render"), err.Error())
		return
	}

	if miss := missingVCRuntime(a.cfg.Settings); len(miss) > 0 {
		msg := L("娓叉煋寮曟搸鏃犳硶鍚姩锛氱己灏?Microsoft C++ 杩愯搴撱€?",
			"The render engine cannot start: Microsoft C++ runtime files are missing.") + vcRuntimeHint(miss)
		if a.guiTest {
			a.finishGuiTest(false, msg, "")
			return
		}
		walkMsgErr(a, L("缂哄皯杩愯搴?", "Missing runtime"), msg)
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
	a.lastLine = L("宸插惎鍔紝姝ｅ湪鍔犺浇鏉冮噸鈥?", "Started, loading weights鈥?")
	a.mu.Unlock()

	a.enqueue(logEvent{text: "\r\n===== " + time.Now().Format("15:04:05") + L(" 寮€濮嬬敓鎴?=====\r\n", " render started =====\r\n"), last: L("寮€濮嬬敓鎴?", "Render started")})
	meta := L("杈撳嚭鏂囦欢锛?", "Output file: ") + p.OutPath + "\r\n"
	if p.PromptPath != "" {
		meta = L("鎻愮ず璇嶆枃浠讹細", "Prompt file: ") + p.PromptPath + "\r\n" + meta
	}
	if p.TempOutPath != "" {
		meta += L("瓒呭垎鍚庝細杞崲涓?24 fps銆?", "The upscaled result will be converted to 24 fps.") + "\r\n"
	}
	a.enqueue(logEvent{text: "> " + p.Display + "\r\n" + meta + "\r\n", last: L("鍚姩 tela", "Starting tela")})

	backend := oneshot.New(oneshot.Options{WorkDir: a.cfg.Settings.WorkDir, Env: a.cfg.Settings.Env(), OnLine: func(line string) {
		a.enqueue(logEvent{text: "  " + line + "\r\n", last: line})
	}})
	job, err := backend.Submit(context.Background(), engine.JobSpec{Plan: *p})
	if err != nil {
		a.mu.Lock()
		a.running = false
		a.cmd = nil
		a.runJob = nil
		a.mu.Unlock()
		a.setRunButtons(false)
		a.enqueue(logEvent{final: &finalInfo{status: L("鍚姩澶辫触锛?", "Startup failed: ") + err.Error(), text: "\r\n" + L("鍚姩澶辫触锛?", "Startup failed: ") + err.Error() + "\r\n"}})
		return
	}

	a.mu.Lock()
	a.runJob = job
	a.cmd = nil
	a.mu.Unlock()

	go func() {
		_, err := job.Wait(context.Background())
		a.finishRun(p, err)
	}()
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
	if code == 0 && p.TempOutPath != "" {
		if e := a.convertUpscaleFPS(p); e != nil {
			code = -1
			a.enqueue(logEvent{text: "\r\n" + L("转换为 24 fps 失败：", "Failed to convert output to 24 fps: ") + e.Error() + "\r\n"})
		}
	}
	a.mu.Lock()
	stopped := a.stopping
	a.running = false
	a.cmd = nil
	a.runJob = nil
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

// Tela preserves the source video's frame rate during upscaling. Normalize the
// completed result to the app-wide 24 fps output after tela has exited.
func (a *App) convertUpscaleFPS(p *plan) error {
	ffmpeg := findFFmpeg()
	if ffmpeg == "" {
		return fmt.Errorf(L("未找到 ffmpeg。", "ffmpeg was not found."))
	}
	args := []string{"-y", "-hide_banner", "-loglevel", "warning", "-i", p.TempOutPath,
		"-vf", "fps=24", "-fps_mode", "cfr", "-map", "0:v:0", "-map", "0:a?",
		"-c:v", "libx264", "-preset", "medium", "-crf", "16", "-c:a", "aac", "-b:a", "192k",
		"-movflags", "+faststart", p.OutPath}
	c := exec.Command(ffmpeg, args...)
	c.Dir = filepath.Dir(p.OutPath)
	c.SysProcAttr = hiddenProcAttr()
	a.mu.Lock()
	if a.stopping {
		a.mu.Unlock()
		return fmt.Errorf(L("任务已停止。", "Task was stopped."))
	}
	a.cmd = c
	a.mu.Unlock()
	out, err := c.CombinedOutput()
	a.mu.Lock()
	if a.cmd == c {
		a.cmd = nil
	}
	a.mu.Unlock()
	if len(out) > 0 {
		a.enqueue(logEvent{text: "  [ffmpeg] " + cleanLine(string(out)) + "\r\n"})
	}
	if err != nil {
		return err
	}
	_ = os.Remove(p.TempOutPath)
	return nil
}

func (a *App) stopRun() {
	a.mu.Lock()
	cmd := a.cmd
	job := a.runJob
	if ((cmd == nil || cmd.Process == nil) && job == nil) || a.stopping {
		a.mu.Unlock()
		return
	}
	a.stopping = true
	pid := 0
	if cmd != nil && cmd.Process != nil {
		pid = cmd.Process.Pid
	}
	a.mu.Unlock()

	a.enqueue(logEvent{text: "\r\n" + L("姝ｅ湪鍋滄锛坱askkill /T /F锛夆€?", "Stopping (taskkill /T /F)鈥?") + "\r\n", last: L("姝ｅ湪鍋滄", "Stopping")})
	if job != nil {
		_ = job.Cancel()
	}
	if cmd != nil && cmd.Process != nil && pid > 0 {
		kill := exec.Command("taskkill", "/PID", strconv.Itoa(pid), "/T", "/F")
		kill.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
		if err := kill.Run(); err != nil {
			_ = cmd.Process.Kill()
		}
	}
}

func (a *App) killForExit() {
	a.mu.Lock()
	cmd := a.cmd
	job := a.runJob
	a.stopping = true
	a.mu.Unlock()
	if job != nil {
		_ = job.Cancel()
	}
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
