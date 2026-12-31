package update

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// Options configures a self-update check or execution.
type Options struct {
	Repo           string
	CurrentVersion string
	CheckOnly      bool
	WebBaseURL     string // optional override for tests (default https://github.com)
	HTTPClient     *http.Client
	ExePath        string // optional override for tests
	GOOS           string // optional override for tests
	GOARCH         string // optional override for tests
	Out            io.Writer
}

// StagedUpdate describes a downloaded, checksum-verified binary waiting to be installed.
type StagedUpdate struct {
	LatestVersion   string
	PreviousVersion string
	AssetName       string
	SHA256          string
	TempPath        string
	ExePath         string
	GOOS            string
	GOARCH          string
}

// CleanupOldBinary removes a leftover <exe>.old file from a previous Windows self-update.
func CleanupOldBinary() {
	if runtime.GOOS != "windows" {
		return
	}
	exe, err := os.Executable()
	if err != nil {
		return
	}
	_ = os.Remove(exe + ".old")
}

// AssetName returns the expected GitHub Release binary name for the given target.
func AssetName(goos, goarch string) string {
	name := fmt.Sprintf("rihha-%s-%s", goos, goarch)
	if goos == "windows" {
		name += ".exe"
	}
	return name
}

// Check fetches the latest release tag from the public releases/latest redirect
// (not the rate-limited GitHub REST API) and reports whether an update is available.
func Check(ctx context.Context, opts Options) (latest string, available bool, err error) {
	repo := strings.TrimSpace(opts.Repo)
	if repo == "" {
		return "", false, fmt.Errorf("repository is required (pass --repo <owner/repo> or build with version.DefaultRepo)")
	}
	client := opts.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: 60 * time.Second}
	}
	latest, err = fetchLatestTag(ctx, client, effectiveWebBase(opts.WebBaseURL), repo)
	if err != nil {
		return "", false, err
	}
	return latest, IsUpdateAvailable(opts.CurrentVersion, latest), nil
}

// IsUpdateAvailable reports whether latest is newer than current.
func IsUpdateAvailable(current, latest string) bool {
	cur := normalizeVersion(current)
	lat := normalizeVersion(latest)
	if lat == "" {
		return false
	}
	if cur == "" || cur == "dev" {
		return true
	}
	if cur == lat {
		return false
	}
	if cmp, ok := compareVersions(lat, cur); ok {
		return cmp > 0
	}
	return lat != cur
}

// Run checks for a newer GitHub Release and optionally downloads, verifies, and replaces the current binary.
func Run(ctx context.Context, opts Options) error {
	if opts.Out == nil {
		opts.Out = os.Stdout
	}
	if strings.TrimSpace(opts.Repo) == "" {
		return fmt.Errorf("repository is required (pass --repo <owner/repo> or build with version.DefaultRepo)")
	}

	latest, available, err := Check(ctx, opts)
	if err != nil {
		return err
	}

	fmt.Fprintf(opts.Out, "Current version: %s\n", opts.CurrentVersion)
	fmt.Fprintf(opts.Out, "Latest release:  %s\n", latest)

	if !available {
		fmt.Fprintln(opts.Out, "Already up to date.")
		return nil
	}
	if opts.CheckOnly {
		fmt.Fprintln(opts.Out, "Update available. Run `rihha update` without --check to install.")
		return nil
	}

	goos, goarch := effectiveTarget(opts)
	fmt.Fprintf(opts.Out, "Downloading %s...\n", AssetName(goos, goarch))
	staged, err := Download(ctx, opts, latest)
	if err != nil {
		return err
	}
	fmt.Fprintf(opts.Out, "SHA-256 verified: %s\n", staged.SHA256)

	if err := Install(staged.ExePath, staged.TempPath, staged.GOOS); err != nil {
		_ = os.Remove(staged.TempPath)
		return err
	}
	fmt.Fprintf(opts.Out, "Updated %s to %s.\n", staged.ExePath, latest)
	return nil
}

