package main

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/lxn/walk"

	"telah3/internal/core"
	"telah3/internal/engine"
	"telah3/internal/engine/oneshot"
	"telah3/internal/engine/router"
	"telah3/internal/engine/serve"
	"telah3/internal/queue"
)

// QueuePage is the task queue management UI (Phase 5/5.5).
type QueuePage struct {
	app         *App
	composite   *walk.Composite
	statusLabel *walk.Label
	taskList    *walk.ListBox
	rerunBtn    *walk.PushButton
	clearBtn    *walk.PushButton
	removeBtn   *walk.PushButton
	moveUpBtn   *walk.PushButton
	moveDownBtn *walk.PushButton
	editBtn     *walk.PushButton

	mu       sync.Mutex
	tasks    []core.TaskRecord
	selected int

	stopCh   chan struct{}
	stopOnce sync.Once
}

var recycleOptions = []int{1, 2, 5, 10, 20, 0}

func recycleLabel(n int) string {
	if n == 0 {
		return L("不重启", "never")
	}
	return fmt.Sprintf(L("每 %d 个任务", "every %d tasks"), n)
}

func newQueuePage(a *App, parent walk.Container) *QueuePage {
	p := &QueuePage{app: a}
	page := a.newWorkflowPage(parent, modeQueue)
	p.composite = page

	// newWorkflowPage already set a VBoxLayout on page; reuse it.
	lay := page.Layout()
	vbox, _ := lay.(*walk.BoxLayout)

	// Queue controls (start/pause/refresh/recycle) live on the right-hand panel
	// only; a second toolbar here would duplicate them and confuse the user.

	// --- status row ---
	statusRow, _ := newRow(page)
	p.statusLabel = newDarkText(statusRow, L("队列：空闲", "Queue: idle"))
	_ = p.statusLabel.SetEllipsisMode(walk.EllipsisEnd)

	// --- task list ---
	listRow, _ := newRow(page)
	if vbox != nil {
		vbox.SetStretchFactor(listRow, 1)
	}
	p.taskList, _ = walk.NewListBox(listRow)
	_ = p.taskList.SetMinMaxSize(walk.Size{Height: 200}, walk.Size{})
	if brush, err := walk.NewSolidColorBrush(walk.RGB(39, 41, 46)); err == nil {
		p.taskList.SetBackground(brush)
		if form := page.Form(); form != nil {
			form.AddDisposable(brush)
		}
	}

	// --- action buttons below list ---
	actionRow, _ := newRow(page)
	p.rerunBtn = newButton(actionRow, L("再次渲染", "Render again"), 100)
	p.editBtn = newButton(actionRow, L("编辑", "Edit"), 70)
	p.editBtn.SetToolTipText(L("把选中任务的参数载回对应功能页，改好后点右侧“更新任务”，或点“取消更新”退出编辑。",
		"Load the selected task back into its workflow page, then click Update task or Cancel update on the right."))
	p.removeBtn = newButton(actionRow, L("删除", "Remove"), 70)
	p.moveUpBtn = newButton(actionRow, L("上移", "Move up"), 70)
	p.moveDownBtn = newButton(actionRow, L("下移", "Move down"), 70)
	p.clearBtn = newButton(actionRow, L("清空队列", "Clear queue"), 90)
	p.clearBtn.SetToolTipText(L("删除所有非运行中的任务（当前正在执行的任务不受影响）。",
		"Remove all tasks that are not currently running; the active task is kept."))

	// Wire events.
	p.rerunBtn.Clicked().Attach(func() { p.onRerun() })
	p.editBtn.Clicked().Attach(func() { p.onEdit() })
	p.removeBtn.Clicked().Attach(func() { p.onRemove() })
	p.moveUpBtn.Clicked().Attach(func() { p.onMoveUp() })
	p.moveDownBtn.Clicked().Attach(func() { p.onMoveDown() })
	p.clearBtn.Clicked().Attach(func() { p.onClearQueue() })
	p.taskList.CurrentIndexChanged().Attach(func() {
		idx := p.taskList.CurrentIndex()
		var sel *core.TaskRecord
		p.mu.Lock()
		p.selected = idx
		if idx >= 0 && idx < len(p.tasks) {
			cp := p.tasks[idx]
			sel = &cp
		}
		p.mu.Unlock()
		p.updateButtons()
		if p.app != nil {
			p.app.updateQueueTaskSummary(sel)
		}
	})

	p.refresh()
	p.startAutoRefresh()
	return p
}

