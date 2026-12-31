package worker

import (
	"context"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"rihha/internal/config"
	"rihha/internal/dida"
	"rihha/internal/pi"
	"rihha/internal/prompt"
	"rihha/internal/state"
)

const (
	// MaxCommentRunes keeps glue-layer fallback comments safely under Dida365's
	// 1024-character hard limit.
	MaxCommentRunes = 950

	// defaultMoveOutGrace is how long a run gets to exit on its own after its
	// card leaves the device column. pi's own delivery wraps up within seconds;
	// anything still alive after this window is treated as an external stop.
	defaultMoveOutGrace = 10 * time.Second
)

// PollResult summarizes the result of a single PollOnce call.
type PollResult struct {
	Ran     bool
	Outcome string // "", "started"
}

// NeedsBackoff reports whether the worker loop must sleep/backoff before polling again.
func (r PollResult) NeedsBackoff() bool {
	return r.Outcome == "fallback_failed" || r.Outcome == "unknown"
}

// liveRun is the in-memory handle for one in-flight pi process.
// task/sessionID/logPath/protocolPath are immutable after creation; the rest is
// guarded by Worker.mu.
type liveRun struct {
	task         dida.Task
	sessionID    string
	logPath      string
	protocolPath string

	cancel   context.CancelFunc
	graceSeq int  // bumped on every arm/disarm; a stale timer compares its captured seq
	aborted  bool // set when the run is canceled because its card left the column
}

// Worker polls Dida365 tasks for a single device column and drives pi runs.
type Worker struct {
	cfg    config.Config
	dida   dida.Client
	pi     pi.Runner
	store  *state.Store
	logger *log.Logger
	now    func() time.Time

	stateMu sync.Mutex // guards state.json load-modify-save
	mu      sync.Mutex // guards the runs map and liveRun mutable fields
	runs    map[string]*liveRun
	wg      sync.WaitGroup

	claimMu sync.Mutex // serializes new task claims with Pause()
	paused  bool       // when true, PollOnce reconciles but does not claim new tasks
	pollMu  sync.Mutex // serializes poll cycles; held by PauseForUpdate while installing/restarting

	moveOutGrace time.Duration
}

// New creates a Worker with the given dependencies.
func New(cfg config.Config, didaClient dida.Client, piRunner pi.Runner, store *state.Store, logOut io.Writer) *Worker {
	if logOut == nil {
		logOut = io.Discard
	}
	return &Worker{
		cfg:          cfg,
		dida:         didaClient,
		pi:           piRunner,
		store:        store,
		logger:       log.New(logOut, "[rihha] ", log.LstdFlags),
		now:          time.Now,
		runs:         map[string]*liveRun{},
		moveOutGrace: defaultMoveOutGrace,
	}
}

// CleanupLogs removes expired or excess log files in state_dir/logs.
func (w *Worker) CleanupLogs() {
	logsDir := filepath.Join(w.cfg.StateDir, "logs")
	removed, err := state.CleanupLogs(logsDir, w.cfg.LogRetentionDays, w.cfg.LogMaxFiles, w.now())
	if err != nil {
		w.logger.Printf("log cleanup warning: %v", err)
		return
	}
	if removed > 0 {
		w.logger.Printf("cleaned up %d old log file(s) in %s", removed, logsDir)
	}
}

// Wait blocks until every in-flight run goroutine has finished its post-run bookkeeping.
func (w *Worker) Wait() {
	w.wg.Wait()
}