// Download downloads the latest binary for the current platform to <exe>.new and
// verifies its SHA-256 checksum without replacing the current executable yet.
func Download(ctx context.Context, opts Options, latest string) (StagedUpdate, error) {
	repo := strings.TrimSpace(opts.Repo)
	if repo == "" {
		return StagedUpdate{}, fmt.Errorf("repository is required (pass --repo <owner/repo> or build with version.DefaultRepo)")
	}
	client := opts.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: 60 * time.Second}
	}
	goos, goarch := effectiveTarget(opts)

	exePath := opts.ExePath
	var err error
	exePath, err = resolveExePath(exePath)
	if err != nil {
		return StagedUpdate{}, err
	}

	asset := AssetName(goos, goarch)
	webBase := effectiveWebBase(opts.WebBaseURL)
	releaseBase := strings.TrimRight(webBase, "/") + "/" + strings.Trim(repo, "/") + "/releases/download/" + url.PathEscape(latest)

	expectedHash, err := fetchExpectedChecksumURL(ctx, client, releaseBase, asset)
	if err != nil {
		return StagedUpdate{}, err
	}

	tmpPath := exePath + ".new"
	actualHash, err := downloadAndHash(ctx, client, releaseBase+"/"+url.PathEscape(asset), tmpPath)
	if err != nil {
		_ = os.Remove(tmpPath)
		return StagedUpdate{}, err
	}
	if !strings.EqualFold(actualHash, expectedHash) {
		_ = os.Remove(tmpPath)
		return StagedUpdate{}, fmt.Errorf("SHA-256 mismatch for %s: expected %s, got %s", asset, expectedHash, actualHash)
	}

	return StagedUpdate{
		LatestVersion:   latest,
		PreviousVersion: opts.CurrentVersion,
		AssetName:       asset,
		SHA256:          actualHash,
		TempPath:        tmpPath,
		ExePath:         exePath,
		GOOS:            goos,
		GOARCH:          goarch,
	}, nil
}

// Install replaces exePath with the downloaded and verified temp binary.
func Install(exePath, tempPath, goos string) error {
	return replaceBinary(exePath, tempPath, goos)
}

func effectiveWebBase(raw string) string {
	base := strings.TrimRight(strings.TrimSpace(raw), "/")
	if base == "" {
		return "https://github.com"
	}
	return base
}

func effectiveTarget(opts Options) (goos, goarch string) {
	goos, goarch = opts.GOOS, opts.GOARCH
	if goos == "" {
		goos = runtime.GOOS
	}
	if goarch == "" {
		goarch = runtime.GOARCH
	}
	return goos, goarch
}

func resolveExePath(exePath string) (string, error) {
	if exePath == "" {
		var err error
		exePath, err = os.Executable()
		if err != nil {
			return "", fmt.Errorf("resolve executable path: %w", err)
		}
	}
	if resolved, err := filepath.EvalSymlinks(exePath); err == nil {
		exePath = resolved
	}
	return exePath, nil
}

// fetchLatestTag resolves the tag name from https://github.com/<owner>/<repo>/releases/latest
// without calling api.github.com (which has a much tighter unauthenticated rate limit).
func fetchLatestTag(ctx context.Context, client *http.Client, webBase, repo string) (string, error) {
	endpoint := webBase + "/" + strings.Trim(repo, "/") + "/releases/latest"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "rihha-updater")

	noRedirect := *client
	noRedirect.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		return http.ErrUseLastResponse
	}
	resp, err := noRedirect.Do(req)
	if err != nil {
		return "", fmt.Errorf("fetch latest release: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 300 || resp.StatusCode >= 400 {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return "", fmt.Errorf("github releases latest returned status %d (expected redirect)", resp.StatusCode)
	}
	loc := strings.TrimSpace(resp.Header.Get("Location"))
	if loc == "" {
		return "", fmt.Errorf("github releases latest returned status %d without Location header", resp.StatusCode)
	}
	u, err := url.Parse(loc)
	if err != nil {
		return "", fmt.Errorf("parse release redirect %q: %w", loc, err)
	}
	const marker = "/releases/tag/"
	idx := strings.LastIndex(u.Path, marker)
	if idx < 0 {
		return "", fmt.Errorf("cannot parse release tag from redirect %q", loc)
	}
	rawTag := strings.Trim(u.Path[idx+len(marker):], "/")
	tag, err := url.PathUnescape(rawTag)
	if err != nil {
		return "", fmt.Errorf("decode release tag %q: %w", rawTag, err)
	}
	tag = strings.TrimSpace(tag)
	if tag == "" {
		return "", fmt.Errorf("empty release tag in redirect %q", loc)
	}
	return tag, nil
}

