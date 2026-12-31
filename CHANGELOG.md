# Tela-EasyUI 更新日志 / Changelog

## v0.1.7

> 版本号升级到 `0.1.7`；内置推理引擎保持为 `sfumato tela 0.6.3 (abi v5)`（`cu134`）。本次发布同步了中英文 README 与发布包版本信息。
> GUI version bumped to `0.1.7`; bundled inference engine remains `sfumato tela 0.6.3 (abi v5)` (`cu134`). This release refreshes bilingual READMEs and release packaging metadata.

---

## v0.1.6

> 本次更新修复了设置/目录浏览不能全局访问的问题，新增递归扫描指定目录复用已有模型权重（节省硬盘空间），修复了 `serve video job failed: cannot upgrade shared ledger gate` 渲染失败，并将内置 tela 推理引擎升级到 `0.6.3 (abi v5)`。
> GUI 版本为 `0.1.6`（`go project/envcheck.go`）；绿色包内置引擎为 `sfumato tela 0.6.3 (abi v5)`（`cu134`）。

### 模型目录与硬盘占用
- 设置窗口中「ComfyUI 模型目录 / 工作目录（tela）/ 视频输出目录」的浏览按钮改为全局浏览（可从“此电脑”选择任意盘符/文件夹），不再受限于工作目录子目录。
- 新增“递归扫描指定目录（复用已有权重）”：递归扫描指定文件夹及所有子文件夹（可填多个盘符/目录，自动跳过符号链接与缓存目录），按文件名与 Safetensors 精度严格识别 H3 模型并去重排序记录绝对路径。
- 扫描完成后**立即自动保存** `ModelPaths` 到 `telah3-config.json`（即使之后取消设置窗口也不会丢失扫描结果），并合并清理已不存在的旧路径。
- 同盘符时在 `<WorkDir>/models/` 下按精度等价关系创建 0 额外占用的 NTFS 硬链接（绝不跨盘回退复制，绝不写入 `ComfyUI-Shared` 或被扫描目录）；跨盘符或无法硬链接时直接使用绝对路径，不占用额外磁盘空间。

### 统一模型解析：下载检查 = 单次渲染 = 服务模式（跨盘可用）
- 新增单一确定性解析器 `internal/core/model_resolve.go`（支持非标准嵌套目录、按精度排序与 safetensors 头信息识别 INT4/FP16/INT8 等精度），被 `ModelPresent`、`MissingAssets`（“下载缺失模型”）、`buildPlan`（单次 `render`）与 `LocalBackend`（`serve`）共同调用。
- 不变量：**凡是扫描与“下载缺失模型”认为已就有的模型，单次渲染（`tela render`）与队列服务（`tela serve`）都必定能通过显式绝对路径加载**，跨盘同样成立。
- “下载缺失模型”将上述可解析模型计入已就绪状态，不会重复下载几十 GB 权重。若模型仅在自定义绝对路径可见（正常模型根目录无同名文件），界面给出双语非阻塞提示：`tela doctor` 命令行可能不识别这些路径，但生成不受影响（GUI 渲染/serve 不依赖 `tela doctor` 找模型，而是显式传入全部组件绝对路径）。
- 显式传递组件路径：`--checkpoint`、`--text-encoder`、`--video-vae`（编码）、`--video-vae-decode`（解码）、按需/服务必需的 `--audio-vae`、可选 `--image-vae`、`--tokenizer`、绝对路径 `--lora` 及按精度推导的 `--quant`（如 `dit=w4a8`、`vae-video-enc=int8` 等；规范 int8 组合不额外加 `--quant`）。

