package state

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestStoreRoundTrip(t *testing.T) {
	dir := t.TempDir()
	store := NewStore(dir)

	st, err := store.Load()
	if err != nil {
		t.Fatalf("Load empty: %v", err)
	}
	if len(st.Runs) != 0 {
		t.Fatalf("expected empty state, got %+v", st)
	}

	now := time.Now().UTC().Truncate(time.Second)
	st.Runs = []ActiveRun{
		{
			TaskID:       "t1",
			ProjectID:    "p1",
			Title:        "fix bug",
			SessionID:    "dida-t1",
			StartedAt:    now,
			PID:          1234,
			DeviceColumn: "PC",
		},
		{
			TaskID:       "t2",
			ProjectID:    "p1",
			Title:        "second",
			SessionID:    "dida-t2",
			StartedAt:    now,
			DeviceColumn: "PC",
		},
	}
	if err := store.Save(st); err != nil {
		t.Fatalf("Save: %v", err)
	}

	got, err := store.Load()
	if err != nil {
		t.Fatalf("Load saved: %v", err)
	}
	if len(got.Runs) != 2 || got.Runs[0].TaskID != "t1" || got.Runs[0].PID != 1234 {
		t.Fatalf("unexpected Runs: %+v", got.Runs)
	}
	if r := got.FindRun("t2"); r == nil || r.SessionID != "dida-t2" {
		t.Fatalf("FindRun(t2) = %+v", r)
	}
	if got.FindRun("nope") != nil {
		t.Fatalf("expected nil for unknown task")
	}
}

func TestLoadLegacySingleActiveRun(t *testing.T) {
	dir := t.TempDir()
	legacy := `{"active":{"task_id":"old","project_id":"p1","session_id":"dida-old","started_at":"2026-12-30T00:00:00Z","device_column":"PC"}}`
	if err := os.WriteFile(filepath.Join(dir, "state.json"), []byte(legacy), 0o644); err != nil {
		t.Fatalf("write legacy state: %v", err)
	}
	got, err := NewStore(dir).Load()
	if err != nil {
		t.Fatalf("Load legacy: %v", err)
	}
	if r := got.FindRun("old"); r == nil || r.SessionID != "dida-old" {
		t.Fatalf("expected legacy active run migrated, got %+v", got.Runs)
	}
}

func TestResolveSessionIDStateless(t *testing.T) {
	// Non-recurring task ignores dates.
	if got := ResolveSessionID("abc", "", "2026-11-25T00:00:00Z", ""); got != "dida-abc" {
		t.Fatalf("non-recurring got %q", got)
	}

	// Recurring task uses startDate in UTC.
	if got := ResolveSessionID("rec", "RRULE:FREQ=WEEKLY", "2026-12-02T00:00:00.000+0000", "2026-12-03T00:00:00.000+0000"); got != "dida-rec-20261202" {
		t.Fatalf("recurring startDate got %q", got)
	}

	// Same cycle rework produces identical session ID.
	if got := ResolveSessionID("rec", "RRULE:FREQ=WEEKLY", "2026-12-02T00:00:00.000+0000", ""); got != "dida-rec-20261202" {
		t.Fatalf("recurring rework got %q", got)
	}

	// Next cycle rolls over automatically without local state.
	if got := ResolveSessionID("rec", "RRULE:FREQ=WEEKLY", "2026-12-09T00:00:00.000+0000", ""); got != "dida-rec-20261209" {
		t.Fatalf("recurring next cycle got %q", got)
	}

	// Recurring task without startDate falls back to dueDate.
	if got := ResolveSessionID("rec", "RRULE:FREQ=DAILY", "", "2026-12-10"); got != "dida-rec-20261210" {
		t.Fatalf("recurring dueDate fallback got %q", got)
	}

	// Recurring task without any valid date falls back to base ID.
	if got := ResolveSessionID("rec", "RRULE:FREQ=DAILY", "", ""); got != "dida-rec" {
		t.Fatalf("recurring no-date fallback got %q", got)
	}
}

func TestCleanupLogs(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)

	makeFile := func(name string, age time.Duration) {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte("log"), 0o644); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
		mt := now.Add(-age)
		if err := os.Chtimes(p, mt, mt); err != nil {
			t.Fatalf("chtimes %s: %v", name, err)
		}
	}

	makeFile("old.log", 20*24*time.Hour)
	makeFile("mid1.log", 5*24*time.Hour)
	makeFile("mid2.log", 3*24*time.Hour)
	makeFile("new.log", 1*time.Hour)
	makeFile("keep.txt", 30*24*time.Hour) // non-.log untouched

	removed, err := CleanupLogs(dir, 14, 2, now)
	if err != nil {
		t.Fatalf("CleanupLogs: %v", err)
	}
	// old.log removed by age; mid1.log removed by maxFiles=2 -> total 2 removed.
	if removed != 2 {
		t.Fatalf("expected 2 removed, got %d", removed)
	}

	for _, shouldExist := range []string{"mid2.log", "new.log", "keep.txt"} {
		if _, err := os.Stat(filepath.Join(dir, shouldExist)); err != nil {
			t.Fatalf("expected %s to remain: %v", shouldExist, err)
		}
	}
	for _, shouldGone := range []string{"old.log", "mid1.log"} {
		if _, err := os.Stat(filepath.Join(dir, shouldGone)); !os.IsNotExist(err) {
			t.Fatalf("expected %s to be deleted", shouldGone)
		}
	}
}
