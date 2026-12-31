package update

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// NoticeFileName is the state-dir marker written before applying an update
// and consumed by the newly started version to create a Need Me notification card.
const NoticeFileName = "update-notice.json"

// PendingNotice describes a completed auto-update awaiting its one-time board notification.
type PendingNotice struct {
	Version         string `json:"version"`
	PreviousVersion string `json:"previous_version,omitempty"`
	ReleaseURL      string `json:"release_url,omitempty"`
}

// NoticePath returns the pending update notice marker path under stateDir.
func NoticePath(stateDir string) string {
	return filepath.Join(stateDir, NoticeFileName)
}

// WritePendingNotice atomically writes the pending update notice marker.
func WritePendingNotice(stateDir string, notice PendingNotice) error {
	if stateDir == "" {
		return errors.New("state dir is required")
	}
	if err := os.MkdirAll(stateDir, 0o755); err != nil {
		return fmt.Errorf("create state dir: %w", err)
	}
	data, err := json.MarshalIndent(notice, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	path := NoticePath(stateDir)
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return fmt.Errorf("write update notice tmp: %w", err)
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("rename update notice: %w", err)
	}
	return nil
}

// ReadPendingNotice loads the pending update notice marker, returning (nil, nil)
// when no notice is pending.
func ReadPendingNotice(stateDir string) (*PendingNotice, error) {
	if stateDir == "" {
		return nil, nil
	}
	data, err := os.ReadFile(NoticePath(stateDir))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, fmt.Errorf("read update notice: %w", err)
	}
	var notice PendingNotice
	if err := json.Unmarshal(data, &notice); err != nil {
		return nil, fmt.Errorf("parse update notice: %w", err)
	}
	if notice.Version == "" {
		return nil, nil
	}
	return &notice, nil
}

// ClearPendingNotice removes the pending update notice marker if present.
func ClearPendingNotice(stateDir string) error {
	if stateDir == "" {
		return nil
	}
	if err := os.Remove(NoticePath(stateDir)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("remove update notice: %w", err)
	}
	return nil
}