// selectedTaskID returns the selected task's ID ("" when none).
func (p *QueuePage) selectedTaskID() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.selected >= 0 && p.selected < len(p.tasks) {
		return p.tasks[p.selected].ID
	}
	return ""
}

func (p *QueuePage) onStartQueue() {
	a := p.app
	if a.queueSvc == nil {
		return
	}
	if err := a.queueSvc.Start(context.Background()); err != nil {
		walkMsgErr(a, L("启动队列失败", "Start queue failed"), err.Error())
		return
	}
	p.refresh()
}

func (p *QueuePage) onPauseQueue() {
	a := p.app
	if a.queueSvc == nil {
		return
	}
	if err := a.queueSvc.Pause(context.Background(), "user"); err != nil {
		walkMsgErr(a, L("暂停队列失败", "Pause queue failed"), err.Error())
		return
	}
	p.refresh()
}

func (p *QueuePage) onClearQueue() {
	a := p.app
	if a.queueSvc == nil {
		return
	}
	answer := walk.MsgBox(p.composite.Form(),
		L("清空队列", "Clear queue"),
		L("确定清空所有未在执行中的任务吗？当前正在执行的任务会保留。",
			"Remove all tasks that are not currently running? The active task will be kept."),
		walk.MsgBoxYesNo|walk.MsgBoxIconQuestion)
	if answer != walk.DlgCmdYes {
		return
	}
	if a.editingTaskID != "" {
		a.cancelEditTask()
	}
	if err := a.queueSvc.ClearTasks(); err != nil {
		walkMsgErr(a, L("清空队列失败", "Clear queue failed"), err.Error())
		return
	}
	p.refresh()
}

func (p *QueuePage) onRerun() {
	a := p.app
	if a.queueSvc == nil {
		return
	}
	id := p.selectedTaskID()
	if id == "" {
		return
	}
	// Output version scanning can read a large output directory; keep it off
	// the UI thread so "Render again" never freezes the window.
	p.rerunBtn.SetEnabled(false)
	go func() {
		_, err := a.queueSvc.RerunTask(id)
		if a.closing || a.mw == nil {
			return
		}
		a.mw.Synchronize(func() {
			p.rerunBtn.SetEnabled(true)
			p.refresh()
			if err != nil {
				walkMsgErr(a, L("重跑失败", "Rerun failed"), err.Error())
			}
		})
	}()
}

func (p *QueuePage) onEdit() {
	a := p.app
	if a.queueSvc == nil {
		return
	}
	id := p.selectedTaskID()
	if id == "" {
		return
	}
	st := a.queueSvc.Status()
	q := a.queueSvc.State()
	var selected *core.TaskRecord
	for i := range q.Tasks {
		if q.Tasks[i].ID == id {
			cp := q.Tasks[i]
			selected = &cp
			break
		}
	}
	if selected == nil {
		return
	}
	if st.ActiveTaskID == id || selected.Status != core.TaskStatusPending {
		walkMsgErr(a, L("无法编辑", "Cannot edit"), L("只能编辑等待中的任务；已完成/失败的任务请用“再次渲染”。",
			"Only pending tasks can be edited. Use Render again for finished or failed tasks."))
		return
	}
	a.editingTaskID = id
	a.switchMode(selected.Mode)
	a.applyTaskToUI(*selected)
	a.applyModeControls()
	a.setStatus(L("正在编辑任务：", "Editing task: ") + id + L("，改好后点“更新任务”。", " — click Update task when done."))
}

func (p *QueuePage) onRemove() {
	a := p.app
	if a.queueSvc == nil {
		return
	}
	id := p.selectedTaskID()
	if id == "" {
		return
	}
	if err := a.queueSvc.RemoveTask(id); err != nil {
		walkMsgErr(a, L("删除失败", "Remove failed"), err.Error())
		return
	}
	p.refresh()
}

func (p *QueuePage) onMoveUp() {
	a := p.app
	if a.queueSvc == nil {
		return
	}
	id := p.selectedTaskID()
	p.mu.Lock()
	idx := p.selected
	p.mu.Unlock()
	if id == "" || idx <= 0 {
		return
	}
	if err := a.queueSvc.MoveTask(id, idx-1); err != nil {
		walkMsgErr(a, L("上移失败", "Move up failed"), err.Error())
		return
	}
	p.refresh()
}

func (p *QueuePage) onMoveDown() {
	a := p.app
	if a.queueSvc == nil {
		return
	}
	id := p.selectedTaskID()
	p.mu.Lock()
	idx := p.selected
	p.mu.Unlock()
	if id == "" {
		return
	}
	if err := a.queueSvc.MoveTask(id, idx+1); err != nil {
		walkMsgErr(a, L("下移失败", "Move down failed"), err.Error())
		return
	}
	p.refresh()
}

