package update

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"math/rand"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

// AutoOptions configures the background auto-update loop started by `rihha run`.
type AutoOptions struct {
	Repo           string
	CurrentVersion string
	StateDir       string
	ExePath        string
	GOOS           string
	GOARCH         string
	WebBaseURL     string
	HTTPClient     *http.Client
	Out            io.Writer
	Interval       time.Duration
	InitialDelay   time.Duration
	NotifyCard     bool

	// PauseAndWait pauses new task claims, waits until active runs are idle,
	// and returns a release callback used to resume if applying the update fails.
	PauseAndWait func(context.Context) (release func(), ok bool)
	// Restart replaces/re-launches the process with the newly installed binary.
	Restart func() error
}

// RunAuto periodically checks the public GitHub releases/latest redirect for a
// newer version, downloads and verifies it, waits for the worker to become idle,
// installs it, and asks the caller to restart into the new binary.
func RunAuto(ctx context.Context, opts AutoOptions) error {
	if opts.Out == nil {
		opts.Out = io.Discard
	}
	logger := log.New(opts.Out, "[rihha] ", log.LstdFlags)
	if normalizeVersion(opts.CurrentVersion) == "dev" {
		logger.Printf("auto-update: skipped for dev build")
		return nil
	}
	if strings.TrimSpace(opts.Repo) == "" {
		return errors.New("auto-update: repository is required")
	}
	if opts.Interval <= 0 {
		opts.Interval = 24 * time.Hour
	}
	if opts.InitialDelay > 0 {
		if !sleepContext(ctx, opts.InitialDelay) {
			return ctx.Err()
		}
	}

	for {
		stop, err := autoCycle(ctx, opts, logger)
		if err != nil && ctx.Err() == nil {
			logger.Printf("auto-update: %v", err)
		}
		if stop {
			return nil
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if !sleepContext(ctx, jitterInterval(opts.Interval)) {
			return ctx.Err()
		}
	}
}

func autoCycle(ctx context.Context, opts AutoOptions, logger *log.Logger) (bool, error) {
	baseOpts := Options{
		Repo:           opts.Repo,
		CurrentVersion: opts.CurrentVersion,
		WebBaseURL:     opts.WebBaseURL,
		HTTPClient:     opts.HTTPClient,
	}
	latest, available, err := Check(ctx, baseOpts)
	if err != nil {
		return false, fmt.Errorf("check failed: %w", err)
	}
	if !available {
		return false, nil
	}

	logger.Printf("auto-update: %s available (current %s), downloading...", latest, opts.CurrentVersion)
	dlOpts := baseOpts
	dlOpts.ExePath = opts.ExePath
	dlOpts.GOOS = opts.GOOS
	dlOpts.GOARCH = opts.GOARCH
	staged, err := Download(ctx, dlOpts, latest)
	if err != nil {
		return false, fmt.Errorf("download %s failed: %w", latest, err)
	}
	logger.Printf("auto-update: SHA-256 verified: %s", staged.SHA256)

	resume := func() {}
	if opts.PauseAndWait != nil {
		release, ok := opts.PauseAndWait(ctx)
		if !ok {
			_ = os.Remove(staged.TempPath)
			if ctx.Err() != nil {
				return false, ctx.Err()
			}
			return false, errors.New("pause worker failed")
		}
		if release != nil {
			resume = release
		}
	}

	wroteNotice := false
	if opts.NotifyCard && strings.TrimSpace(opts.StateDir) != "" {
		releaseURL := strings.TrimRight(effectiveWebBase(opts.WebBaseURL), "/") + "/" + strings.Trim(opts.Repo, "/") + "/releases/tag/" + url.PathEscape(latest)
		notice := PendingNotice{
			Version:         latest,
			PreviousVersion: opts.CurrentVersion,
			ReleaseURL:      releaseURL,
		}
		if err := WritePendingNotice(opts.StateDir, notice); err != nil {
			logger.Printf("auto-update: warning: write update notice failed: %v", err)
		} else {
			wroteNotice = true
		}
	}

	if err := Install(staged.ExePath, staged.TempPath, staged.GOOS); err != nil {
		_ = os.Remove(staged.TempPath)
		if wroteNotice {
			_ = ClearPendingNotice(opts.StateDir)
		}
		resume()
		return false, fmt.Errorf("install %s failed: %w", latest, err)
	}
	logger.Printf("auto-update: installed %s -> %s, restarting", opts.CurrentVersion, latest)

	if opts.Restart != nil {
		if err := opts.Restart(); err != nil {
			resume()
			return true, fmt.Errorf("restart after installing %s failed: %w", latest, err)
		}
	}
	return true, nil
}

func jitterInterval(d time.Duration) time.Duration {
	if d < time.Hour {
		return d
	}
	delta := int64(float64(d) * 0.1)
	if delta <= 0 {
		return d
	}
	return d + time.Duration(rand.Int63n(2*delta+1)-delta)
}

func sleepContext(ctx context.Context, d time.Duration) bool {
	if d <= 0 {
		return ctx.Err() == nil
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}
