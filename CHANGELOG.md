# Tela-EasyUI 更新日志 / Changelog

## v0.1.6

> 本次更新修复了设置/目录浏览不能全局访问的问题，新增递归扫描指定目录复用已有模型权重（节省硬盘空间），并将内置 tela 推理引擎升级到 `0.6.1 (abi v5)`。
> GUI 版本为 `0.1.6`（`go project/envcheck.go`）；绿色包内置引擎为 `sfumato tela 0.6.1 (abi v5)`。

### 模型目录与硬盘占用
- 设置窗口中「ComfyUI 模型目录 / 工作目录（tela）/ 视频输出目录」的浏览按钮改为全局浏览（可从“此电脑”选择任意盘符/文件夹），不再受限于工作目录子目录。
- 新增“递归扫描指定目录（复用已有权重）”：递归扫描指定文件夹及所有子文件夹，按文件名识别模型并记录绝对路径；同盘符时创建 0 额外占用的 NTFS 硬链接到 `<workDir>/models/` 供引擎复用，不修改被扫描目录内容。
- 跨盘符时不复制大模型文件：保留绝对路径供 GUI 生成使用；硬链接失败不回退复制，避免重复占用几十 GB 空间。

### 下载缺失模型 / doctor 提示
- “下载缺失模型”会把递归扫描发现的可用模型计入已就绪状态，不会重复下载。
- 若模型仅通过绝对路径发现（跨盘、doctor 可能无法识别该位置），界面提示“没有缺失的模型，可以直接生成。已找到所需模型并记录了路径，不会重复下载；但 tela doctor 可能无法识别这些路径（不影响使用）”。模型已在正常根目录/硬链接可见时不显示该提示。

### 引擎
- 内置 tela 推理引擎升级到 `sfumato tela 0.6.1 (abi v5)`。

### English summary
- Fixed folder browse dialogs so settings paths can be selected from anywhere on the PC (not limited to the work directory).
- Added recursive model scan: finds existing weights in a selected folder and all subfolders, records absolute paths, and creates zero-space NTFS hard links on the same drive (scanned folders are never modified). Cross-drive models are reused by absolute path without copying large files.
- “Download missing models” now treats recursively discovered models as ready (no re-download). When models are only discoverable via absolute paths (cross-drive; `tela doctor` may not recognize them), the UI shows a clear non-blocking note while still reporting models ready for generation.
- Bundled tela inference engine upgraded to `sfumato tela 0.6.1 (abi v5)`.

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
