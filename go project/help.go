package main

import (
	"strings"
	"unicode/utf16"

	"github.com/lxn/walk"
	"github.com/lxn/win"
)

// helpSection is one entry in the in-app help document. The same structure is
// rendered into a read-only, scrollable dark TextEdit and used by the TOC.
type helpSection struct {
	title string
	body  string
}

func helpSectionsZH() []helpSection {
	return []helpSection{
		{
			title: "概述",
			body: strings.Join([]string{
				"Tela-EasyUI 是基于 tela 和 MiniMax H3 作为人工智能引擎的生图生视频工具软件。可以使用本地显卡 GPU 计算，不需要 token。生成 10 秒钟视频小于 10 分钟。",
				"",
				"显卡支持 NVIDIA 的 20 系列、30 系列、40 系列、50 系列及未来系列显卡。性价比最高的是 30 系显卡，如 3060 8G、3080 Ti 12G 和 3070 Ti 16G 等；显卡系列越高，生成渲染速度越快。",
				"",
				"Windows 版本需要安装 NVIDIA 官方显卡驱动，CUDA 为 12.x 版本以上，推荐 CUDA 13.x 版本。上一段所列的系列显卡，只要安装官方显卡驱动，CUDA 版本默认是支持的。",
				"",
				"核心特点：",
				"  • 本地 GPU 渲染，无需云端 token，绿色便携免安装。",
				"  • 支持文生图/参考图生图、参考生成视频、首尾帧视频、视频超分。",
				"  • 内置提示词向导、任务队列、模型下载、输出自动编号。",
				"  • 设置中可切换中文/英文界面。",
				"",
				"推荐流程：",
				"  1. 先在设置中确认模型目录与输出文件夹。",
				"  2. 首次使用建议先用较小分辨率和较短时长测试。",
				"  3. 视频通常先低分辨率生成（480p/720p），再用超分放大，更省时间。",
				"  4. 批量任务使用“加入队列”后统一执行，期间可以离开电脑。",
			}, "\r\n"),
		},
		{
			title: "1  生成图片",
			body: strings.Join([]string{
				"生成图片支持文字生成图片以及参考图生成图片，输出为图片文件，并按前缀自动编号，避免覆盖旧文件。",
				"",
				"具体操作如下：",
				"  1. 在左侧导航选择“生成图片”。",
				"  2. 在提示词输入框填写画面描述（主体、场景、构图、光线、风格等）。",
				"  3. （可选）点击“提示词向导”，按步骤选择主体、构图、灯光与风格，自动生成提示词。",
				"  4. （可选）添加参考图：点击参考图卡片选择图片，或将图片拖入窗口；右键可清除。",
				"  5. 设置分辨率/方向、VRAM 档位、随机种子、输出文件夹与文件名前缀。",
				"  6. 点击“开始生成”，完成后可在输出目录查看图片。",
				"",
				"参数提示：",
				"  • 分辨率/方向：显存不足时优先降低分辨率。",
				"  • VRAM：auto 适合多数情况；显存紧张时选更保守档位。",
				"  • 随机种子：固定种子便于复现相近结果，随机种子便于探索不同效果。",
			}, "\r\n"),
		},
		{
			title: "2  参考生成视频",
			body: strings.Join([]string{
				"可以参考图片、音频、视频生成视频。",
				"",
				"参考图片：可以是视频中主角的参考图，可提供一张图片，或者一张全身图加以上脸部特写；支持定义多个角色；也可以定义视频场景，支持定义多个场景。",
				"参考声音：可以指定视频中主角的声音，可以直接提供配音音轨让虚拟角色配合表演，也可以提供参考音色让虚拟角色念台词；还可以用文字描述声音特色，让虚拟角色自己合成嗓音念台词。",
				"参考视频：可以让虚拟角色参考表演，或者用参考视频提供摄影机运动参考。",
				"",
				"具体操作如下：",
				"  1. 在左侧导航选择“参考生成视频”。",
				"  2. 填写提示词，描述角色、场景、动作、镜头、声音/台词要求。",
				"  3. （可选）使用提示词向导按 11 步生成结构化提示词（作品类型/风格、角色、场景、摄影或动画风格、动作、台词、音效等）。",
				"  4. 在参考面板中添加图片/视频/音频参考（点击卡片选择或拖入窗口）。",
				"  5. 设置时长（秒）或关键帧数，两者联动换算；默认时长 5 秒。",
				"  6. 按需设置音频模式（无音频/生成音频/音色参考/音轨配音）、分辨率、VRAM、种子、LoRA。",
				"  7. 点击“开始生成”，或点击“加入队列”稍后批量执行。",
				"",
				"提示：提示词向导中的台词支持多行输入，会按每 5 个中文字符约 1 秒估算时长，并以 || 分隔多段窗口化提示词。",
			}, "\r\n"),
		},
		{
			title: "3  首尾帧视频",
			body: strings.Join([]string{
				"提供视频的首帧和尾帧，也可以只提供其中一种。结合参考图、参考声音、参考视频，来生成首尾帧固定的视频。",
				"",
				"具体操作如下：",
				"  1. 在左侧导航选择“首尾帧视频”。",
				"  2. 上传首帧图片和/或尾帧图片（按界面中的首帧/尾帧槽位）。",
				"  3. 填写提示词，描述中间过程的动作、镜头变化、场景变化与声音要求。",
				"  4. （可选）添加角色/场景参考图、参考音频、参考视频。",
				"  5. 设置时长/关键帧、分辨率、VRAM、种子、音频模式等参数。",
				"  6. 点击“开始生成”或“加入队列”。",
				"",
				"使用建议：",
				"  • 首尾帧的画面风格、人物身份、光线方向尽量一致，过渡更自然。",
				"  • 提示词重点写“如何从首帧变化到尾帧”，而不只是描述单张图。",
				"  • 若只提供首帧或尾帧，需更明确地说明运动方向与结束状态。",
			}, "\r\n"),
		},
		{
			title: "4  超分",
			body: strings.Join([]string{
				"为了节省视频生成时间，通常使用直接生成较低的分辨率（如 480p 或者 720p）视频，再进行高清放大。",
				"",
				"支持直接高清放大 x2、x4 和更强大的高清重绘 x2、x4 的功能：",
				"  • 提高分辨率（RelayVSR）x2 / x4：直接将原视频提高分辨率，不添加各种新的内容。",
				"  • 高清重绘（SeedVR2）x2 / x4：AI 根据原图进行二次创作，有可能增加图片内容。",
				"",
				"具体操作如下：",
				"  1. 在左侧导航选择“视频超分”。",
				"  2. 选择原视频（点击卡片选择，或将视频拖入窗口）。",
				"  3. 选择超分模式（RelayVSR 或 SeedVR2，x2 或 x4）。",
				"  4. 确认输出分辨率预估信息，点击“开始生成”。",
				"",
				"注意：超分耗时与原视频时长、分辨率、倍率和模型类型有关；x4 比 x2 更慢，高清重绘通常比直接放大更慢。若提示模型缺失，请先点击“下载缺失模型”。",
			}, "\r\n"),
		},
		{
			title: "5  提示词",
			body: strings.Join([]string{
				"AI 生成提示词非常关键。我们提供的提示词向导和提示词模板供大家参考；熟练后可以搜集自己的提示词模板自行修改。",
				"",
				"具体操作如下：",
				"  1. 在“生成图片”或视频页面的提示词区域点击“提示词向导”按钮。",
				"  2. 按步骤选择或输入内容，可随时点“上一步 / 下一步 / 跳过”。",
				"  3. 图片向导包含主体、构图、灯光、风格等步骤；视频向导包含 11 步：作品类型与风格、角色（S1-S4）、场景、摄影/动画风格（含景别、机位、运镜方式、灯光或动画参数）、动作与微表情、台词、音效/音乐/补充说明。",
				"  4. 点击“生成提示词”写入提示词框，生成后仍可手动微调。",
				"",
				"推荐写法：",
				"  • 主体：谁/什么物体，外观、服装、身份。",
				"  • 环境：地点、时间、天气、背景。",
				"  • 动作：正在做什么，动作的先后顺序。",
				"  • 镜头：景别、机位、运镜方式、镜头感。",
				"  • 光线与风格：主光、影调、写实/动画/电影感。",
				"  • 声音（视频）：环境音、对白、音色、配乐要求。",
			}, "\r\n"),
		},
		{
			title: "6  队列",
			body: strings.Join([]string{
				"为了节省操作电脑时间，专门做了队列渲染的功能：可以在编辑好生成参数后，不直接生成，而是加入队列；等积累多个任务后，在一起执行。这时候你就可以离开电脑去做其他事情了。",
				"",
				"具体操作如下：",
				"  1. 在对应功能页（图片/参考视频/首尾帧/超分）设置好参数。",
				"  2. 点击“加入队列”（不是“开始生成”），输出编号会自动预留。",
				"  3. 切换到“队列”页面查看任务列表。",
				"  4. 点击“开始队列”执行；需要暂停时点击“暂停队列”。",
				"  5. 任务完成后，到输出目录查看结果。",
				"",
				"队列管理：",
				"  • 编辑 / 更新任务：将选中任务参数载入对应页面，修改后点“更新任务”写回；可点“取消更新”。",
				"  • 再次渲染：基于已有任务重新生成，自动处理输出编号，避免覆盖。",
				"  • 删除 / 清空队列：清理非运行中的任务，不影响当前正在执行的任务。",
				"  • 上移 / 下移：调整待执行任务顺序。",
				"  • 回收：按设置的任务间隔执行回收/释放策略，便于长时间批量任务稳定运行。",
				"",
				"建议：批量跑视频前先单独跑 1 个小任务确认参数无误，再批量加入队列。",
			}, "\r\n"),
		},
		{
			title: "7  设置与模型",
			body: strings.Join([]string{
				"常用设置：",
				"  • 输出文件夹：生成结果保存位置，可在主界面右侧或设置中修改。",
				"  • 模型目录：可指向已有 ComfyUI 模型目录以复用模型，避免重复下载。",
				"  • 递归扫描复用权重：可扫描多个已有 ComfyUI 安装目录及任意盘符子文件夹；路径立即保存到 ModelPaths，同时供“下载缺失模型”检查、单次渲染和队列 serve 使用。同盘自动创建 0 占用硬链接到工作目录 models 下，跨盘绝不复制权重（直接使用绝对路径）。",
				"  • 跨盘/非标准目录布局：GUI 会把主模型、文本编码器、视频/音频 VAE、LoRA 与分词器以绝对路径显式传给引擎（render --offline、serve --start-free --offline），tela doctor 命令行本身可能不识别这些路径，但生成不受影响。",
				"  • 语言：支持中文/英文界面切换；帮助窗口会跟随当前界面语言显示对应版本。",
				"  • 下载缺失模型：使用内置下载器获取核心模型、LoRA、超分模型，可选择 Hugging Face 或 ModelScope 镜像。",
				"",
				"环境检查：点击顶部“环境检查”可查看显卡/驱动/模型路径等状态。若运行超分提示模型缺失，请先补齐对应超分模型。",
			}, "\r\n"),
		},
		{
			title: "8  常见问题",
			body: strings.Join([]string{
				"Q1：点击生成后提示模型缺失？",
				"  A：若其他盘符或已有 ComfyUI 文件夹里已有模型，先在“设置”中使用“递归扫描”复用权重（跨盘也不复制、立即保存生效）；确认没有后再点“下载缺失模型”补齐。",
				"",
				"Q2：显存不足或生成失败？",
				"  A：降低分辨率、缩短时长、减少参考数量、关闭不必要的音频/LoRA，或把 VRAM 设为更保守档位。",
				"",
				"Q3：生成速度慢？",
				"  A：速度受显卡性能、分辨率、时长、模型和参考复杂度影响；可先低分辨率出片再超分放大。",
				"",
				"Q4：为什么输出文件名后面有编号？",
				"  A：自动编号保护机制，避免新结果覆盖旧文件，便于对比不同参数版本。",
				"",
				"Q5：提示词向导生成后还能手改吗？",
				"  A：可以。向导生成的是普通提示词文本，生成后可随时继续手工修改。",
			}, "\r\n"),
		},
	}
}