### 服务模式（serve）与单次渲染稳定性
- `serve` 启动固定带 `--start-free --offline`：不预加载权重、不联网、不自动下载 `taeh3_decoder` 等缓存文件，启动约 2 秒即可就绪（`/health` ready）。
- `serve` 启动始终显式传 `--audio-vae`（serve `/v1/models` 的 `capabilities` 在启动时由组件参数决定）与 `--tokenizer`；未选择 LoRA 时传 `--lora none`，避免误加载 `presets/default.txt` 默认 LoRA；选择加速 LoRA 时按调度参数传 `--lora <abs>:<weight>`、`--spark on`、`--sampler`、`--cfg`、`--shift` 与 `--knots`/`--steps`。
- 单次 `tela render` 同样加 `--offline`，并传绝对路径 checkpoint/LoRA 与全部组件路径。
- **跨盘 checkpoint 懒加载桥接**：`tela serve --start-free` 在收到首个请求时只按 `<--models>/diffusion_models/<裸文件名>` 查找 checkpoint（HTTP `model` 字段也只接受裸文件名）。当 checkpoint 实际位于其他盘符或杂乱子目录时，GUI 在 `<WorkDir>/.serve_models/<hash>/` 下自动建立指向真实 `diffusion_models` 父目录的 NTFS 目录联接（Junction，跨盘、无需管理员、零字节复制），并将该视图目录传给 `--models`，从而保证懒加载首次请求加载的就是扫描选定的那份权重，且绝不写入 ComfyUI 目录。
- HTTP 请求 `model` 字段使用 checkpoint 裸文件名（避免引擎 400 `invalid_value`）；路由层在组件解析结果变化（`ComponentSig` 指纹变化）时自动重启 serve 会话，确保切换跨盘权重或量化配置后 serve 不会沿用旧组件。

### 引擎
- 内置 tela 推理引擎升级到 `sfumato tela 0.6.3 (abi v5)`（`cu134` 构建，适配 CUDA 13.x / R580+ 驱动；官方压缩包 SHA256 已核对）。
- 修复 `serve video job failed: ... cannot upgrade shared ledger gate`：这是上游 tela `0.6.1` serve 模式的 GateGuard 并发缺陷（上游 issue #562/#567/#586/#591，官方 PR #595 在 `v0.6.2` 修复并包含于 `v0.6.3`），`0.6.1` 下带参考图/参考视频的 ref2v 等 serve 任务会连续失败。升级到 `0.6.3` 后 serve 与单次渲染均不再触发该缺陷。
- 兜底保护：队列 serve 任务若在 Submit 或 Wait 阶段返回 `cannot upgrade shared ledger gate`（例如用户只替换了 GUI、仍保留 `0.6.1` 引擎），路由层会先关闭 serve 释放显存，自动改用单次渲染（one-shot `tela render`）重跑当前任务，并在本次队列运行内后续任务直接使用单次渲染；取消/暂停队列时不会触发兜底重跑。