// Reconcile recovers run markers that do not belong to a live goroutine of this
// process (left behind by a crash or reboot).
func (w *Worker) Reconcile(ctx context.Context) error {
	st, err := w.stateSnapshot()
	if err != nil {
		return err
	}
	for i := range st.Runs {
		active := st.Runs[i]
		if w.isLive(active.TaskID) {
			continue // owned by a running goroutine in this process
		}
		w.logger.Printf("reconciling interrupted run task=%s project=%s", active.TaskID, active.ProjectID)

		t, err := w.dida.GetTask(ctx, active.ProjectID, active.TaskID)
		if err != nil {
			return fmt.Errorf("reconcile get task %s: %w", active.TaskID, err)
		}
		if t.Status == 0 && t.ColumnName == w.cfg.DeviceColumn {
			msg := fmt.Sprintf(
				"上次运行意外中断（设备重启或进程异常退出，session=%s）。请检查后处理，或移回 %s 继续。",
				active.SessionID, w.cfg.DeviceColumn,
			)
			if active.LogPath != "" {
				msg += fmt.Sprintf("\n本地日志：%s", active.LogPath)
			}
			if err := w.moveToNeedMeWithComment(ctx, active.ProjectID, active.TaskID, msg); err != nil {
				return err
			}
		}

		if err := w.removeRun(active.TaskID); err != nil {
			return err
		}
	}
	return nil
}

// Run loops until ctx is canceled, polling at cfg.PollInterval() with failure backoff.
func (w *Worker) Run(ctx context.Context) error {
	w.CleanupLogs()
	if err := w.Reconcile(ctx); err != nil {
		w.logger.Printf("startup reconcile warning: %v", err)
	}
	w.logger.Printf("watching column=%q device=%q work_cwd=%q interval=%s max_parallel=%d dual_account=%v",
		w.cfg.DeviceColumn, w.cfg.DeviceName, w.cfg.WorkCWD, w.cfg.PollInterval(), w.cfg.MaxConcurrentRuns(), w.cfg.DualAccountMode())

	err := w.loop(ctx)
	// Let in-flight runs finish their post-run bookkeeping after cancellation.
	w.Wait()
	return err
}

func (w *Worker) loop(ctx context.Context) error {
	consecutiveFailures := 0
	for {
		res, err := w.PollOnce(ctx)
		if ctx.Err() != nil {
			return ctx.Err()
		}

		failed := err != nil || res.NeedsBackoff()
		if err != nil {
			w.logger.Printf("poll error: %v", err)
		}

		if failed {
			consecutiveFailures++
			wait := backoffDuration(w.cfg.PollInterval(), consecutiveFailures)
			w.logger.Printf("backing off for %s after failure #%d (outcome=%q)", wait, consecutiveFailures, res.Outcome)
			if !sleepContext(ctx, wait) {
				return ctx.Err()
			}
			continue
		}

		consecutiveFailures = 0
		if res.Ran {
			// A run was just started; check immediately whether a free slot allows
			// another queued card.
			continue
		}
		if !sleepContext(ctx, w.cfg.PollInterval()) {
			return ctx.Err()
		}
	}
}

// PollOnce runs one non-blocking poll cycle: reconcile live runs against the
// latest board snapshot, then start at most one ready task if a slot is free.
func (w *Worker) PollOnce(ctx context.Context) (PollResult, error) {
	w.pollMu.Lock()
	defer w.pollMu.Unlock()

	w.notifyPendingUpdate(ctx)

	if err := w.Reconcile(ctx); err != nil {
		return PollResult{}, err
	}

	tasks, err := w.dida.FilterTasks(ctx, w.cfg.ProjectIDs)
	if err != nil {
		return PollResult{}, err
	}

	w.reconcileLiveRuns(tasks)

	live := w.liveTaskIDs()
	if len(live) >= w.cfg.MaxConcurrentRuns() {
		return PollResult{}, nil
	}
	available := make([]dida.Task, 0, len(tasks))
	for _, t := range tasks {
		if !live[t.ID] {
			available = append(available, t)
		}
	}
	task, ok := PickNextTask(available, w.cfg, w.now())
	if !ok {
		return PollResult{}, nil
	}

	claimed, err := w.claimTask(ctx, task)
	if err != nil {
		return PollResult{}, err
	}
	if !claimed {
		return PollResult{}, nil
	}
	return PollResult{Ran: true, Outcome: "started"}, nil
}

