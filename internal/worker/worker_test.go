package worker

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	"rihha/internal/config"
	"rihha/internal/dida"
	"rihha/internal/pi"
	"rihha/internal/state"
	"rihha/internal/update"
)

type fakeDida struct {
	mu             sync.Mutex
	tasks          map[string]dida.Task
	comments       map[string][]string
	moveCalls      []string
	assignCalls    []string
	unassignCalls  []string
	failAddComment bool
	created        []dida.Task
	taskSeq        int
}

func newFakeDida(tasks ...dida.Task) *fakeDida {
	m := make(map[string]dida.Task, len(tasks))
	for _, t := range tasks {
		m[t.ID] = t
	}
	return &fakeDida{
		tasks:    m,
		comments: map[string][]string{},
	}
}

func (f *fakeDida) FilterTasks(ctx context.Context, projectIDs []string) ([]dida.Task, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []dida.Task
	for _, t := range f.tasks {
		out = append(out, t)
	}
	return out, nil
}

func (f *fakeDida) CreateTask(ctx context.Context, projectID, title, content string) (dida.Task, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.taskSeq++
	id := fmt.Sprintf("new-%d", f.taskSeq)
	t := dida.Task{ID: id, ProjectID: projectID, Title: title, Content: content, Status: 0}
	f.tasks[id] = t
	f.created = append(f.created, t)
	return t, nil
}

func (f *fakeDida) GetTask(ctx context.Context, projectID, taskID string) (dida.Task, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	t, ok := f.tasks[taskID]
	if !ok {
		return dida.Task{}, errors.New("not found")
	}
	return t, nil
}

func (f *fakeDida) ListComments(ctx context.Context, projectID, taskID string) ([]dida.Comment, error) {
	return nil, nil
}

func (f *fakeDida) AddComment(ctx context.Context, projectID, taskID, text string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.failAddComment {
		return errors.New("comment API error")
	}
	f.comments[taskID] = append(f.comments[taskID], text)
	return nil
}

func (f *fakeDida) MoveToColumn(ctx context.Context, projectID, taskID, columnName string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	t := f.tasks[taskID]
	t.ColumnName = columnName
	f.tasks[taskID] = t
	f.moveCalls = append(f.moveCalls, taskID+"->"+columnName)
	return nil
}

func (f *fakeDida) Assign(ctx context.Context, projectID, taskID, username string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	t := f.tasks[taskID]
	t.AssigneeUsername = username
	f.tasks[taskID] = t
	f.assignCalls = append(f.assignCalls, taskID+"->"+username)
	return nil
}

func (f *fakeDida) Unassign(ctx context.Context, projectID, taskID string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	t := f.tasks[taskID]
	t.AssigneeUsername = ""
	f.tasks[taskID] = t
	f.unassignCalls = append(f.unassignCalls, taskID)
	return nil
}

type fakePi struct {
	fn func(ctx context.Context, req pi.RunRequest) (pi.RunResult, error)
}

func (f *fakePi) Run(ctx context.Context, req pi.RunRequest) (pi.RunResult, error) {
	if req.OnStart != nil {
		req.OnStart(4242)
	}
	return f.fn(ctx, req)
}

func testConfig(t *testing.T) config.Config {
	t.Helper()
	return config.Config{
		DeviceName:          "PC",
		DeviceColumn:        "PC",
		BacklogColumn:       "Backlog",
		NeedMeColumn:        "Need Me",
		DoneColumn:          "Done",
		ProjectsRoot:        "/projects",
		WorkCWD:             t.TempDir(),
		StateDir:            t.TempDir(),
		BotName:             "RihhaBot",
		BotUsername:         "bot@example.com",
		HumanName:           "Alice",
		HumanUsername:       "alice@example.com",
		PollIntervalSeconds: 30,
		RunTimeoutMinutes:   10,
		MaxParallelRuns:     1,
	}
}