func (p *QueuePage) refresh() {
	a := p.app

	if a.queueSvc == nil {
		_ = p.statusLabel.SetText(L("\u961f\u5217\u672a\u521d\u59cb\u5316", "Queue: not initialized"))
		return
	}

	st := a.queueSvc.Status()
	q := a.queueSvc.State()

	selectedID := p.selectedTaskID()

	p.mu.Lock()
	p.tasks = append([]core.TaskRecord(nil), q.Tasks...)
	p.mu.Unlock()

	stateStr := string(q.QueueState)
	switch q.QueueState {
	case core.QueueStateIdle:
		stateStr = L("\u7a7a\u95f2", "idle")
	case core.QueueStateRunning:
		stateStr = L("\u8fd0\u884c\u4e2d", "running")
	case core.QueueStatePaused:
		stateStr = L("\u5df2\u6682\u505c", "paused")
	case core.QueueStateStopping:
		stateStr = L("\u505c\u6b62\u4e2d", "stopping")
	}
	pending := 0
	running := 0
	succeeded := 0
	failed := 0
	for _, t := range q.Tasks {
		switch t.Status {
		case core.TaskStatusPending, core.TaskStatusQueued, core.TaskStatusSubmitting:
			pending++
		case core.TaskStatusRunning:
			running++
		case core.TaskStatusSucceeded:
			succeeded++
		case core.TaskStatusFailed, core.TaskStatusCanceled, core.TaskStatusInterrupted:
			failed++
		}
	}
	status := fmt.Sprintf(L("\u961f\u5217%s\uff0c\u7b49\u5f85 %d\uff0c\u8fd0\u884c %d\uff0c\u6210\u529f %d\uff0c\u5931\u8d25/\u53d6\u6d88 %d",
		"Queue: %s | pending %d | running %d | succeeded %d | failed/canceled %d"),
		stateStr, pending, running, succeeded, failed)
	if q.Server.PID > 0 {
		status += fmt.Sprintf(L("\uff5cserve PID %d", " | serve PID %d"), q.Server.PID)
	}
	_ = p.statusLabel.SetText(status)

	lines := make([]string, len(q.Tasks))
	restore := -1
	for i, t := range q.Tasks {
		prefix := "waiting"
		switch t.Status {
		case core.TaskStatusSubmitting, core.TaskStatusQueued, core.TaskStatusRunning:
			prefix = "rendering"
		case core.TaskStatusSucceeded:
			prefix = "finished"
		case core.TaskStatusFailed:
			prefix = "error"
		case core.TaskStatusCanceled, core.TaskStatusInterrupted:
			prefix = "canceled"
		}
		title := t.Title
		if title == "" {
			title = truncateRunes(t.Prompt, 50)
		}
		line := fmt.Sprintf("%s: [%s] %s", prefix, t.Mode, title)
		if t.Output.FileName != "" {
			line += " -> " + t.Output.FileName
		}
		lines[i] = line
		if selectedID != "" && t.ID == selectedID {
			restore = i
		}
	}
	_ = p.taskList.SetModel(lines)
	if restore >= 0 {
		_ = p.taskList.SetCurrentIndex(restore)
		p.mu.Lock()
		p.selected = restore
		p.mu.Unlock()
	} else if len(lines) > 0 {
		_ = p.taskList.SetCurrentIndex(0)
		p.mu.Lock()
		p.selected = 0
		p.mu.Unlock()
	} else {
		_ = p.taskList.SetCurrentIndex(-1)
		p.mu.Lock()
		p.selected = -1
		p.mu.Unlock()
	}

	var selectedTask *core.TaskRecord
	p.mu.Lock()
	if p.selected >= 0 && p.selected < len(p.tasks) {
		cp := p.tasks[p.selected]
		selectedTask = &cp
	}
	p.mu.Unlock()
	if a != nil {
		a.updateQueueTaskSummary(selectedTask)
		a.syncQueueRecycleBox()
	}

	p.updateButtonsLocked(st)
	a.updateQueueStage(st, &q)
}

func (p *QueuePage) updateButtons() {
	p.mu.Lock()
	defer p.mu.Unlock()
	var st queue.Status
	if p.app.queueSvc != nil {
		st = p.app.queueSvc.Status()
	}
	p.updateButtonsLocked(st)
}

