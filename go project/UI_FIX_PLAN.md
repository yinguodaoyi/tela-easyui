# Tela-EasyUI UI Fix Plan (from manual test 2026-12-20)

Source: D:\tela\问题汇总.txt manual test feedback.

## Goals

- Fix oneshot image-mode UI so image generation does not expose duration/frames/audio controls.
- Make queue mode understandable: correct buttons, visible task state, progress/log feedback.
- Keep queue/server code loosely coupled; production routing for refs/first-last/track was held back until Step 3 real smokes proved support (now enabled conservatively in Step 4).
- Do not run real render/serve smoke tests while user is using GPU.

## Step 1 (done): UI/queue usability fixes, no routing semantic changes

### 1A. Image mode controls
- [x] Hide duration/frames/by-frames/length rows in image mode (not just disable).
- [x] Hide audio checkbox + audio mode selector in image mode.
- [x] Keep image plan forcing single-frame/no-audio semantics.
- [x] Verify ref2v/fl2v/upscale/queue modes still show correct controls.

### 1B. Queue right-side panel
- [x] In queue mode, hide/disable irrelevant oneshot controls: start generation, stop, view command, file prefix, LoRA, progress tied to old oneshot state as appropriate.
- [x] Move queue actions to right side: Start queue / Pause / Finish / Refresh / Server recycle.
- [x] Show selected task summary on right side (type, mode details, output prefix/name/path, size/duration/audio/ref summary).
- [x] Keep Add to queue available from workflow pages.

### 1C. Queue status/progress/log
- [x] Add periodic queue refresh while queue is running/stopping so task statuses update.
- [x] Update queue status text on every refresh (pending/running/succeeded/failed).
- [x] Add scheduler/UI log lines for queue start/pause/finish, task submit/start/success/fail/cancel, serve start/reuse/close/recycle.
- [x] Progress bar: show active task progress if available; otherwise indeterminate/animated running indicator text.
- [x] Clear/reset stale 100% progress when entering queue mode or starting queue task.

### 1D. Task list behavior
- [x] Rename rerun button to Render again.
- [x] Add text status prefixes in task list: waiting/rendering/finished/error/canceled.
- [x] Preserve selected task when refreshing.
- [x] Add edit flow: select task -> Edit -> load params back to workflow page; then Update task overwrites selected pending task, or Add to queue creates new task.
- [x] After add/edit/remove/rerun/start/finish/task completion refresh list and counters.

### 1E. Shutdown/diagnostics
- [x] Confirm app exit stops queue backend/serve and log shutdown.
- [x] Add visible queue/server status (PID/listen/state) in queue panel.

## Step 2 (done): Queue edit/update task data model
- [x] Ensure TaskRecord stores all UI params needed to round-trip edit (audio mode, refs, lora, upscale fields, etc.).
- [x] Implement task update API and GUI binding.
- [x] Add tests for edit/update/rebuild.

## Step 3 (done): Serve capability smokes before routing changes
- [x] first-frame / last-frame via serve (FL2V) — PASS, `_agent_serve_firstlast.mp4` 102,187 B (`keyframes=miss`).
- [x] track audio via serve — PASS, `_agent_serve_track.mp4` 82,639 B (`audio_refs count=1 mode=forced`, audio stream present).
- [x] record evidence in DEVELOPMENT_LOG / QUEUE_SERVER_PLAN and `D:\tela\probe_results\serve_fl_audio_2026-12-21`.

Correct API semantics proved on 0.5.25:
- first/last frame: multipart file fields `first-frame` / `last-frame`, audio mode via `options=["audio=none"]`.
- track audio: multipart file field `audios` + `options=["audio=forced"]`; a local path in `audio` text/option is rejected.
- voice reference: multipart file field `audios` + `options=["audio=generate"]`.

## Step 4 (done): Router/serve client expansion after smoke proof
- [x] Extend serve client/backend for proven fields: multipart refs (`image`/`ref`/`video`), `audios`, `first-frame`/`last-frame`, and audio mode via `options=["audio=..."]`.
- [x] Update `Router.Route()` conservatively: upscale and image+LoRA stay one-shot; video refs/LoRA/first-last-frame/audio modes go to serve only when the schedule/file prerequisites are complete.
- [x] Keep session key/restart behavior correct: LoRA file/weight/scheduler/shift/knots/steps are part of `SessionKey`; changing them stops and restarts serve. Queue requests now carry the resolved LoRA schedule.
- [x] Add/update unit tests and keep opt-in smokes skipped by default (`request_map_test.go`, `client_http_test.go`, router/UI workflow tests). `gofmt`, `go vet ./...`, `go test ./... -count=1`, `go test -race ./... -count=1` all pass.

Explicit conservative limits kept after Step 4:
- Upscale always uses one-shot (`tela serve` has no upscale endpoint).
- Image mode with LoRA, video/audio inputs, or any audio mode stays one-shot.
- First/last frames only route to serve on FL2VA/`TaskKindFL2VA`.
- `voiceRef` and `track` require an uploaded audio file; otherwise one-shot fallback.
- An audio file with `audio=none` stays one-shot so the existing `--ref` semantics are preserved.
- `track` uploads only the first audio file and maps to `audio=forced`; `voiceRef` uploads `audios` and maps to `audio=generate`.