// pollAndWait starts at most one run and blocks until all run goroutines finish.
func pollAndWait(t *testing.T, w *Worker) PollResult {
	t.Helper()
	res, err := w.PollOnce(context.Background())
	if err != nil {
		t.Fatalf("PollOnce: %v", err)
	}
	w.Wait()
	return res
}

func TestPickNextTaskFilteringAndOrder(t *testing.T) {
	cfg := testConfig(t)
	now := time.Date(2026, 11, 25, 22, 0, 0, 0, time.UTC)

	tasks := []dida.Task{
		{ID: "backlog", ProjectID: "p1", Status: 0, ColumnName: "Backlog", Priority: 5},
		{ID: "future", ProjectID: "p1", Status: 0, ColumnName: "PC", Priority: 5, StartDate: "2026-11-26T10:00:00.000+0000"},
		{ID: "low", ProjectID: "p1", Status: 0, ColumnName: "PC", Priority: 1, CreatedTime: "2026-11-25T10:00:00Z"},
		{ID: "high", ProjectID: "p1", Status: 0, ColumnName: "PC", Priority: 5, StartDate: "2026-11-25T21:00:00.000+0000"},
	}

	picked, ok := PickNextTask(tasks, cfg, now)
	if !ok || picked.ID != "high" {
		t.Fatalf("expected high priority ready task, got ok=%v id=%q", ok, picked.ID)
	}
}

func TestClaimAssignBotAndNeedMeSafeguard(t *testing.T) {
	cfg := testConfig(t)
	store := state.NewStore(cfg.StateDir)
	fd := newFakeDida(dida.Task{
		ID:         "t1",
		ProjectID:  "p1",
		Title:      "check repo",
		Status:     0,
		ColumnName: "PC",
	})

	var assigneeDuringRun string
	fp := &fakePi{fn: func(ctx context.Context, req pi.RunRequest) (pi.RunResult, error) {
		assigneeDuringRun = fd.tasks["t1"].AssigneeUsername
		// Simulate pi moving the card to Need Me but FORGETTING to assign back to human.
		_ = fd.MoveToColumn(ctx, "p1", "t1", "Need Me")
		return pi.RunResult{SessionID: req.SessionID, Settled: true}, nil
	}}

	w := New(cfg, fd, fp, store, nil)
	res := pollAndWait(t, w)
	if !res.Ran {
		t.Fatalf("expected a run to be started, got %+v", res)
	}
	if assigneeDuringRun != "bot@example.com" {
		t.Fatalf("expected bot assigned during run, got %q", assigneeDuringRun)
	}
	if fd.tasks["t1"].AssigneeUsername != "alice@example.com" {
		t.Fatalf("expected Need Me safeguard to assign alice@example.com, got %q", fd.tasks["t1"].AssigneeUsername)
	}
	if len(fd.comments["t1"]) != 0 {
		t.Fatalf("expected no glue comment on clean delivery, got %+v", fd.comments["t1"])
	}
	st, _ := store.Load()
	if len(st.Runs) != 0 {
		t.Fatalf("expected runs cleared, got %+v", st.Runs)
	}
}

func TestCrossColumnSilentRerouteDoesNotAssignHumanAndClearsBot(t *testing.T) {
	cfg := testConfig(t)
	store := state.NewStore(cfg.StateDir)
	fd := newFakeDida(dida.Task{
		ID:         "t-route",
		ProjectID:  "p1",
		Title:      "rpi sensor check",
		Status:     0,
		ColumnName: "PC",
	})

	fp := &fakePi{fn: func(ctx context.Context, req pi.RunRequest) (pi.RunResult, error) {
		// pi silently routes card to RPi without unassigning.
		_ = fd.MoveToColumn(ctx, "p1", "t-route", "RPi")
		return pi.RunResult{SessionID: req.SessionID, Settled: true}, nil
	}}

	w := New(cfg, fd, fp, store, nil)
	res := pollAndWait(t, w)
	if !res.Ran {
		t.Fatalf("expected a run to be started, got %+v", res)
	}
	if fd.tasks["t-route"].ColumnName != "RPi" {
		t.Fatalf("expected card in RPi, got %q", fd.tasks["t-route"].ColumnName)
	}
	if fd.tasks["t-route"].AssigneeUsername != "" {
		t.Fatalf("expected bot assignee cleared and NOT assigned to human, got %q", fd.tasks["t-route"].AssigneeUsername)
	}
	if len(fd.unassignCalls) != 1 || fd.unassignCalls[0] != "t-route" {
		t.Fatalf("expected 1 unassign call, got %+v", fd.unassignCalls)
	}
}