func (p *QueuePage) updateButtonsLocked(st queue.Status) {
	running := st.State == core.QueueStateRunning || st.State == core.QueueStateStopping

	hasSel := p.selected >= 0 && p.selected < len(p.tasks)
	var selTask *core.TaskRecord
	if hasSel {
		selTask = &p.tasks[p.selected]
	}

	p.rerunBtn.SetEnabled(hasSel && selTask != nil)
	p.editBtn.SetEnabled(hasSel && selTask != nil && selTask.Status == core.TaskStatusPending && st.ActiveTaskID != selTask.ID)
	p.removeBtn.SetEnabled(hasSel && selTask != nil && !running)
	p.moveUpBtn.SetEnabled(hasSel && p.selected > 0)
	p.moveDownBtn.SetEnabled(hasSel && p.selected < len(p.tasks)-1)
	p.clearBtn.SetEnabled(len(p.tasks) > 0)
}

// taskFromCurrentUI snapshots the active workflow page into a queue task
// record. Output numbering is applied by the caller (new path for Add, kept
// path for Update).
func (a *App) taskFromCurrentUI() (core.TaskRecord, error) {
	a.collectUI()
	in, err := a.currentInput()
	if err != nil {
		return core.TaskRecord{}, err
	}
	task := core.TaskRecord{
		ID:     fmt.Sprintf("tsk_%d", time.Now().UnixNano()),
		Mode:   in.mode,
		Title:  truncateRunes(in.prompt, 60),
		Prompt: in.prompt,
		Params: core.TaskParams{
			Size:         in.size,
			Orientation:  in.orientation,
			Vram:         in.vram,
			Frames:       fmt.Sprintf("%d", in.frames),
			Seconds:      a.durEdit.Text(),
			ByFrames:     a.durChk.Checked(),
			Seed:         in.seed,
			Audio:        in.audio,
			AudioMode:    in.audioMode,
			OutputPrefix: in.prefix,
		},
		Inputs: core.TaskInputs{
			Images:     in.images,
			Videos:     in.videos,
			Audios:     in.audios,
			FirstFrame: in.firstFrame,
			LastFrame:  in.lastFrame,
		},
	}
	if in.mode == modeUpscale {
		st := a.upscale.State()
		task.Params.UpscaleMode = st.Mode
		task.Inputs.UpscaleInput = st.Input
	}
	if in.lora.File != "" {
		if in.mode == modeFL {
			task.Params.FLLora = in.lora.File
		} else {
			task.Params.RefLora = in.lora.File
		}
	}
	return task, nil
}

// applyTaskToUI loads a persisted task back into its workflow page so the user
// can edit it and either update the task or add it as a new one.
func (a *App) applyTaskToUI(task core.TaskRecord) {
	_ = a.prefixEdit.SetText(task.Params.OutputPrefix)
	_ = a.sizeCombo.SetText(sizeLabelForValue(task.Params.Size, task.Params.Orientation))
	_ = a.orientCombo.SetCurrentIndex(orientationIndex(task.Params.Orientation))
	_ = a.vramCombo.SetCurrentIndex(vramIndex(task.Params.Vram))
	_ = a.framesEdit.SetText(task.Params.Frames)
	_ = a.durEdit.SetText(task.Params.Seconds)
	a.durChk.SetChecked(task.Params.ByFrames)
	a.seedEdit.SetValue(float64(task.Params.Seed))
	a.syncSeedModeLabel()
	a.audioChk.SetChecked(task.Params.Audio)
	_ = a.audioModeCombo.SetCurrentIndex(audioModeComboIndex(task.Params.AudioMode))

	lora := task.Params.FLLora
	if lora == "" {
		lora = task.Params.RefLora
	}
	if task.Mode == modeFL {
		a.cfg.UI.FLLora = lora
	} else {
		a.cfg.UI.RefLora = lora
	}
	a.rebuildLoraCombo()

	switch task.Mode {
	case modeRef:
		a.ref.Apply(core.RefState{
			Images: task.Inputs.Images, Videos: task.Inputs.Videos,
			Audios: task.Inputs.Audios, Prompt: task.Prompt,
		})
	case modeFL:
		a.fl.Apply(core.FLState{
			FirstFrame: task.Inputs.FirstFrame, LastFrame: task.Inputs.LastFrame,
			Images: task.Inputs.Images, Videos: task.Inputs.Videos,
			Audios: task.Inputs.Audios, Prompt: task.Prompt,
		})
	case modeImg:
		a.img.Apply(core.ImgState{Images: task.Inputs.Images, Prompt: task.Prompt})
	case modeUpscale:
		a.upscale.Apply(core.UpscaleState{Input: task.Inputs.UpscaleInput, Mode: task.Params.UpscaleMode})
	}
	a.applyLengthMode()
	a.refreshOutputPreview()
}