func helpSectionsEN() []helpSection {
	return []helpSection{
		{
			title: "Overview",
			body: strings.Join([]string{
				"Tela-EasyUI is an image and video generation tool powered by tela and MiniMax H3. It runs locally on your GPU with no token required. Generating a 10-second video takes less than 10 minutes.",
				"",
				"Supported GPUs: NVIDIA 20, 30, 40, 50 series and newer generations. The best value is the 30 series, such as RTX 3060 8G, RTX 3080 Ti 12G and RTX 3070 Ti 16G. Newer series deliver faster rendering.",
				"",
				"Windows requires the official NVIDIA graphics driver with CUDA 12.x or above; CUDA 13.x is recommended. For the GPUs listed above, the official driver includes the required CUDA support by default.",
				"",
				"Key features:",
				"  • Local GPU rendering, no cloud token, portable Windows app.",
				"  • Text/image generation, reference-based video, first/last frame video, video upscaling.",
				"  • Built-in prompt wizard, task queue, model downloader and automatic output numbering.",
				"  • Chinese / English interface switch in Settings.",
				"",
				"Recommended workflow:",
				"  1. Confirm the model folder and output folder in Settings first.",
				"  2. Start with a smaller resolution and shorter duration to test your settings.",
				"  3. Generate video at 480p/720p and upscale afterwards to save time.",
				"  4. For batches, use Add to queue and let the queue run unattended.",
			}, "\r\n"),
		},
		{
			title: "1  Generate Images",
			body: strings.Join([]string{
				"Generate images from text, or with reference images. Outputs are saved as image files with automatic numbering so existing results are never overwritten.",
				"",
				"How to:",
				"  1. Select Generate Images in the left navigation.",
				"  2. Enter a prompt describing the subject, scene, composition, lighting and style.",
				"  3. (Optional) Click Prompt Wizard to build a structured prompt step by step.",
				"  4. (Optional) Add a reference image by clicking the card or dragging a file into the window; right-click to clear.",
				"  5. Set resolution/orientation, VRAM level, seed, output folder and file prefix.",
				"  6. Click Start generation and check the output folder when done.",
				"",
				"Tips:",
				"  • Lower the resolution first if VRAM is limited.",
				"  • auto VRAM suits most setups; pick a conservative level if you run out of memory.",
				"  • Fix the seed to reproduce a similar result; randomize it to explore variations.",
			}, "\r\n"),
		},
		{
			title: "2  Reference-to-Video",
			body: strings.Join([]string{
				"Generate video using reference images, audio and video.",
				"",
				"Reference images: define the main character with one image, or a full-body image plus a face close-up. Multiple characters are supported, and images can also define one or multiple scenes.",
				"Reference audio: specify the character's voice, provide a dubbing track for the character to perform along with, or provide a voice timbre reference so the character reads the lines. You can also describe the voice in words and let the model synthesize it.",
				"Reference video: let the virtual character mimic a performance, or supply camera-motion reference footage.",
				"",
				"How to:",
				"  1. Select Reference-to-Video in the left navigation.",
				"  2. Write a prompt covering character, scene, action, camera and sound/dialogue.",
				"  3. (Optional) Use the 11-step Prompt Wizard (production/style, characters S1-S4, scenes, camera or animation style, actions, dialogue, soundscape).",
				"  4. Add image/video/audio references on the reference panel (click or drag & drop).",
				"  5. Set duration in seconds or keyframes (linked; default duration is 5 seconds).",
				"  6. Set audio mode (no audio / generated audio / voice reference / dubbing track), resolution, VRAM, seed and LoRA as needed.",
				"  7. Click Start generation, or Add to queue to run later in a batch.",
				"",
				"Note: dialogue in the Prompt Wizard accepts multiple lines; it estimates timing at 5 Chinese characters per second and separates prompt windows with ||.",
			}, "\r\n"),
		},
		{
			title: "3  First / Last Frame Video",
			body: strings.Join([]string{
				"Provide the first frame, the last frame, or both, combined with reference images, audio and video, to generate a video with fixed start/end frames.",
				"",
				"How to:",
				"  1. Select First/Last Frame Video in the left navigation.",
				"  2. Upload the first frame and/or last frame in their slots.",
				"  3. Describe the transition in the prompt: motion, camera changes, scene changes and sound.",
				"  4. (Optional) Add character/scene images, reference audio or reference video.",
				"  5. Set duration/keyframes, resolution, VRAM, seed and audio mode.",
				"  6. Click Start generation or Add to queue.",
				"",
				"Tips:",
				"  • Keep the style, character identity and light direction consistent between the two frames.",
				"  • Focus the prompt on how the first frame transforms into the last frame.",
				"  • When only one frame is provided, describe the motion direction and end state clearly.",
			}, "\r\n"),
		},
		{
			title: "4  Upscaling",
			body: strings.Join([]string{
				"To save generation time, generate video at a lower resolution (such as 480p or 720p) first, then upscale it.",
				"",
				"Modes:",
				"  • Upscale (RelayVSR) x2 / x4: raises resolution directly without adding new content.",
				"  • Enhance (SeedVR2) x2 / x4: AI re-creates details from the source and may add new content.",
				"",
				"How to:",
				"  1. Select Video Upscale in the left navigation.",
				"  2. Choose the source video (click the card or drag & drop a file).",
				"  3. Choose RelayVSR or SeedVR2 and x2 or x4.",
				"  4. Check the estimated output resolution and click Start generation.",
				"",
				"Note: processing time depends on source length, resolution, scale and model. x4 is slower than x2, and SeedVR2 enhancement is slower than direct upscaling. If a model is missing, click Download models first.",
			}, "\r\n"),
		},
		{
			title: "5  Prompts",
			body: strings.Join([]string{
				"Good prompts are essential for AI generation. Use the built-in Prompt Wizard and sample templates as a starting point; once experienced, collect and edit your own templates.",
				"",
				"How to:",
				"  1. Click the Prompt Wizard button in the image or video prompt area.",
				"  2. Fill in each step; use Back / Next / Skip at any time.",
				"  3. The image wizard covers subject, composition, lighting and style. The video wizard has 11 steps: production/style, characters S1-S4, scenes, camera or animation style (including shot size, angle, camera movement, lighting or animation fields), action/micro-expression, dialogue and soundscape.",
				"  4. Click Generate to insert the text into the prompt box; you can still edit it manually afterwards.",
				"",
				"Recommended structure:",
				"  • Subject: who/what, appearance, clothing, identity.",
				"  • Environment: place, time, weather, background.",
				"  • Action: what happens and in what order.",
				"  • Camera: shot size, angle, movement, lens feel.",
				"  • Lighting & style: key light, tonality, realistic/animated/cinematic look.",
				"  • Sound (video): ambience, dialogue, voice timbre, music.",
			}, "\r\n"),
		},
		{
			title: "6  Queue",
			body: strings.Join([]string{
				"To save time at the computer, configure tasks and add them to the queue instead of rendering immediately. Accumulate several tasks, start the queue once, then step away while it renders.",
				"",
				"How to:",
				"  1. Configure parameters on the desired workflow page (image / reference video / first-last frame / upscale).",
				"  2. Click Add to queue (not Start generation); the output number is reserved automatically.",
				"  3. Open the Queue page to review the task list.",
				"  4. Click Start queue; use Pause queue when needed.",
				"  5. Find results in the output folder when finished.",
				"",
				"Queue management:",
				"  • Edit / Update task: load the selected task into its page, modify it and click Update task; Cancel update discards changes.",
				"  • Rerun: render an existing task again with safe output numbering.",
				"  • Remove / Clear: delete non-running tasks without affecting the active job.",
				"  • Move up / Move down: reorder pending tasks.",
				"  • Recycle: free resources every N tasks for long unattended batches.",
				"",
				"Tip: run one small test task before adding a large batch.",
			}, "\r\n"),
		},
		{
			title: "7  Settings & Models",
			body: strings.Join([]string{
				"Common settings:",
				"  • Output folder: where generated files are saved; editable on the right side of the main window and in Settings.",
				"  • Model folder: can point to an existing ComfyUI models directory to reuse models.",
				"  • Recursive model scan: scan existing ComfyUI installs and any subfolders across drives. Paths are saved immediately to ModelPaths and shared by Download models, one-shot render and queued serve. Same-drive weights get zero-space hard links under <WorkDir>/models; cross-drive weights are never copied and are used by absolute path.",
				"  • Cross-drive / non-standard layouts: the GUI passes explicit absolute paths for checkpoint, text encoder, video/audio VAEs, LoRA and tokenizer (render --offline; serve --start-free --offline). The standalone tela doctor CLI may not see those paths, but rendering is unaffected.",
				"  • Language: switch between Chinese and English UI; this help window follows the UI language.",
				"  • Download models: fetch core models, LoRAs and upscalers from Hugging Face or ModelScope.",
				"",
				"Use Check environment in the top bar to inspect GPU/driver/model paths. If an upscaling task reports missing models, download the required upscaler models first.",
			}, "\r\n"),
		},
		{
			title: "8  FAQ",
			body: strings.Join([]string{
				"Q1: It says models are missing when I start generation.",
				"  A: If weights already exist in another drive or an existing ComfyUI folder, run Recursive scan in Settings first (reuses them without copying across drives, saved immediately); otherwise click Download models to fetch what is missing.",
				"",
				"Q2: Out of memory or generation fails.",
				"  A: Lower resolution, shorten duration, reduce references, disable unused audio/LoRA, or choose a more conservative VRAM level.",
				"",
				"Q3: Generation is slow.",
				"  A: Speed depends on GPU, resolution, duration, model and reference complexity. Generate at low resolution first, then upscale.",
				"",
				"Q4: Why do output filenames end with a number?",
				"  A: Automatic numbering prevents new results from overwriting older ones.",
				"",
				"Q5: Can I edit the prompt after the wizard generates it?",
				"  A: Yes, it is plain prompt text and can be edited freely afterwards.",
			}, "\r\n"),
		},
	}
}