func TestSingleAccountModeSkipsAssignAndPrefixesFallback(t *testing.T) {
	cfg := testConfig(t)
	cfg.BotUsername = ""
	cfg.HumanUsername = ""
	store := state.NewStore(cfg.StateDir)

	fd := newFakeDida(dida.Task{
		ID:         "t-single",
		ProjectID:  "p1",
		Title:      "solo task",
		Status:     0,
		ColumnName: "PC",
	})
	fp := &fakePi{fn: func(ctx context.Context, req pi.RunRequest) (pi.RunResult, error) {
		return pi.RunResult{SessionID: req.SessionID, ExitCode: 1, LastError: "boom"}, errors.New("exit 1")
	}}

	w := New(cfg, fd, fp, store, nil)
	res := pollAndWait(t, w)
	if !res.Ran {
		t.Fatalf("expected a run to be started, got %+v", res)
	}
	if len(fd.assignCalls) != 0 {
		t.Fatalf("expected zero assign calls in single-account mode, got %+v", fd.assignCalls)
	}
	if len(fd.comments["t-single"]) != 1 || !strings.HasPrefix(fd.comments["t-single"][0], "[RihhaBot] ") {
		t.Fatalf("expected [RihhaBot] prefix in single-account fallback comment, got %+v", fd.comments["t-single"])
	}
}

func TestFallbackCommentFailureStillClearsRun(t *testing.T) {
	cfg := testConfig(t)
	store := state.NewStore(cfg.StateDir)
	fd := newFakeDida(dida.Task{
		ID:         "t-fail",
		ProjectID:  "p1",
		Title:      "broken",
		Status:     0,
		ColumnName: "PC",
	})
	fd.failAddComment = true

	fp := &fakePi{fn: func(ctx context.Context, req pi.RunRequest) (pi.RunResult, error) {
		return pi.RunResult{SessionID: req.SessionID, ExitCode: 1, LastError: "err"}, errors.New("exit 1")
	}}

	w := New(cfg, fd, fp, store, nil)
	pollAndWait(t, w)
	st, _ := store.Load()
	if len(st.Runs) != 0 {
		t.Fatalf("expected active run cleared even when fallback comment fails, got %+v", st.Runs)
	}
	if fd.tasks["t-fail"].ColumnName != "PC" {
		t.Fatalf("expected card left in PC when comment failed, got %q", fd.tasks["t-fail"].ColumnName)
	}
}

func TestSafeCommentLengthGuard(t *testing.T) {
	huge := strings.Repeat("中", 2000)
	got := SafeComment(huge, MaxCommentRunes)
	if n := utf8.RuneCountInString(got); n > MaxCommentRunes {
		t.Fatalf("expected <= %d runes, got %d", MaxCommentRunes, n)
	}
	if !strings.HasSuffix(got, "...(truncated)") {
		t.Fatalf("expected truncation suffix, got tail %q", got[len(got)-20:])
	}
}