// claimTask atomically checks the pause flag and starts a run. Pause() takes
// the same claimMu so an in-progress claim either completes before pausing or
// is prevented entirely while an auto-update is waiting for idle.
func (w *Worker) claimTask(ctx context.Context, task dida.Task) (bool, error) {
	w.claimMu.Lock()
	defer w.claimMu.Unlock()
	if w.paused {
		return false, nil
	}

	if err := os.MkdirAll(w.cfg.WorkCWD, 0o755); err != nil {
		return false, fmt.Errorf("ensure work_cwd %q: %w", w.cfg.WorkCWD, err)
	}

	protocolPath, err := prompt.RenderToFile(w.cfg)
	if err != nil {
		return false, fmt.Errorf("render protocol prompt: %w", err)
	}

	sessionID := state.ResolveSessionID(task.ID, task.RepeatFlag, task.StartDate, task.DueDate)
	started := w.now()
	logPath := filepath.Join(w.cfg.StateDir, "logs", fmt.Sprintf("%s_%s.log", task.ID, started.Format("20060102-150405")))

	if err := w.addRun(state.ActiveRun{
		TaskID:       task.ID,
		ProjectID:    task.ProjectID,
		Title:        task.Title,
		SessionID:    sessionID,
		StartDate:    task.StartDate,
		StartedAt:    started,
		LogPath:      logPath,
		DeviceColumn: w.cfg.DeviceColumn,
	}); err != nil {
		return false, err
	}

	liveRun := &liveRun{
		task:         task,
		sessionID:    sessionID,
		logPath:      logPath,
		protocolPath: protocolPath,
	}
	w.mu.Lock()
	w.runs[task.ID] = liveRun
	w.mu.Unlock()

	w.wg.Add(1)
	go func() {
		defer w.wg.Done()
		w.executeRun(ctx, liveRun)
	}()
	return true, nil
}

// Pause prevents new task claims while allowing existing runs to finish.
func (w *Worker) Pause() {
	w.claimMu.Lock()
	w.paused = true
	w.claimMu.Unlock()
}

// Resume re-enables task claims after a paused update attempt.
func (w *Worker) Resume() {
	w.claimMu.Lock()
	w.paused = false
	w.claimMu.Unlock()
}

// PauseForUpdate pauses new task claims, waits for active runs to finish, and
// holds the poll mutex so no poll cycle is mid-flight while the caller installs
// the update and restarts. On success it returns a release function that resumes
// polling/claiming if the update is aborted; on context cancellation it resumes
// automatically and returns ok=false.
func (w *Worker) PauseForUpdate(ctx context.Context) (release func(), ok bool) {
	w.Pause()
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()
	for {
		w.pollMu.Lock()
		w.mu.Lock()
		active := len(w.runs)
		w.mu.Unlock()
		if active == 0 {
			return func() {
				w.pollMu.Unlock()
				w.Resume()
			}, true
		}
		w.pollMu.Unlock()
		select {
		case <-ctx.Done():
			w.Resume()
			return nil, false
		case <-ticker.C:
		}
	}
}

// reconcileLiveRuns compares in-flight runs against the current board snapshot.
// A run whose card is no longer in the device column (or no longer listed) gets a
// grace timer; canceling happens only if the process is still alive afterwards.
func (w *Worker) reconcileLiveRuns(tasks []dida.Task) {
	byID := make(map[string]dida.Task, len(tasks))
	for _, t := range tasks {
		byID[t.ID] = t
	}

	type armed struct {
		taskID string
		seq    int
	}
	var toArm []armed

	w.mu.Lock()
	for id, live := range w.runs {
		t, present := byID[id]
		live.graceSeq++
		if present && t.ColumnName == w.cfg.DeviceColumn {
			continue // still in place; any pending timer is now stale
		}
		toArm = append(toArm, armed{taskID: id, seq: live.graceSeq})
	}
	w.mu.Unlock()

	for _, a := range toArm {
		taskID, seq := a.taskID, a.seq
		time.AfterFunc(w.moveOutGrace, func() { w.checkMoveOut(taskID, seq) })
	}
}