func fetchExpectedChecksumURL(ctx context.Context, client *http.Client, releaseBase, assetName string) (string, error) {
	var lastErr error
	for _, name := range []string{"checksums.txt", "SHA256SUMS"} {
		hash, err := fetchChecksumFile(ctx, client, releaseBase+"/"+name, assetName)
		if err == nil {
			return hash, nil
		}
		lastErr = err
	}
	return "", lastErr
}

func fetchChecksumFile(ctx context.Context, client *http.Client, url, assetName string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "rihha-updater")
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("download checksums: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return "", fmt.Errorf("checksums file not found at %s", url)
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("download checksums returned status %d", resp.StatusCode)
	}
	return ParseChecksum(resp.Body, assetName)
}

// ParseChecksum extracts the SHA-256 hex digest for assetName from standard sha256sum output.
func ParseChecksum(r io.Reader, assetName string) (string, error) {
	scanner := bufio.NewScanner(r)
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) < 2 {
			continue
		}
		name := strings.TrimPrefix(fields[1], "*")
		name = filepath.Base(name)
		if name == assetName {
			return strings.ToLower(fields[0]), nil
		}
	}
	if err := scanner.Err(); err != nil {
		return "", err
	}
	return "", fmt.Errorf("checksum for %q not found in checksums file", assetName)
}

func downloadAndHash(ctx context.Context, client *http.Client, url, dstPath string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "rihha-updater")
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("download binary: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("download binary returned status %d", resp.StatusCode)
	}

	f, err := os.OpenFile(dstPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return "", fmt.Errorf("create temp binary %q: %w", dstPath, err)
	}
	hasher := sha256.New()
	if _, err := io.Copy(io.MultiWriter(f, hasher), resp.Body); err != nil {
		_ = f.Close()
		return "", fmt.Errorf("write temp binary: %w", err)
	}
	if err := f.Close(); err != nil {
		return "", err
	}
	return hex.EncodeToString(hasher.Sum(nil)), nil
}

func replaceBinary(exePath, newPath, goos string) error {
	if goos == "windows" {
		oldPath := exePath + ".old"
		_ = os.Remove(oldPath)
		if err := os.Rename(exePath, oldPath); err != nil {
			return fmt.Errorf("move current binary to %q: %w", oldPath, err)
		}
		if err := os.Rename(newPath, exePath); err != nil {
			// Best-effort rollback.
			_ = os.Rename(oldPath, exePath)
			return fmt.Errorf("install new binary to %q: %w", exePath, err)
		}
		return nil
	}
	if err := os.Chmod(newPath, 0o755); err != nil {
		return fmt.Errorf("chmod new binary: %w", err)
	}
	if err := os.Rename(newPath, exePath); err != nil {
		return fmt.Errorf("replace binary %q: %w", exePath, err)
	}
	return nil
}

func normalizeVersion(v string) string {
	return strings.TrimPrefix(strings.TrimSpace(v), "v")
}

// compareVersions compares dotted numeric versions (leading "v" already stripped
// by callers). It returns -1, 0, or 1 and false if either version is not numeric.
func compareVersions(a, b string) (int, bool) {
	parse := func(v string) ([]int, bool) {
		v = normalizeVersion(v)
		if v == "" {
			return nil, false
		}
		if i := strings.IndexAny(v, "-+"); i >= 0 {
			v = v[:i]
		}
		parts := strings.Split(v, ".")
		out := make([]int, 0, len(parts))
		for _, p := range parts {
			n, err := strconv.Atoi(p)
			if err != nil || n < 0 {
				return nil, false
			}
			out = append(out, n)
		}
		return out, len(out) > 0
	}
	av, okA := parse(a)
	bv, okB := parse(b)
	if !okA || !okB {
		return 0, false
	}
	n := len(av)
	if len(bv) > n {
		n = len(bv)
	}
	for i := 0; i < n; i++ {
		x, y := 0, 0
		if i < len(av) {
			x = av[i]
		}
		if i < len(bv) {
			y = bv[i]
		}
		if x < y {
			return -1, true
		}
		if x > y {
			return 1, true
		}
	}
	return 0, true
}