func TestReconcileInterruptedRun(t *testing.T) {
	cfg := testConfig(t)
	store := state.NewStore(cfg.StateDir)
	_ = store.Save(state.State{
		Runs: []state.ActiveRun{
			{
				TaskID:       "t3",
				ProjectID:    "p1",
				SessionID:    "dida-t3",
				DeviceColumn: "PC",
			},
		},
	})

	fd := newFakeDida(dida.Task{
		ID:         "t3",
		ProjectID:  "p1",
		Status:     0,
		ColumnName: "PC",
	})

	w := New(cfg, fd, &fakePi{}, store, nil)
	if err := w.Reconcile(context.Background()); err != nil {
		t.Fatalf("Reconcile: %v", err)
	}
	if fd.tasks["t3"].ColumnName != "Need Me" {
		t.Fatalf("expected reconciled card in Need Me, got %q", fd.tasks["t3"].ColumnName)
	}
	if fd.tasks["t3"].AssigneeUsername != "alice@example.com" {
		t.Fatalf("expected reconciled card assigned to human, got %q", fd.tasks["t3"].AssigneeUsername)
	}
	st, _ := store.Load()
	if len(st.Runs) != 0 {
		t.Fatalf("expected Runs cleared after reconcile, got %+v", st.Runs)
	}
}

// A live run must not be treated as an orphan by Reconcile while its card is still in the column.
func TestReconcileSkipsLiveRun(t *testing.T) {
	cfg := testConfig(t)
	store := state.NewStore(cfg.StateDir)
	fd := newFakeDida(dida.Task{ID: "t-live", ProjectID: "p1", Status: 0, ColumnName: "PC"})

	started := make(chan struct{})
	fp := &fakePi{fn: func(ctx context.Context, req pi.RunRequest) (pi.RunResult, error) {
		close(started)
		<-ctx.Done()
		return pi.RunResult{SessionID: req.SessionID}, ctx.Err()
	}}
	w := New(cfg, fd, fp, store, nil)

	ctx, cancel := context.WithCancel(context.Background())
	if _, err := w.PollOnce(ctx); err != nil {
		t.Fatalf("PollOnce: %v", err)
	}
	<-started

	if err := w.Reconcile(ctx); err != nil {
		t.Fatalf("Reconcile: %v", err)
	}
	if fd.tasks["t-live"].ColumnName != "PC" {
		t.Fatalf("expected live run card untouched, got %q", fd.tasks["t-live"].ColumnName)
	}
	cancel()
	w.Wait()
}

func TestMoveOutInterruptsLongRunningTask(t *testing.T) {
	cfg := testConfig(t)
	store := state.NewStore(cfg.StateDir)
	fd := newFakeDida(dida.Task{ID: "t-int", ProjectID: "p1", Title: "long job", Status: 0, ColumnName: "PC"})

	started := make(chan struct{})
	canceled := make(chan struct{})
	fp := &fakePi{fn: func(ctx context.Context, req pi.RunRequest) (pi.RunResult, error) {
		close(started)
		<-ctx.Done()
		close(canceled)
		return pi.RunResult{SessionID: req.SessionID, LogPath: req.LogPath, ExitCode: 1}, ctx.Err()
	}}
	w := New(cfg, fd, fp, store, nil)
	w.moveOutGrace = 30 * time.Millisecond

	if _, err := w.PollOnce(context.Background()); err != nil {
		t.Fatalf("first PollOnce: %v", err)
	}
	<-started

	// Human drags the card out of the queue.
	_ = fd.MoveToColumn(context.Background(), "p1", "t-int", "Backlog")
	if _, err := w.PollOnce(context.Background()); err != nil {
		t.Fatalf("second PollOnce: %v", err)
	}
	w.Wait()

	select {
	case <-canceled:
	default:
		t.Fatalf("expected run context to be canceled")
	}
	if got := fd.comments["t-int"]; len(got) != 1 || !strings.Contains(got[0], "已停止 PC 侧运行") {
		t.Fatalf("expected one move-out interrupt comment, got %+v", got)
	}
	if fd.tasks["t-int"].AssigneeUsername != "" {
		t.Fatalf("expected bot assignee cleared on moved-out card, got %q", fd.tasks["t-int"].AssigneeUsername)
	}
	st, _ := store.Load()
	if len(st.Runs) != 0 {
		t.Fatalf("expected runs cleared, got %+v", st.Runs)
	}
}