// checkMoveOut is the grace timer callback: if the run is still alive and its card
// is still out of the device column, cancel it.
func (w *Worker) checkMoveOut(taskID string, seq int) {
	w.mu.Lock()
	live, ok := w.runs[taskID]
	ok = ok && live.graceSeq == seq
	w.mu.Unlock()
	if !ok {
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	t, err := w.dida.GetTask(ctx, live.task.ProjectID, taskID)
	if err != nil {
		w.logger.Printf("move-out recheck failed for task=%s: %v", taskID, err)
		return
	}
	if t.Status == 0 && t.ColumnName == w.cfg.DeviceColumn {
		return // dragged back before the grace window expired
	}

	w.mu.Lock()
	if w.runs[taskID] != live || live.graceSeq != seq {
		w.mu.Unlock()
		return
	}
	live.aborted = true
	runCancel := live.cancel
	w.mu.Unlock()

	if runCancel != nil {
		w.logger.Printf("move-out interrupt: task=%s left column %q and was still alive after %s; canceling run",
			taskID, w.cfg.DeviceColumn, w.moveOutGrace)
		runCancel()
	}
}

func (w *Worker) wasAborted(live *liveRun) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return live.aborted
}

// executeRun launches one pi process and finalizes it. It is meant to run in its
// own goroutine so the poll loop stays responsive.
func (w *Worker) executeRun(parent context.Context, live *liveRun) {
	task := live.task

	runCtx, cancel := context.WithTimeout(parent, w.cfg.RunTimeout())
	defer cancel()
	w.mu.Lock()
	live.cancel = cancel
	alreadyAborted := live.aborted
	w.mu.Unlock()
	if alreadyAborted {
		cancel()
	}

	// Claim visibility: assign to Bot before launching pi in dual-account mode.
	if w.cfg.CanAssignBot() && !strings.EqualFold(task.AssigneeUsername, w.cfg.BotUsername) {
		if err := w.dida.Assign(parent, task.ProjectID, task.ID, w.cfg.BotUsername); err != nil {
			w.logger.Printf("warning: failed to assign task=%s to bot %q: %v", task.ID, w.cfg.BotUsername, err)
		}
	}

	w.logger.Printf("starting task=%s title=%q session=%s", task.ID, task.Title, live.sessionID)

	req := pi.RunRequest{
		PiBin:              w.cfg.PiBin,
		WorkDir:            w.cfg.WorkCWD,
		SessionDir:         w.cfg.SessionDir,
		SessionID:          live.sessionID,
		SessionName:        task.Title,
		ProtocolPromptPath: live.protocolPath,
		Prompt:             BuildWakeupPrompt(w.cfg, task),
		LogPath:            live.logPath,
		NoExtensions:       w.cfg.PiNoExtensions,
		NoSkills:           w.cfg.PiNoSkills,
		Approve:            w.cfg.PiApprove,
		OnStart: func(pid int) {
			if err := w.setRunPID(task.ID, pid); err != nil {
				w.logger.Printf("warning: record pid for task=%s: %v", task.ID, err)
			}
		},
	}

	res, runErr := w.pi.Run(runCtx, req)
	w.logger.Printf("finished task=%s exit=%d settled=%v aborted=%v stop=%q dur=%s",
		task.ID, res.ExitCode, res.Settled, res.Aborted, res.LastStopReason, res.Duration.Round(time.Millisecond))

	movedOut := w.wasAborted(live)
	timedOut := runCtx.Err() != nil && parent.Err() == nil && !movedOut

	// Use a bounded background context for post-run Dida cleanup even if runCtx timed out or was canceled.
	cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cleanupCancel()

	outcome := w.finalizeTask(cleanupCtx, task, live.sessionID, res, runErr, timedOut, movedOut)
	w.logger.Printf("outcome task=%s outcome=%s", task.ID, outcome)

	if err := w.removeRun(task.ID); err != nil {
		w.logger.Printf("warning: clear active run for task=%s: %v", task.ID, err)
	}
	w.mu.Lock()
	delete(w.runs, task.ID)
	w.mu.Unlock()
}

