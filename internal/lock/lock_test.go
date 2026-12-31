package lock

import (
	"errors"
	"testing"
)

func TestFileLockAcquireAndRelease(t *testing.T) {
	dir := t.TempDir()

	l1, err := Acquire(dir)
	if err != nil {
		t.Fatalf("first Acquire failed: %v", err)
	}
	defer l1.Release()

	// Second acquisition on the same stateDir must fail with ErrLocked.
	l2, err := Acquire(dir)
	if !errors.Is(err, ErrLocked) {
		if l2 != nil {
			_ = l2.Release()
		}
		t.Fatalf("expected ErrLocked on second Acquire, got err=%v", err)
	}

	if err := l1.Release(); err != nil {
		t.Fatalf("Release failed: %v", err)
	}

	// After release, acquisition succeeds again.
	l3, err := Acquire(dir)
	if err != nil {
		t.Fatalf("Acquire after Release failed: %v", err)
	}
	if err := l3.Release(); err != nil {
		t.Fatalf("second Release failed: %v", err)
	}
}