func TestSelfDeliveryWithinGraceNotInterrupted(t *testing.T) {
	cfg := testConfig(t)
	store := state.NewStore(cfg.StateDir)
	fd := newFakeDida(dida.Task{ID: "t-self", ProjectID: "p1", Title: "wrap up", Status: 0, ColumnName: "PC"})

	moved := make(chan struct{})
	release := make(chan struct{})
	fp := &fakePi{fn: func(ctx context.Context, req pi.RunRequest) (pi.RunResult, error) {
		// pi moves its own card to Need Me but still needs to assign and wrap up.
		_ = fd.MoveToColumn(context.Background(), "p1", "t-self", "Need Me")
		close(moved)
		<-release
		return pi.RunResult{SessionID: req.SessionID, Settled: true}, nil
	}}
	w := New(cfg, fd, fp, store, nil)
	w.moveOutGrace = 300 * time.Millisecond

	if _, err := w.PollOnce(context.Background()); err != nil {
		t.Fatalf("first PollOnce: %v", err)
	}
	<-moved
	// Poll lands while the card is already in Need Me but the process is finishing.
	if _, err := w.PollOnce(context.Background()); err != nil {
		t.Fatalf("second PollOnce: %v", err)
	}
	close(release)
	w.Wait()

	if len(fd.comments["t-self"]) != 0 {
		t.Fatalf("self-delivery must not get an interrupt comment, got %+v", fd.comments["t-self"])
	}
	if fd.tasks["t-self"].AssigneeUsername != "alice@example.com" {
		t.Fatalf("expected Need Me safeguard to assign human, got %q", fd.tasks["t-self"].AssigneeUsername)
	}
}

func TestDraggedBackCardCancelsPendingInterrupt(t *testing.T) {
	cfg := testConfig(t)
	store := state.NewStore(cfg.StateDir)
	fd := newFakeDida(dida.Task{ID: "t-back", ProjectID: "p1", Title: "oops", Status: 0, ColumnName: "PC"})

	started := make(chan struct{})
	canceled := make(chan struct{})
	fp := &fakePi{fn: func(ctx context.Context, req pi.RunRequest) (pi.RunResult, error) {
		close(started)
		<-ctx.Done()
		close(canceled)
		return pi.RunResult{SessionID: req.SessionID}, ctx.Err()
	}}
	w := New(cfg, fd, fp, store, nil)
	w.moveOutGrace = 80 * time.Millisecond

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if _, err := w.PollOnce(ctx); err != nil {
		t.Fatalf("first PollOnce: %v", err)
	}
	<-started

	_ = fd.MoveToColumn(ctx, "p1", "t-back", "Backlog")
	if _, err := w.PollOnce(ctx); err != nil {
		t.Fatalf("arm PollOnce: %v", err)
	}
	// Dragged back before the grace timer fires.
	_ = fd.MoveToColumn(ctx, "p1", "t-back", "PC")
	if _, err := w.PollOnce(ctx); err != nil {
		t.Fatalf("disarm PollOnce: %v", err)
	}

	time.Sleep(180 * time.Millisecond)
	select {
	case <-canceled:
		t.Fatalf("run should not be canceled after the card returned to the queue")
	default:
	}

	cancel()
	w.Wait()
	for _, c := range fd.comments["t-back"] {
		if strings.Contains(c, "已停止") {
			t.Fatalf("unexpected move-out comment after drag-back: %q", c)
		}
	}
}