func (w *Worker) finalizeTask(ctx context.Context, task dida.Task, sessionID string, res pi.RunResult, runErr error, timedOut, movedOut bool) string {
	latest, err := w.dida.GetTask(ctx, task.ProjectID, task.ID)
	if err != nil {
		w.logger.Printf("post-run task get failed for %s: %v", task.ID, err)
		return "unknown"
	}

	// Interrupted by an external move: the card was dragged out of the device
	// column and the process outlived the grace window. Record it as a plain
	// statement, never guessing whether it should be dragged back.
	if movedOut {
		if latest.Status == 0 {
			w.reconcileMovedAssignee(ctx, task, latest)
			if err := w.dida.AddComment(ctx, task.ProjectID, task.ID, w.formatGlueComment(moveOutComment(w.cfg.DeviceColumn, res, sessionID))); err != nil {
				w.logger.Printf("warning: add move-out comment failed for %s: %v", task.ID, err)
			}
		}
		return "interrupted"
	}

	// Case 1: pi completed the task directly.
	if latest.Status != 0 {
		if res.Succeeded() {
			return "settled"
		}
		return "moved_with_error"
	}

	// Case 2: pi moved the card out of our trigger column.
	if latest.ColumnName != w.cfg.DeviceColumn {
		w.reconcileMovedAssignee(ctx, task, latest)
		if res.Succeeded() {
			return "settled"
		}
		return "moved_with_error"
	}

	// Case 3: Fallback — task is still sitting in the trigger column after pi exited.
	reason := "执行结束但卡片未移出队列"
	switch {
	case timedOut:
		reason = fmt.Sprintf("执行超时（超过 %d 分钟上限）已强制停止", w.cfg.RunTimeoutMinutes)
	case res.LastError != "":
		reason = fmt.Sprintf("执行异常：%s", truncate(res.LastError, 300))
	case runErr != nil:
		reason = fmt.Sprintf("进程异常退出（exit=%d）：%s", res.ExitCode, truncate(runErr.Error(), 300))
	case !res.Settled:
		reason = "会话未正常完成（未收到 agent_settled）"
	}

	msg := fmt.Sprintf("%s。\n本地日志：%s\nsession：%s", reason, res.LogPath, firstNonEmpty(res.SessionID, sessionID))
	if err := w.moveToNeedMeWithComment(ctx, task.ProjectID, task.ID, msg); err != nil {
		w.logger.Printf("fallback handoff failed for %s: %v", task.ID, err)
		return "fallback_failed"
	}
	return "fallback"
}

// reconcileMovedAssignee keeps the human-facing state consistent regardless of
// who moved the card: Need Me always lands on the human, any other column must
// clear Bot's in-progress avatar.
func (w *Worker) reconcileMovedAssignee(ctx context.Context, task dida.Task, latest dida.Task) {
	if latest.ColumnName == w.cfg.NeedMeColumn {
		// Safeguard: ensure Need Me cards are assigned back to the human so
		// native client push notifications fire even if the assignee is missing.
		if w.cfg.CanAssignHuman() && !strings.EqualFold(latest.AssigneeUsername, w.cfg.HumanUsername) {
			if err := w.dida.Assign(ctx, task.ProjectID, task.ID, w.cfg.HumanUsername); err != nil {
				w.logger.Printf("warning: safeguard assign to %q failed for %s: %v", w.cfg.HumanUsername, task.ID, err)
			}
		}
		return
	}
	// Silent cross-column move: never assign to human, and clear Bot's
	// "in-progress" avatar if it was left on the card.
	if w.cfg.CanAssignBot() && strings.EqualFold(latest.AssigneeUsername, w.cfg.BotUsername) {
		if err := w.dida.Unassign(ctx, task.ProjectID, task.ID); err != nil {
			w.logger.Printf("warning: failed to clear bot assignee on moved task %s: %v", task.ID, err)
		}
	}
}

func moveOutComment(deviceColumn string, res pi.RunResult, sessionID string) string {
	msg := fmt.Sprintf("已停止 %s 侧运行：检测到卡片已离开队列", deviceColumn)
	var details []string
	if sid := firstNonEmpty(res.SessionID, sessionID); sid != "" {
		details = append(details, "session="+sid)
	}
	if res.LogPath != "" {
		details = append(details, "日志="+res.LogPath)
	}
	if len(details) > 0 {
		msg += "（" + strings.Join(details, "，") + "）"
	}
	return msg + "。"
}