// addCurrentToQueue snapshots the active workflow page and appends it to the
// queue. Called by the "加入队列" button in the right-hand action row.
func (a *App) addCurrentToQueue() {
	if a.mode() == modeQueue {
		walkMsgInfo(a, L("任务队列", "Task queue"), L("队列页没有可加入的任务。请在各功能页填好参数后加入。",
			"The queue page has no task to add. Fill in a workflow page first."))
		return
	}
	task, err := a.taskFromCurrentUI()
	if err != nil {
		walkMsgErr(a, L("参数有误", "Invalid settings"), err.Error())
		return
	}
	ext := ".mp4"
	if task.Mode == modeImg {
		ext = ".png"
	}
	outDir := a.cfg.Settings.OutputDir
	if outDir == "" {
		walkMsgErr(a, L("输出目录为空", "Output folder empty"), L("请先在设置里指定输出目录。", "Set the output folder in Settings first."))
		return
	}
	reserved := map[string]struct{}{}
	if a.queueSvc != nil {
		for _, t := range a.queueSvc.State().Tasks {
			if t.Output.Path != "" {
				reserved[strings.ToLower(t.Output.Path)] = struct{}{}
			}
		}
	}
	out, err := core.ReserveOutputPath(outDir, task.Params.OutputPrefix, ext, 1, reserved)
	if err != nil {
		walkMsgErr(a, L("无法预留输出路径", "Cannot reserve output path"), err.Error())
		return
	}
	task.Output = out

	if a.queueSvc == nil {
		walkMsgErr(a, L("队列未初始化", "Queue not initialized"), L("请重启应用。", "Please restart the app."))
		return
	}
	if _, err = a.queueSvc.Add(task); err != nil {
		walkMsgErr(a, L("加入队列失败", "Add to queue failed"), err.Error())
		return
	}
	a.editingTaskID = ""
	a.applyModeControls()
	if a.queuePage != nil {
		a.queuePage.refresh()
	}
	a.setStatus(L("已加入队列：", "Added to queue: ") + out.FileName)
	// Switch to the queue page so the user can start immediately.
	a.switchMode(modeQueue)
}

// updateCurrentQueueTask writes the current workflow page settings back to the
// task selected with Edit. The output number is kept; only the prefix/name are
// regenerated when the prefix changed.
func (a *App) updateCurrentQueueTask() {
	if a.editingTaskID == "" {
		walkMsgInfo(a, L("更新任务", "Update task"), L("请先在队列页选中任务并点“编辑”。",
			"Select a task on the queue page and click Edit first."))
		return
	}
	if a.mode() == modeQueue {
		walkMsgInfo(a, L("任务队列", "Task queue"), L("请回到对应的功能页修改参数，再点“更新任务”。",
			"Go back to the task's workflow page, then click Update task."))
		return
	}
	if a.queueSvc == nil {
		return
	}
	q := a.queueSvc.State()
	var old *core.TaskRecord
	for i := range q.Tasks {
		if q.Tasks[i].ID == a.editingTaskID {
			cp := q.Tasks[i]
			old = &cp
			break
		}
	}
	if old == nil {
		a.editingTaskID = ""
		a.applyModeControls()
		walkMsgErr(a, L("更新任务失败", "Update task failed"), L("原任务已不存在，请重新加入队列。",
			"The original task no longer exists. Add it to the queue again."))
		return
	}
	task, err := a.taskFromCurrentUI()
	if err != nil {
		walkMsgErr(a, L("参数有误", "Invalid settings"), err.Error())
		return
	}
	if task.Mode != old.Mode {
		walkMsgErr(a, L("无法更新", "Cannot update"), L("任务模式不能改；如需换模式请重新加入队列。",
			"The task mode cannot change. Add a new task instead."))
		return
	}
	out := old.Output
	if task.Params.OutputPrefix != "" {
		out.Prefix = task.Params.OutputPrefix
		out.FileName = core.BuildOutputFileName(out.Prefix, out.BaseNum, out.Version, out.Ext)
		out.Path = filepath.Join(out.Dir, out.FileName)
	}
	task.Output = out
	task.ID = old.ID
	if err := a.queueSvc.EditTask(old.ID, task); err != nil {
		walkMsgErr(a, L("更新任务失败", "Update task failed"), err.Error())
		return
	}
	a.editingTaskID = ""
	a.switchMode(modeQueue)
	if a.queuePage != nil {
		a.queuePage.refresh()
	}
	a.setStatus(L("已更新任务并回到队列：", "Updated task and returned to queue: ") + old.ID)
}