func TestSlotLimitKeepsSecondTaskQueued(t *testing.T) {
	cfg := testConfig(t) // MaxParallelRuns = 1
	store := state.NewStore(cfg.StateDir)
	fd := newFakeDida(
		dida.Task{ID: "a", ProjectID: "p1", Title: "first", Status: 0, ColumnName: "PC", Priority: 5, CreatedTime: "2026-12-01T00:00:00Z"},
		dida.Task{ID: "b", ProjectID: "p1", Title: "second", Status: 0, ColumnName: "PC", Priority: 1, CreatedTime: "2026-12-02T00:00:00Z"},
	)

	starts := make(chan string, 4)
	fp := &fakePi{fn: func(ctx context.Context, req pi.RunRequest) (pi.RunResult, error) {
		starts <- req.SessionID
		<-ctx.Done()
		return pi.RunResult{SessionID: req.SessionID}, ctx.Err()
	}}
	w := New(cfg, fd, fp, store, nil)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if res, err := w.PollOnce(ctx); err != nil || !res.Ran {
		t.Fatalf("first PollOnce res=%+v err=%v", res, err)
	}
	<-starts

	res, err := w.PollOnce(ctx)
	if err != nil || res.Ran {
		t.Fatalf("expected no second run while slot occupied, got res=%+v err=%v", res, err)
	}
	select {
	case sid := <-starts:
		t.Fatalf("unexpected second run started: %s", sid)
	default:
	}
	cancel()
	w.Wait()
}

func TestParallelSlotsRunTwoTasksConcurrently(t *testing.T) {
	cfg := testConfig(t)
	cfg.MaxParallelRuns = 2
	// Single-account mode keeps the fake pi goroutines focused on the slot logic.
	cfg.BotUsername = ""
	cfg.HumanUsername = ""
	store := state.NewStore(cfg.StateDir)
	fd := newFakeDida(
		dida.Task{ID: "a", ProjectID: "p1", Title: "first", Status: 0, ColumnName: "PC", Priority: 5, CreatedTime: "2026-12-01T00:00:00Z"},
		dida.Task{ID: "b", ProjectID: "p1", Title: "second", Status: 0, ColumnName: "PC", Priority: 1, CreatedTime: "2026-12-02T00:00:00Z"},
	)

	starts := make(chan string, 4)
	fp := &fakePi{fn: func(ctx context.Context, req pi.RunRequest) (pi.RunResult, error) {
		starts <- req.SessionID
		<-ctx.Done()
		return pi.RunResult{SessionID: req.SessionID}, ctx.Err()
	}}
	w := New(cfg, fd, fp, store, nil)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	for i := 0; i < 2; i++ {
		res, err := w.PollOnce(ctx)
		if err != nil || !res.Ran {
			t.Fatalf("PollOnce #%d res=%+v err=%v", i+1, res, err)
		}
	}

	got := map[string]bool{}
	for i := 0; i < 2; i++ {
		select {
		case sid := <-starts:
			got[sid] = true
		case <-time.After(2 * time.Second):
			t.Fatalf("expected two concurrent runs, only saw %v", got)
		}
	}
	if len(got) != 2 {
		t.Fatalf("expected two distinct sessions running concurrently, got %v", got)
	}

	st, err := store.Load()
	if err != nil {
		t.Fatalf("Load state: %v", err)
	}
	if len(st.Runs) != 2 {
		t.Fatalf("expected 2 persisted runs, got %+v", st.Runs)
	}

	res, err := w.PollOnce(ctx)
	if err != nil || res.Ran {
		t.Fatalf("expected no third run while both slots full, got res=%+v err=%v", res, err)
	}

	cancel()
	w.Wait()
}

func TestBuildWakeupPromptParameterized(t *testing.T) {
	cfg := testConfig(t)
	cfg.DeviceName = "MacStudio"
	cfg.DeviceColumn = "Mac"
	cfg.NeedMeColumn = "HumanReview"
	cfg.HumanName = "Bob"
	cfg.HumanUsername = "bob@example.com"

	p := BuildWakeupPrompt(cfg, dida.Task{ID: "x1", ProjectID: "p9", Title: "Audit logs"})
	for _, want := range []string{"MacStudio", "Mac", "HumanReview", "Bob", "bob@example.com", "projectId=p9, taskId=x1"} {
		if !strings.Contains(p, want) {
			t.Fatalf("expected wakeup prompt to contain %q, got:\n%s", want, p)
		}
	}
	// Assign must come before the final card move.
	assign := strings.Index(p, "指派给 Bob")
	move := strings.Index(p, "移至")
	if assign < 0 || move < 0 || assign > move {
		t.Fatalf("expected assign before move in wakeup prompt:\n%s", p)
	}
}