## Step 5 (done): Prompt wizard rebuild
- [x] Rebuild the ref/FL wizard around the requested 11-step structure: 1 production type/style, 2-5 characters S1-S4 (enable/skip, refs, voice ref + use, description), 6-7 scenes (image + video refs), 8 camera or animation style, 9 per-character action + micro-expression, 10 dialogue, 11 sound/music/extras.
- [x] Bind S1/S2/S3/S4, reference image/video/audio selections (`<Picture N>` / `<Video N>` / `<Audio N>`), and a live dialogue timing estimate (5 chars/sec, >15s warning that still allows submit).
- [x] Output the official six-section H3 layout (`subject_definitions` / `summary` / `retention_analysis` / `detailed_description` / `overall_soundscape` / `non_diegetic_music`) with blank lines between step snippets; skipped characters/scenes are omitted.
- [x] Prompt building lives in walk-free `prompt_wizard_data.go` with unit tests (`prompt_wizard_data_test.go`); UI wiring in `prompt_wizard_video.go`. Superseded 7-step ref/FL builders removed. `gofmt`, `go vet ./...`, `go test ./... -count=1`, `go test -race ./... -count=1` all pass.

Pending manual verification (needs rebuilt exe + GUI, no GPU required for the wizard itself):
- [ ] Manual GUI smoke of the 11-step wizard in ref/FL modes: skip behavior, refs/audio pickers, dialogue char count + over-15s warning, generated six-section text lands in the prompt box.
- [ ] Optional low-load end-to-end smoke (single task, 320x192 / ~22 frames) using a wizard-generated prompt, only when the user frees the GPU.

## Validation

- For code changes: go vet ./..., go test ./... -count=1.
- Run go test -race ./... -count=1 for queue/router/engine changes when practical.
- Real GUI/render/serve smoke only when GPU is free and only one task at a time.


## Step 6 (done): 第二轮问题汇总修复（P0/P1/P2）

- [x] P0-1 serve 双模型根目录解析：`internal/engine/serve/backend_local.go` 新增 `resolveServeModelPath`，优先 `--models` 根（保持 serve 原生裸文件名），否则回退便携工作目录 `models/<subdir>` 并返回绝对路径；`--checkpoint`、`--lora` 与 multipart/JSON `model` 字段使用同一解析结果。解决 4 步 LoRA 仅在 `D:\tela\models\loras` 时 serve 启动报 `lora not found` / readiness timeout。
- [x] P0-2 任务更新后自动跳回队列页；新增“取消更新”按钮，退出编辑态不写回任务。
- [x] P0-3 语言切换触发重启时，若渲染/队列任务正在执行，弹二次确认并提示所有任务将停止，默认取消。
- [x] P1-4 删除队列页顶部重复工具栏与 Finish / Finish queue 按钮；队列页“加入队列”灰按钮改为隐藏（功能页仍保留该按钮用于入队）。
- [x] P1-5 队列页增加“清空队列”按钮与 Yes/No 确认框；`Service.ClearTasks()` 保留当前执行中的任务并持久化。
- [x] P1-6 每个队列任务开始渲染时在日志输出醒目分隔行并更新状态栏；成功/失败同步状态栏。
- [x] P1-7 `RerunTask` 的目录扫描移出 `s.mu`，新增 `rerunMu` 串行化与锁内轻量重 reservations；UI 侧异步执行，消除“再次渲染”约 1 分钟卡死。
- [x] P1-8 确认队列列表（Walk ListBox 自带 `WS_VSCROLL`，高度随面板拉伸）；隐藏队列模式下无效的输出目录行。
- [x] P2-9 修复 `applyModeControls` 分组顺序导致的超分页仍显示加速 LoRA 下拉框问题。
- [x] P2-10 图片提示词向导步骤块之间统一为单个空行（`\n\n`），新增回归测试。
- [x] P2-11 视频向导第 8 步 Light/Anime 行按 Mode 启用对应输入族并放宽输入宽度，明确可编辑项。

验证：`gofmt`（改动文件）、`go vet ./...`、`go test ./... -count=1`、`go test -race ./... -count=1` 全通过；新增 `TestResolveServeModelPathPrefersModelsRootAndFallsBackToWorkdir`、`TestClearTasksKeepsOnlyActiveTask`、`TestBuildImgWizardTextSeparatesStepsWithBlankLine`；真实低负载 serve smoke `TELA_SMOKE_SERVE_WORKDIR_LORA=1 go test ./internal/engine/serve -run TestSmokeServeWorkdirLoRA -count=1 -v` PASS（370s，`model lora=D:\tela\models\loras\... [path]`，输出 `_agent_smoke_workdir_lora.png`）。已重建并复制 `D:\tela\Tela-EasyUI.exe`、`D:\tela\tela-h3-gui.exe`；人工 GUI 交互需用户确认。