// cancelEditTask leaves task-edit mode without writing anything back.
func (a *App) cancelEditTask() {
	if a.editingTaskID == "" {
		return
	}
	a.editingTaskID = ""
	a.applyModeControls()
	a.setStatus(L("已取消更新任务。", "Task update canceled."))
}

// initQueueService creates the queue service with the Phase 5.5 router backend.
func (a *App) initQueueService() (*queue.Service, error) {
	path := core.QueuePath()
	var rt *router.Router
	svc, err := queue.New(queue.Options{
		Path: path,
		Backend: func(ctx context.Context) (engine.Backend, error) {
			rt = router.New(router.Options{
				ServeForSession: func(key router.SessionKey) (engine.Backend, error) {
					b := serve.NewLocalBackend(serve.Options{
						Settings:    a.cfg.Settings,
						Listen:      "127.0.0.1:8765",
						Checkpoint:  key.Checkpoint,
						LoraFile:    key.LoraFile,
						LoraWeight:  key.LoraWeight,
						LoraSampler: key.LoraSampler,
						LoraShift:   key.LoraShift,
						LoraKnots:   key.LoraKnots,
						LoraSteps:   key.LoraSteps,
						OnLine: func(line string) {
							a.enqueue(logEvent{text: "[serve] " + line + "\r\n"})
						},
					})
					return b, nil
				},
				Oneshot: func() engine.Backend {
					return oneshot.New(oneshot.Options{
						WorkDir: a.cfg.Settings.WorkDir,
						Env:     a.cfg.Settings.Env(),
						OnLine: func(line string) {
							a.enqueue(logEvent{text: "  " + line + "\r\n", last: line})
						},
					})
				},
				BuildOneshotPlan: func(spec engine.JobSpec) (core.RenderPlan, error) {
					return a.buildOneshotPlanFromRequest(spec)
				},
				ComponentSig: func() string { return core.ComponentFingerprint(a.cfg.Settings) },
				OnLog: func(line string) {
					a.enqueue(logEvent{text: "[router] " + line + "\r\n"})
				},
			})
			a.queueRouter = rt
			return rt, nil
		},
		BuildSpec: func(task core.TaskRecord) (engine.JobSpec, error) {
			return a.buildQueueSpec(task)
		},
		Finalize: func(ctx context.Context, spec engine.JobSpec, res engine.Result) (string, error) {
			return a.finalizeQueueResult(ctx, spec, res)
		},
		OnLog: func(line string) {
			switch {
			case strings.HasPrefix(line, "task start:"):
				// Make each task transition visible in the log and status bar.
				a.enqueue(logEvent{
					text: "\r\n===== [queue] " + line + " =====\r\n",
					last: L("开始渲染队列任务", "Starting queue task"),
				})
			case strings.HasPrefix(line, "task succeeded:"), strings.HasPrefix(line, "task failed:"):
				a.enqueue(logEvent{text: "[queue] " + line + "\r\n", last: line})
			default:
				a.enqueue(logEvent{text: "[queue] " + line + "\r\n"})
			}
		},
		OnChange: func() {
			if a.queuePage != nil && a.mw != nil {
				a.mw.Synchronize(func() { a.queuePage.refresh() })
			}
		},
	})
	if err != nil {
		return nil, err
	}
	return svc, nil
}