func (w *Worker) stateSnapshot() (state.State, error) {
	w.stateMu.Lock()
	defer w.stateMu.Unlock()
	return w.store.Load()
}

func (w *Worker) updateRuns(mutate func(runs []state.ActiveRun) []state.ActiveRun) error {
	w.stateMu.Lock()
	defer w.stateMu.Unlock()
	st, err := w.store.Load()
	if err != nil {
		return err
	}
	st.Runs = mutate(st.Runs)
	return w.store.Save(st)
}

func (w *Worker) addRun(run state.ActiveRun) error {
	return w.updateRuns(func(runs []state.ActiveRun) []state.ActiveRun {
		kept := make([]state.ActiveRun, 0, len(runs)+1)
		for _, r := range runs {
			if r.TaskID != run.TaskID {
				kept = append(kept, r)
			}
		}
		return append(kept, run)
	})
}

func (w *Worker) removeRun(taskID string) error {
	return w.updateRuns(func(runs []state.ActiveRun) []state.ActiveRun {
		kept := make([]state.ActiveRun, 0, len(runs))
		for _, r := range runs {
			if r.TaskID != taskID {
				kept = append(kept, r)
			}
		}
		return kept
	})
}

func (w *Worker) setRunPID(taskID string, pid int) error {
	return w.updateRuns(func(runs []state.ActiveRun) []state.ActiveRun {
		for i := range runs {
			if runs[i].TaskID == taskID {
				runs[i].PID = pid
			}
		}
		return runs
	})
}

func (w *Worker) isLive(taskID string) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	_, ok := w.runs[taskID]
	return ok
}

func (w *Worker) liveTaskIDs() map[string]bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	out := make(map[string]bool, len(w.runs))
	for id := range w.runs {
		out[id] = true
	}
	return out
}

func (w *Worker) moveToNeedMeWithComment(ctx context.Context, projectID, taskID, comment string) error {
	formatted := w.formatGlueComment(comment)
	if err := w.dida.AddComment(ctx, projectID, taskID, formatted); err != nil {
		return fmt.Errorf("add fallback comment: %w", err)
	}
	if err := w.dida.MoveToColumn(ctx, projectID, taskID, w.cfg.NeedMeColumn); err != nil {
		return fmt.Errorf("move to %q: %w", w.cfg.NeedMeColumn, err)
	}
	if w.cfg.CanAssignHuman() {
		if err := w.dida.Assign(ctx, projectID, taskID, w.cfg.HumanUsername); err != nil {
			return fmt.Errorf("assign to %q: %w", w.cfg.HumanUsername, err)
		}
	}
	return nil
}

func (w *Worker) formatGlueComment(text string) string {
	msg := strings.TrimSpace(text)
	if !w.cfg.DualAccountMode() && w.cfg.BotName != "" {
		prefix := fmt.Sprintf("[%s] ", w.cfg.BotName)
		if !strings.HasPrefix(msg, prefix) {
			msg = prefix + msg
		}
	}
	return SafeComment(msg, MaxCommentRunes)
}

// SafeComment truncates s to at most maxRunes runes so Dida365's 1024-char limit is never exceeded.
func SafeComment(s string, maxRunes int) string {
	if maxRunes <= 0 {
		maxRunes = MaxCommentRunes
	}
	r := []rune(strings.TrimSpace(s))
	if len(r) <= maxRunes {
		return string(r)
	}
	const ellipsis = "...(truncated)"
	el := []rune(ellipsis)
	if maxRunes <= len(el) {
		return string(r[:maxRunes])
	}
	return string(r[:maxRunes-len(el)]) + ellipsis
}

