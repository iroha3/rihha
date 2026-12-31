package state

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// ActiveRun represents an in-flight pi execution tracked for local crash recovery.
type ActiveRun struct {
	TaskID       string    `json:"task_id"`
	ProjectID    string    `json:"project_id"`
	Title        string    `json:"title"`
	SessionID    string    `json:"session_id"`
	StartDate    string    `json:"start_date,omitempty"`
	StartedAt    time.Time `json:"started_at"`
	PID          int       `json:"pid,omitempty"`
	LogPath      string    `json:"log_path,omitempty"`
	DeviceColumn string    `json:"device_column"`
}

// State is the minimal local runtime marker stored in StateDir/state.json.
// Only in-flight run markers are persisted for crash reconciliation; task
// session mapping is completely stateless.
type State struct {
	Runs []ActiveRun `json:"runs,omitempty"`
}

// FindRun returns a pointer to the active run for taskID, or nil if absent.
func (s *State) FindRun(taskID string) *ActiveRun {
	for i := range s.Runs {
		if s.Runs[i].TaskID == taskID {
			return &s.Runs[i]
		}
	}
	return nil
}

// Store manages atomic persistence of State on disk.
type Store struct {
	path string
}

// NewStore returns a Store rooted at stateDir/state.json.
func NewStore(stateDir string) *Store {
	return &Store{path: filepath.Join(stateDir, "state.json")}
}

// Path returns the underlying state file path.
func (s *Store) Path() string {
	return s.path
}

// Load reads state.json, returning an empty State if the file does not exist yet.
func (s *Store) Load() (State, error) {
	data, err := os.ReadFile(s.path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return State{}, nil
		}
		return State{}, fmt.Errorf("read state %q: %w", s.path, err)
	}
	// Accept the legacy single-run "active" field so an upgrade never loses a
	// leftover marker written by the previous version.
	var decoded struct {
		Runs   []ActiveRun `json:"runs"`
		Active *ActiveRun  `json:"active"`
	}
	if err := json.Unmarshal(data, &decoded); err != nil {
		return State{}, fmt.Errorf("parse state %q: %w", s.path, err)
	}
	st := State{Runs: decoded.Runs}
	if len(st.Runs) == 0 && decoded.Active != nil {
		st.Runs = []ActiveRun{*decoded.Active}
	}
	return st, nil
}

// Save writes state.json atomically via a temporary file rename.
func (s *Store) Save(st State) error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return fmt.Errorf("create state dir: %w", err)
	}
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return fmt.Errorf("write state tmp: %w", err)
	}
	if err := os.Rename(tmp, s.path); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("rename state file: %w", err)
	}
	return nil
}

// ParseDidaTime parses Dida365 timestamp strings across supported formats.
func ParseDidaTime(raw string) (time.Time, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return time.Time{}, false
	}
	layouts := []string{
		time.RFC3339Nano,
		time.RFC3339,
		"2006-01-02T15:04:05.000-0700",
		"2006-01-02T15:04:05-0700",
		"2006-01-02T15:04:05.000Z",
		"2006-01-02",
	}
	for _, layout := range layouts {
		if parsed, err := time.Parse(layout, s); err == nil {
			return parsed, true
		}
	}
	return time.Time{}, false
}

// ResolveSessionID returns a deterministic, stateless pi --session-id for a task.
//   - Non-recurring tasks: "dida-<taskId>"
//   - Recurring tasks (repeatFlag != ""): "dida-<taskId>-<YYYYMMDD>" derived from
//     startDate (preferred) or dueDate in UTC, so rework within the same cycle
//     reuses the session while new cycles automatically start fresh.
func ResolveSessionID(taskID, repeatFlag, startDate, dueDate string) string {
	base := "dida-" + taskID
	if strings.TrimSpace(repeatFlag) == "" {
		return base
	}
	dateStr := strings.TrimSpace(startDate)
	if dateStr == "" {
		dateStr = strings.TrimSpace(dueDate)
	}
	if parsed, ok := ParseDidaTime(dateStr); ok {
		return fmt.Sprintf("%s-%s", base, parsed.UTC().Format("20060102"))
	}
	return base
}