### English summary
- Folder browse dialogs in Settings now let you pick any drive/folder on the PC (not limited to the work directory).
- Recursive model scan finds H3 weights in any nested folder tree, strictly filters by model role and precision, deduplicates deterministically, and **saves `ModelPaths` immediately** to `telah3-config.json`. Same-volume matches get zero-space NTFS hard links under `<WorkDir>/models` only (precision-aware, never into `ComfyUI-Shared`). Cross-drive weights are **never copied** and are reused by absolute path.
- Unified deterministic model resolver shared by **Download missing models (`MissingAssets`)**, **one-shot `render`**, and **serve**: anything reported as present passes checks and renders via explicit absolute flags (`--checkpoint`, `--text-encoder`, `--video-vae`, `--video-vae-decode`, `--audio-vae`, `--image-vae`, `--tokenizer`, `--lora`, precision-derived `--quant`) across multiple drives and messy non-standard folder layouts. A bilingual non-blocking note explains that the standalone `tela doctor` CLI may not see path-only weights while generation is unaffected.
- Serve starts fast and offline with `--start-free --offline` (~2 s ready, no eager weight preload, no `taeh3_decoder` auto-download), always passes explicit `--audio-vae` (needed for serve startup `capabilities`) and `--tokenizer`, and passes `--lora none` for base sessions so `presets/default.txt` is not loaded unintentionally. One-shot `render` also uses `--offline` plus explicit absolute component paths.
- Cross-drive checkpoint lazy-load bridge: with `--start-free`, `tela serve` re-resolves the bare HTTP `model` name under `<--models>/diffusion_models/` on the first job. The GUI bridges cross-drive or non-standard checkpoint locations with a zero-byte NTFS directory junction view under `<WorkDir>/.serve_models/<hash>` (no admin needed, never touching ComfyUI folders), sends the bare basename as HTTP `model`, and restarts serve when the component fingerprint (`ComponentSig`) changes.
- Bundled tela inference engine upgraded to `sfumato tela 0.6.3 (abi v5)` (`cu134`, for CUDA 13.x / R580+ drivers), fixing the `serve video job failed: cannot upgrade shared ledger gate` serve regression introduced in tela `0.6.1` (upstream issues #562/#567/#586/#591, fixed by PR #595 in `v0.6.2`). Fallback safety net: queued serve jobs failing with `cannot upgrade shared ledger gate` (e.g. engine still `0.6.1`) close serve to free VRAM, retry via one-shot `tela render` with a lazily built full plan, and keep using one-shot for the rest of that queue run (never on cancel/pause).

---

## v0.1.5（绿色发布版 / portable release）

> 本文件记录 `v0.1.4`（`origin/main`）之后的全部更新，涵盖 2026-12-21 ～ 2026-12-23 的队列系统、serve 智能路由、11 步提示词向导、问题汇总修复与内置帮助功能。
> GUI 版本为 `0.1.5`（`go project/envcheck.go`）；绿色包内置引擎已升级至 `sfumato tela 0.5.26 (abi v5)`，命令/serve 参数保持兼容。

---

## 2026-12-23：手工时长/关键帧输入、台词分段、相机运镜与双语帮助

### 生成时长与关键帧
- 时长（秒）与关键帧改为可手工输入的 `LineEdit`，默认时长 `5` 秒、关键帧 `121`（`internal/core/config.go`）；移除原下拉框。
- 时长与关键帧保持双向联动换算；切换“按关键帧”模式时以当前输入为基准同步另一项。

### 提示词向导
- 台词支持多行输入：多行时按窗口切分，窗口之间用 `||` 分隔，每段包含完整场景/动作描述和当前台词；按每 5 个中文字符约 1 秒估算时长并写入 `[Shot N: X秒]`（与用户示例格式一致）。
- 步骤之间统一使用空行分隔（生成文本规范化为 CRLF 后再写入 `TextEdit`），解决“所有提示词连在一起”的问题。
- 第 8 步（摄影/动画风格）新增 **运镜方式**（固定镜头/推/拉/摇/移/跟拍/环绕/手持/升降/变焦/希区柯克变焦，支持手输），写入 `wiz2Camera.Movement` 并进入中英文相机提示词。
- 第 8 步景别/机位/高度/镜头/景深/运镜改为可编辑下拉框；按“实拍摄影 / 动画风格”联动启用/禁用灯光行或动画行（启用项可自由编辑）。

### 内置帮助（中文帮助 / English Help）
- 右上角“打开输出目录”左侧新增 **帮助 / Help** 按钮，跟随界面语言显示。
- 弹出深色主题帮助窗口：左侧可点击章节目录（自绘深色背景 + 浅色文字 + 深蓝选中高亮），右侧带滚动条格式化正文；中英文两套完整内容按当前界面语言自动切换。
- 同步提供独立深色 HTML 帮助文档（`D:\tela\帮助.html`、`help.html`、`help_en.html`，位于手工测试目录，不入库）。

---

## 2026-12-22：第二轮问题汇总（P0/P1/P2）与 serve 双根目录

- **P0-1** `internal/engine/serve/backend_local.go` 新增 `resolveServeModelPath`：checkpoint 与 LoRA 在 `--models` 根内保留裸文件名，否则按 oneshot 相同顺序回退 `Settings.ModelsDir()` / `ComfyModelsDir` 并返回绝对路径；同步更新启动 `b.opt` 与请求 `model` 字段。修复 LoRA 位于工作目录 `D:\tela\models\loras` 时 serve 报 `lora not found` / readiness timeout 的问题（opt-in 低负载真实 smoke `TELA_SMOKE_SERVE_WORKDIR_LORA=1` 通过）。
- **P0-2** 队列任务更新成功后自动返回队列页，新增“取消更新”退出编辑态。
- **P0-3** 语言切换且存在执行中渲染/队列任务时弹确认框，明确告知会重启并停止任务，默认取消。
- **P1** 移除多余的 Finish/Finish queue 按钮；输出目录行在队列页隐藏；队列页新增“清空队列”及 Yes/No 确认；任务开始/成功/失败同步写入日志与状态栏；`RerunTask` 输出目录扫描移出锁并串行化、UI 异步刷新；队列长列表显示纵向滚动条。
- **P2** 修复超分页残留 LoRA 下拉框；图片向导步骤块间统一空行；第 8 步灯光/动画行按模式正确联动启用并加宽输入框。

---

## 2026-12-21/22：11 步提示词向导重建

- 参考生成视频 / 首尾帧视频向导重建为 11 步：作品类型与风格、角色 S1–S4、场景 1/2、摄影或动画风格、每角色动作与微表情、多行台词（5 字/秒计时与 >15 秒提醒）、环境声/配乐/补充。
- 输出官方六段式 H3 提示词：`subject_definitions` / `summary` / `retention_analysis` / `detailed_description` / `overall_soundscape` / `non_diegetic_music`，按步骤空行分段；中英文界面分别输出对应语言模板；首尾帧模式增加一致性注记与 `[keyframe generation]` 标签。
- 生成器下沉到与 walk 解耦的 `prompt_wizard_data.go`，UI 在 `prompt_wizard_video.go`，删除被取代的旧 7 步参考/首尾帧向导代码。

---

## 2026-12-21：任务队列、音频模式与 serve/oneshot 智能路由

- **队列系统**：持久化任务队列（`internal/core/queue_model.go`、`queue_store.go`、`internal/queue/queue_service.go`）与队列管理页（`queue_page.go`）：加入队列、开始/暂停、编辑/更新/取消更新、再次渲染、删除/清空、上移/下移、输出自动编号预留与恢复、回收策略、日志与状态反馈。
- **4 种音频模式**：无音频 / 生成音频 / 音色参考 / 音轨配音（`internal/core/config.go`、`main.go`、`run.go`、`audio_mode_test.go`）。
- **serve 能力验证与路由**：通过低负载单任务串行 smoke 证明 serve 支持 refs、首尾帧、LoRA 与音频模式；`Router.Route()` 按已证明能力放行对应任务复用 serve 会话，超分、image+LoRA、image+视频/音频、非 FL2VA 首尾帧、不完整 LoRA schedule、缺音频文件的 voiceRef/track 保守回退 oneshot；`SessionKey` 纳入 LoRA/sampler/shift/knots/steps。
- **解耦**：UI 仅构造 `engine.Request`，路由与 serve/oneshot 后端分层，便于后续接入网络渲染。

---

## 验证

- 静态与单元测试：`gofmt`、`go vet ./...`、`go test ./... -count=1`、`go test -race ./... -count=1` 全部通过。
- 低负载串行 GPU smoke（默认 opt-in，需显式环境变量）：队列图片、生成音频、首帧、音色参考、工作目录 LoRA 等均通过；其余真实 GPU smoke 默认跳过。
- 已构建并复制手工测试 exe：`D:\tela\Tela-EasyUI.exe`、`D:\tela\tela-h3-gui.exe`。
- 绿色发布版：`D:\tela\release\Tela-EasyUI-0.1.5-win64.zip`（内置 `sfumato tela 0.5.26 (abi v5)`，不含模型权重、用户配置与渲染输出，解压即用）。

---

## 仓库整理

- 22 个未推送的零散提交整合为 3 个按功能划分的提交（帮助功能、核心功能与修复、文档与忽略规则），每个提交均可独立编译通过。
- `.gitignore` 补充本地运行时队列状态与临时交接文档，避免误提交。

---

## English summary

Since v0.1.4 this branch adds a persistent task queue with smart `tela serve`/one-shot routing, a 4-mode audio system, a rebuilt 11-step bilingual prompt wizard (with multi-line timed dialogue, editable camera controls including camera movement, and step spacing), manual duration/keyframe inputs, P0–P2 fixes from the second issue report (including dual-root checkpoint/LoRA resolution for serve), and a dark-themed bilingual in-app Help window with a clickable TOC. All unit tests and race tests pass; opt-in low-load single-task GPU smokes passed.
