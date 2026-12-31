package state

import (
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// CleanupLogs removes expired or excess .log files from logsDir.
//   - If maxAgeDays > 0, files older than maxAgeDays relative to now are removed.
//   - If maxFiles > 0 and more than maxFiles remain, the oldest files are removed.
// Missing logsDir is treated as a no-op.
func CleanupLogs(logsDir string, maxAgeDays, maxFiles int, now time.Time) (int, error) {
	entries, err := os.ReadDir(logsDir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return 0, nil
		}
		return 0, err
	}

	type logEntry struct {
		path    string
		modTime time.Time
	}

	var files []logEntry
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".log") {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		files = append(files, logEntry{
			path:    filepath.Join(logsDir, e.Name()),
			modTime: info.ModTime(),
		})
	}

	removed := 0
	var remaining []logEntry

	if maxAgeDays > 0 {
		cutoff := now.Add(-time.Duration(maxAgeDays) * 24 * time.Hour)
		for _, f := range files {
			if f.modTime.Before(cutoff) {
				if err := os.Remove(f.path); err == nil {
					removed++
				}
			} else {
				remaining = append(remaining, f)
			}
		}
	} else {
		remaining = files
	}

	if maxFiles > 0 && len(remaining) > maxFiles {
		// Sort oldest first so we remove the oldest excess logs.
		sort.Slice(remaining, func(i, j int) bool {
			if !remaining[i].modTime.Equal(remaining[j].modTime) {
				return remaining[i].modTime.Before(remaining[j].modTime)
			}
			return remaining[i].path < remaining[j].path
		})
		excess := len(remaining) - maxFiles
		for i := 0; i < excess; i++ {
			if err := os.Remove(remaining[i].path); err == nil {
				removed++
			}
		}
	}

	return removed, nil
}