// PickNextTask filters and deterministically orders eligible tasks for this worker.
func PickNextTask(tasks []dida.Task, cfg config.Config, now time.Time) (dida.Task, bool) {
	allowedProjects := make(map[string]struct{}, len(cfg.ProjectIDs))
	for _, id := range cfg.ProjectIDs {
		allowedProjects[id] = struct{}{}
	}

	var candidates []dida.Task
	for _, t := range tasks {
		if t.Status != 0 || t.ColumnName != cfg.DeviceColumn {
			continue
		}
		if len(allowedProjects) > 0 {
			if _, ok := allowedProjects[t.ProjectID]; !ok {
				continue
			}
		}
		if !IsReadyToRun(t.StartDate, now) {
			continue
		}
		candidates = append(candidates, t)
	}
	if len(candidates) == 0 {
		return dida.Task{}, false
	}

	sort.SliceStable(candidates, func(i, j int) bool {
		if candidates[i].Priority != candidates[j].Priority {
			return candidates[i].Priority > candidates[j].Priority
		}
		if candidates[i].CreatedTime != candidates[j].CreatedTime {
			return candidates[i].CreatedTime < candidates[j].CreatedTime
		}
		return candidates[i].ID < candidates[j].ID
	})
	return candidates[0], true
}

// IsReadyToRun returns true when startDate is empty or <= now.
func IsReadyToRun(startDate string, now time.Time) bool {
	if parsed, ok := state.ParseDidaTime(startDate); ok {
		return !parsed.After(now)
	}
	return true
}

// BuildWakeupPrompt composes the compact, fully parameterized per-run prompt fed to pi.
func BuildWakeupPrompt(cfg config.Config, task dida.Task) string {
	var b strings.Builder
	fmt.Fprintf(&b, "当前设备：%s（监听列：%s，OS：%s）\n", cfg.DeviceName, cfg.DeviceColumn, runtime.GOOS)
	fmt.Fprintf(&b, "工作目录：%s\n", cfg.WorkCWD)
	if cfg.ProjectsRoot != "" {
		fmt.Fprintf(&b, "本地项目根目录：%s\n", cfg.ProjectsRoot)
	}
	fmt.Fprintf(&b, "任务标识：projectId=%s, taskId=%s\n", task.ProjectID, task.ID)
	fmt.Fprintf(&b, "任务标题：%s\n", task.Title)
	if len(task.Tags) > 0 {
		fmt.Fprintf(&b, "任务标签：%s\n", strings.Join(task.Tags, ", "))
	}
	b.WriteString("\n请按系统提示词中的异步看板协作协议执行：\n")
	b.WriteString("1. 先用 dida-cli 读取该任务的最新详情（task get）与全部评论（task comment list），注意返工意见、转单历史或来源卡片指针；\n")
	b.WriteString("2. 如当前设备无法承接且明确目标设备，按静默原卡转单规则移动原卡即可（受防乒乓球护栏约束）；\n")
	if cfg.DualAccountMode() {
		fmt.Fprintf(&b, "3. 完成后写一条 ≤ 800 字的高信息密度评论（必要时外链外部文档）；先将卡片指派给 %s（%s），最后再将卡片移至 %q；移卡是本回合最后一条外部命令，之后一句话收尾即结束。\n",
			cfg.HumanName, cfg.HumanUsername, cfg.NeedMeColumn)
	} else {
		fmt.Fprintf(&b, "3. 完成后写一条 ≤ 800 字的高信息密度评论（以 [%s] 开头，必要时外链外部文档），最后将卡片移至 %q（移卡是本回合最后一条外部命令，之后一句话收尾即结束）。\n",
			cfg.BotName, cfg.NeedMeColumn)
	}
	return b.String()
}

func backoffDuration(base time.Duration, failures int) time.Duration {
	if base <= 0 {
		base = 30 * time.Second
	}
	if failures <= 1 {
		return base
	}
	mult := failures
	if mult > 5 {
		mult = 5
	}
	return time.Duration(mult) * base
}

func sleepContext(ctx context.Context, d time.Duration) bool {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

func truncate(s string, maxRunes int) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) <= maxRunes {
		return string(r)
	}
	return string(r[:maxRunes]) + "..."
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}