func TestPausePreventsNewClaimsUntilResume(t *testing.T) {
	cfg := testConfig(t)
	store := state.NewStore(cfg.StateDir)
	fd := newFakeDida(dida.Task{ID: "t1", ProjectID: "p1", Title: "queued", Status: 0, ColumnName: "PC"})
	fp := &fakePi{fn: func(ctx context.Context, req pi.RunRequest) (pi.RunResult, error) {
		return pi.RunResult{SessionID: req.SessionID, Settled: true}, nil
	}}
	w := New(cfg, fd, fp, store, io.Discard)

	w.Pause()
	res, err := w.PollOnce(context.Background())
	if err != nil {
		t.Fatalf("PollOnce while paused: %v", err)
	}
	if res.Ran {
		t.Fatalf("expected no claim while paused")
	}
	release, ok := w.PauseForUpdate(context.Background())
	if !ok {
		t.Fatalf("expected PauseForUpdate to succeed with no active runs")
	}
	release()
	res = pollAndWait(t, w)
	if !res.Ran {
		t.Fatalf("expected claim after Resume")
	}
}

func TestUpdateNoticeCreatesNeedMeCardOnce(t *testing.T) {
	cfg := testConfig(t)
	cfg.ProjectIDs = []string{"p1"}
	cfg.AutoUpdateNotifyCard = true
	store := state.NewStore(cfg.StateDir)
	fd := newFakeDida()
	w := New(cfg, fd, &fakePi{}, store, io.Discard)

	if err := update.WritePendingNotice(cfg.StateDir, update.PendingNotice{
		Version:         "v0.2.0",
		PreviousVersion: "v0.1.0",
		ReleaseURL:      "https://github.com/iroha3/rihha/releases/tag/v0.2.0",
	}); err != nil {
		t.Fatalf("WritePendingNotice: %v", err)
	}

	if _, err := w.PollOnce(context.Background()); err != nil {
		t.Fatalf("PollOnce: %v", err)
	}
	if len(fd.created) != 1 {
		t.Fatalf("expected 1 created card, got %d", len(fd.created))
	}
	task := fd.created[0]
	if !strings.Contains(task.Title, "v0.2.0") || !strings.Contains(task.Title, "PC") {
		t.Fatalf("unexpected title: %q", task.Title)
	}
	if !strings.Contains(task.Content, "v0.1.0") || !strings.Contains(task.Content, "releases/tag/v0.2.0") {
		t.Fatalf("unexpected content: %q", task.Content)
	}
	if !strings.Contains(task.Content, "欢迎继续使用！") {
		t.Fatalf("expected friendly closing line, got %q", task.Content)
	}
	if got := fd.tasks[task.ID].ColumnName; got != "Need Me" {
		t.Fatalf("expected card in Need Me, got %q", got)
	}
	if got := fd.tasks[task.ID].AssigneeUsername; got != "alice@example.com" {
		t.Fatalf("expected assign to human, got %q", got)
	}
	notice, err := update.ReadPendingNotice(cfg.StateDir)
	if err != nil || notice != nil {
		t.Fatalf("expected pending notice cleared, got %+v err=%v", notice, err)
	}

	if _, err := w.PollOnce(context.Background()); err != nil {
		t.Fatalf("second PollOnce: %v", err)
	}
	if len(fd.created) != 1 {
		t.Fatalf("expected no duplicate card, got %d", len(fd.created))
	}
}