// buildQueueSpec converts a persisted task record into an engine.JobSpec.
// Serve-compatible tasks get a Request-only spec; oneshot-fallback tasks also
// get a fully rebuilt render plan (exe + args) using the reserved output path.
func (a *App) buildQueueSpec(task core.TaskRecord) (engine.JobSpec, error) {
	var kind engine.TaskKind
	switch task.Mode {
	case modeImg:
		kind = engine.TaskKindImage
	case modeRef:
		kind = engine.TaskKindRef2V
	case modeFL:
		kind = engine.TaskKindFL2VA
	case modeUpscale:
		kind = engine.TaskKindUpscale
	default:
		return engine.JobSpec{}, fmt.Errorf("unknown mode: %s", task.Mode)
	}

	frames := 0
	if task.Mode != modeImg {
		if f, e := parseIntSafe(task.Params.Frames); e == nil {
			frames = f
		}
	}
	loraFile := task.Params.FLLora
	if loraFile == "" {
		loraFile = task.Params.RefLora
	}
	// Serve loads the LoRA once at startup, so the request must carry the same
	// schedule the one-shot plan would use. An empty selection stays empty:
	// resolveLora would otherwise pick a recommended distiller.
	var lora loraOption
	if strings.TrimSpace(loraFile) != "" {
		lora = resolveLora(a.cfg.Settings, task.Mode, loraFile)
	}

	req := engine.Request{
		Kind:        kind,
		Prompt:      task.Prompt,
		Images:      task.Inputs.Images,
		Videos:      task.Inputs.Videos,
		Audios:      task.Inputs.Audios,
		FirstFrame:  task.Inputs.FirstFrame,
		LastFrame:   task.Inputs.LastFrame,
		Size:        task.Params.Size,
		Orientation: task.Params.Orientation,
		VRAM:        task.Params.Vram,
		Frames:      frames,
		Seed:        task.Params.Seed,
		Audio:       task.Params.Audio,
		AudioMode:   task.Params.AudioMode,
		Prefix:      task.Output.Prefix,
		LoraFile:    lora.File,
		LoraWeight:  lora.Weight,
		LoraSampler: lora.Sampler,
		LoraShift:   lora.Shift,
		LoraKnots:   lora.Knots,
		LoraSteps:   lora.Steps,
		UpscaleMode: task.Params.UpscaleMode,
		VideoPath:   task.Inputs.UpscaleInput,
		OutputDir:   task.Output.Dir,
	}

	spec := engine.JobSpec{
		Plan: core.RenderPlan{
			OutPath: task.Output.Path,
			Mode:    task.Mode,
		},
		Request: req,
	}

	// Oneshot-fallback tasks need a full render plan (exe + args).
	d := router.Route(kind, req)
	if !d.UseServe {
		in, err := a.planInputFromTask(task, frames, loraFile)
		if err != nil {
			return engine.JobSpec{}, err
		}
		p, err := buildPlan(a.cfg.Settings, in)
		if err != nil {
			return engine.JobSpec{}, fmt.Errorf("重建执行计划失败 (fallback=%s): %w", d.Reason, err)
		}
		spec.Plan = *p
	}
	return spec, nil
}

// finalizeQueueResult performs the same upscale post-processing as the direct
// render path. Other backends already return their final path, so they pass
// through unchanged.
func (a *App) finalizeQueueResult(_ context.Context, spec engine.JobSpec, res engine.Result) (string, error) {
	if strings.TrimSpace(res.TempPath) == "" {
		return res.OutPath, nil
	}
	p := &plan{OutPath: res.OutPath, TempOutPath: res.TempPath, Mode: spec.Plan.Mode}
	if err := a.convertUpscaleFPS(p); err != nil {
		return "", err
	}
	return res.OutPath, nil
}

// buildOneshotPlanFromRequest rebuilds a full `tela render` plan from an
// engine.JobSpec that was originally routed to serve (where Plan only carries
// OutPath/Mode). Used lazily by the router when a serve job fails with the
// tela 0.6.1 ledger-gate error and must be retried via one-shot.
func (a *App) buildOneshotPlanFromRequest(spec engine.JobSpec) (core.RenderPlan, error) {
	req := spec.Request
	mode := string(req.Kind)
	if spec.Plan.Mode != "" {
		mode = spec.Plan.Mode
	}
	in := planInput{
		mode:        mode,
		prompt:      req.Prompt,
		images:      req.Images,
		videos:      req.Videos,
		audios:      req.Audios,
		firstFrame:  req.FirstFrame,
		lastFrame:   req.LastFrame,
		size:        req.Size,
		orientation: req.Orientation,
		vram:        req.VRAM,
		frames:      req.Frames,
		seed:        req.Seed,
		audio:       req.Audio,
		audioMode:   req.AudioMode,
		prefix:      req.Prefix,
		outPath:     spec.Plan.OutPath,
		upscaleMode: req.UpscaleMode,
		videoPath:   req.VideoPath,
	}
	if strings.TrimSpace(req.LoraFile) != "" {
		in.lora = loraOption{
			File:    req.LoraFile,
			Steps:   req.LoraSteps,
			Shift:   req.LoraShift,
			Knots:   req.LoraKnots,
			Sampler: req.LoraSampler,
			Weight:  req.LoraWeight,
		}
	}
	p, err := buildPlan(a.cfg.Settings, in)
	if err != nil {
		return core.RenderPlan{}, err
	}
	return *p, nil
}