func helpContent(lang langCode) (string, []int) {
	sections := helpSectionsEN()
	title := "Tela-EasyUI Help"
	subtitle := "Local image & video generation powered by tela / MiniMax H3"
	if lang == langZH {
		sections = helpSectionsZH()
		title = "Tela-EasyUI 使用帮助"
		subtitle = "基于 tela / MiniMax H3 的本地生图生视频工具"
	}

	var b strings.Builder
	b.WriteString(title + "\r\n")
	b.WriteString(subtitle + "\r\n")
	b.WriteString(strings.Repeat("=", 54) + "\r\n\r\n")

	offsets := make([]int, 0, len(sections))
	for _, s := range sections {
		offsets = append(offsets, utf16Len(b.String()))
		b.WriteString("■ " + s.title + "\r\n")
		b.WriteString(strings.Repeat("-", 54) + "\r\n")
		b.WriteString(s.body + "\r\n\r\n")
	}
	return b.String(), offsets
}

func utf16Len(s string) int {
	return len(utf16.Encode([]rune(s)))
}

// darkHelpTOCStyler paints the owner-drawn help TOC in the app's dark theme.
// Walk calls DrawBackground before StyleItem, so StyleItem must repaint the
// item background and draw the text itself.
type darkHelpTOCStyler struct {
	list  *walk.ListBox
	items []string
}

