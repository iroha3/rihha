package lock

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// ErrLocked is returned when another rihha process already holds the state directory lock.
var ErrLocked = errors.New("rihha lock already held by another process")

// FileLock holds an OS-level exclusive lock on a file inside stateDir.
type FileLock struct {
	path string
	file *os.File
}

// Acquire acquires a non-blocking exclusive OS lock at <stateDir>/rihha.lock.
func Acquire(stateDir string) (*FileLock, error) {
	if err := os.MkdirAll(stateDir, 0o755); err != nil {
		return nil, fmt.Errorf("create state dir for lock: %w", err)
	}
	lockPath := filepath.Join(stateDir, "rihha.lock")
	f, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return nil, fmt.Errorf("open lock file %q: %w", lockPath, err)
	}
	if err := lockFile(f); err != nil {
		existingPID := readPID(lockPath)
		_ = f.Close()
		if errors.Is(err, ErrLocked) {
			if existingPID > 0 {
				return nil, fmt.Errorf("%w (pid=%d, lock=%s)", ErrLocked, existingPID, lockPath)
			}
			return nil, fmt.Errorf("%w (lock=%s)", ErrLocked, lockPath)
		}
		return nil, fmt.Errorf("acquire lock %q: %w", lockPath, err)
	}

	_ = f.Truncate(0)
	_, _ = f.Seek(0, 0)
	_, _ = f.WriteString(strconv.Itoa(os.Getpid()) + "\n")
	_ = f.Sync()

	return &FileLock{path: lockPath, file: f}, nil
}

// Path returns the lock file path.
func (l *FileLock) Path() string {
	if l == nil {
		return ""
	}
	return l.path
}

// Release unlocks and closes the lock file.
func (l *FileLock) Release() error {
	if l == nil || l.file == nil {
		return nil
	}
	uErr := unlockFile(l.file)
	cErr := l.file.Close()
	l.file = nil
	if uErr != nil {
		return uErr
	}
	return cErr
}

// IsLocked reports whether <stateDir>/rihha.lock is currently held by another process.
func IsLocked(stateDir string) (bool, int) {
	l, err := Acquire(stateDir)
	if err != nil {
		if errors.Is(err, ErrLocked) {
			return true, readPID(filepath.Join(stateDir, "rihha.lock"))
		}
		return false, 0
	}
	_ = l.Release()
	return false, 0
}

func readPID(path string) int {
	data, err := os.ReadFile(path)
	if err != nil {
		return 0
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil {
		return 0
	}
	return pid
}