// planInputFromTask rebuilds a planInput from a persisted task snapshot.
func (a *App) planInputFromTask(task core.TaskRecord, frames int, loraFile string) (planInput, error) {
	in := planInput{
		mode:        task.Mode,
		prompt:      task.Prompt,
		images:      task.Inputs.Images,
		videos:      task.Inputs.Videos,
		audios:      task.Inputs.Audios,
		firstFrame:  task.Inputs.FirstFrame,
		lastFrame:   task.Inputs.LastFrame,
		size:        task.Params.Size,
		orientation: task.Params.Orientation,
		vram:        task.Params.Vram,
		frames:      frames,
		seed:        task.Params.Seed,
		audio:       task.Params.Audio,
		audioMode:   task.Params.AudioMode,
		prefix:      task.Output.Prefix,
		outPath:     task.Output.Path,
	}
	if loraFile != "" {
		o := resolveLora(a.cfg.Settings, task.Mode, loraFile)
		in.lora = o
	}
	if task.Mode == modeUpscale {
		in.upscaleMode = task.Params.UpscaleMode
		in.videoPath = task.Inputs.UpscaleInput
	}
	return in, nil
}

func parseIntSafe(s string) (int, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, fmt.Errorf("empty")
	}
	var n int
	_, err := fmt.Sscanf(s, "%d", &n)
	return n, err
}

// startAutoRefresh keeps the queue status, task list and progress label live
// while the scheduler is running. The service already pushes OnChange events
// for state changes; this ticker only refreshes elapsed-time style fields.
func (p *QueuePage) startAutoRefresh() {
	if p.stopCh != nil {
		return
	}
	p.stopCh = make(chan struct{})
	go func() {
		ticker := time.NewTicker(1500 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-p.stopCh:
				return
			case <-ticker.C:
				if p.app == nil || p.app.queueSvc == nil || p.app.mw == nil {
					continue
				}
				state := p.app.queueSvc.Status().State
				if state != core.QueueStateRunning && state != core.QueueStateStopping {
					continue
				}
				p.app.mw.Synchronize(func() { p.refresh() })
			}
		}
	}()
}

func (p *QueuePage) stopAutoRefresh() {
	if p.stopCh == nil {
		return
	}
	p.stopOnce.Do(func() { close(p.stopCh) })
}

// updateQueueStage drives the right-hand progress bar and stage label from the
// queue scheduler. Queue jobs do not emit the detailed stage lines used by the
// direct render progress estimator, so the bar uses marquee mode instead of a
// stale percentage.
func (a *App) updateQueueStage(st queue.Status, q *core.QueueFile) {
	if a.prog == nil || a.stageLabel == nil || q == nil {
		return
	}
	if st.State != core.QueueStateRunning && st.State != core.QueueStateStopping {
		if st.State == core.QueueStatePaused {
			a.endProgress(false, L("队列已暂停", "Queue paused"))
		} else {
			a.endProgress(false, L("队列空闲：加入任务后点“开始队列”", "Queue idle: add tasks, then click Start queue"))
		}
		return
	}

	idx := -1
	for i := range q.Tasks {
		if q.Tasks[i].ID == st.ActiveTaskID {
			idx = i
			break
		}
	}
	if idx < 0 {
		for i := range q.Tasks {
			switch q.Tasks[i].Status {
			case core.TaskStatusRunning, core.TaskStatusSubmitting, core.TaskStatusQueued:
				idx = i
				break
			}
		}
	}

	text := L("队列执行中…", "Queue running…")
	if idx >= 0 {
		t := q.Tasks[idx]
		prefix := "waiting"
		switch t.Status {
		case core.TaskStatusSubmitting, core.TaskStatusQueued, core.TaskStatusRunning:
			prefix = "rendering"
		case core.TaskStatusSucceeded:
			prefix = "finished"
		case core.TaskStatusFailed:
			prefix = "error"
		case core.TaskStatusCanceled, core.TaskStatusInterrupted:
			prefix = "canceled"
		}
		title := t.Title
		if title == "" {
			title = truncateRunes(t.Prompt, 40)
		}
		elapsed := ""
		if started, err := time.Parse(time.RFC3339, t.Runtime.StartedAt); err == nil {
			elapsed = " · " + L("已用 ", "elapsed ") + shortDuration(time.Since(started))
		}
		text = fmt.Sprintf(L("队列 %d/%d：%s [%s] %s%s",
			"Queue %d/%d: %s [%s] %s%s"), idx+1, len(q.Tasks), prefix, t.Mode, title, elapsed)
	} else if st.State == core.QueueStateStopping {
		text = L("队列停止中…", "Queue stopping…")
	}
	a.setQueueProgress(text)
}

// Queue shutdown on app exit.
func (a *App) shutdownQueue() {
	if a.queuePage != nil {
		a.queuePage.stopAutoRefresh()
	}
	if a.queueSvc == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = a.queueSvc.Shutdown(ctx)
}