func (darkHelpTOCStyler) ItemHeightDependsOnWidth() bool { return false }
func (darkHelpTOCStyler) DefaultItemHeight() int         { return 28 }
func (darkHelpTOCStyler) ItemHeight(index int, width int) int {
	return 28
}
func (s darkHelpTOCStyler) StyleItem(style *walk.ListItemStyle) {
	idx := style.Index()
	bg := walk.RGB(39, 41, 46)
	fg := walk.RGB(229, 231, 235)
	if s.list != nil && idx == s.list.CurrentIndex() {
		bg = walk.RGB(54, 82, 135)
		fg = walk.RGB(255, 255, 255)
	}
	style.BackgroundColor = bg
	style.TextColor = fg
	if canvas := style.Canvas(); canvas != nil {
		if brush, err := walk.NewSolidColorBrush(bg); err == nil {
			defer brush.Dispose()
			_ = canvas.FillRectanglePixels(brush, style.BoundsPixels())
		}
	}
	if idx >= 0 && idx < len(s.items) {
		b := style.Bounds()
		b.X += 10
		_ = style.DrawText(s.items[idx], b, walk.TextLeft|walk.TextVCenter|walk.TextSingleLine)
	}
}

// showHelpDialog opens a scrollable, dark-themed help window whose language
// always matches the active UI language.
func (a *App) showHelpDialog(owner walk.Form) {
	lang := appLang
	sections := helpSectionsEN()
	if lang == langZH {
		sections = helpSectionsZH()
	}

	dlg, err := walk.NewDialog(owner)
	if err != nil {
		walkMsgErr(a, L("无法打开帮助窗口", "Cannot open help"), err.Error())
		return
	}
	dlg.SetTitle(L("帮助", "Help"))
	applyDarkForm(dlg)
	_ = dlg.SetMinMaxSize(walk.Size{Width: 900, Height: 620}, walk.Size{Width: 0, Height: 0})

	root := walk.NewVBoxLayout()
	root.SetMargins(walk.Margins{HNear: 14, VNear: 12, HFar: 14, VFar: 12})
	root.SetSpacing(8)
	_ = dlg.SetLayout(root)

	head := newDarkText(dlg, L("Tela-EasyUI 使用帮助（中文）", "Tela-EasyUI Help (English)"))
	if f := uiFont(12, walk.FontBold); f != nil {
		head.SetFont(f)
	}

	body, bodyLay := newRow(dlg)
	_ = root.SetStretchFactor(body, 1)

	toc, _ := walk.NewListBoxWithStyle(body, win.LBS_OWNERDRAWFIXED)
	_ = toc.SetMinMaxSize(walk.Size{Width: 200}, walk.Size{Width: 200})
	applyDarkInput(dlg, toc)
	items := make([]string, 0, len(sections))
	for _, s := range sections {
		items = append(items, s.title)
	}
	toc.SetItemStyler(darkHelpTOCStyler{list: toc, items: items})
	_ = toc.SetModel(items)
	_ = toc.SetCurrentIndex(0)

	content, _ := walk.NewTextEditWithStyle(body, win.WS_VSCROLL|win.ES_AUTOVSCROLL|win.ES_MULTILINE|win.ES_READONLY)
	applyDarkInput(dlg, content)
	_ = content.SetReadOnly(true)
	_ = bodyLay.SetStretchFactor(content, 1)
	text, offsets := helpContent(lang)
	_ = content.SetText(text)

	toc.CurrentIndexChanged().Attach(func() {
		idx := toc.CurrentIndex()
		if idx >= 0 && idx < len(offsets) {
			content.SetTextSelection(offsets[idx], offsets[idx])
			content.ScrollToCaret()
		}
	})

	btnRow, _ := newRow(dlg)
	_, _ = walk.NewHSpacer(btnRow)
	closeBtn := newButton(btnRow, L("关闭", "Close"), 96)
	closeBtn.Clicked().Attach(func() { dlg.Cancel() })

	_ = dlg.Run()
}
