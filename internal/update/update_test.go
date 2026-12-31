package update

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestUpdateDownloadVerifyAndReplace(t *testing.T) {
	newPayload := []byte("fake-rihha-v2-binary-bytes")
	sum := sha256.Sum256(newPayload)
	sumHex := hex.EncodeToString(sum[:])
	asset := AssetName("windows", "amd64")

	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/example/rihha/releases/latest":
			w.Header().Set("Location", srv.URL+"/example/rihha/releases/tag/v2.0.0")
			w.WriteHeader(http.StatusFound)
		case "/example/rihha/releases/download/v2.0.0/" + asset:
			_, _ = w.Write(newPayload)
		case "/example/rihha/releases/download/v2.0.0/checksums.txt":
			fmt.Fprintf(w, "%s  %s\n", sumHex, asset)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	dir := t.TempDir()
	exePath := filepath.Join(dir, "rihha.exe")
	if err := os.WriteFile(exePath, []byte("old-binary"), 0o755); err != nil {
		t.Fatalf("write old binary: %v", err)
	}

	var out bytes.Buffer
	err := Run(context.Background(), Options{
		Repo:           "example/rihha",
		CurrentVersion: "v1.0.0",
		WebBaseURL:     srv.URL,
		HTTPClient:     srv.Client(),
		ExePath:        exePath,
		GOOS:           "windows",
		GOARCH:         "amd64",
		Out:            &out,
	})
	if err != nil {
		t.Fatalf("update Run failed: %v", err)
	}

	got, err := os.ReadFile(exePath)
	if err != nil {
		t.Fatalf("read replaced binary: %v", err)
	}
	if !bytes.Equal(got, newPayload) {
		t.Fatalf("expected replaced payload, got %q", string(got))
	}
	if _, err := os.Stat(exePath + ".old"); err != nil {
		t.Fatalf("expected Windows .old backup file to exist: %v", err)
	}
}

func TestUpdateRejectsChecksumMismatch(t *testing.T) {
	asset := AssetName("linux", "arm64")
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/example/rihha/releases/latest":
			w.Header().Set("Location", "/example/rihha/releases/tag/v2.0.0")
			w.WriteHeader(http.StatusFound)
		case "/example/rihha/releases/download/v2.0.0/" + asset:
			_, _ = w.Write([]byte("tampered"))
		case "/example/rihha/releases/download/v2.0.0/checksums.txt":
			fmt.Fprintf(w, "%s  %s\n", strings.Repeat("0", 64), asset)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	dir := t.TempDir()
	exePath := filepath.Join(dir, "rihha")
	_ = os.WriteFile(exePath, []byte("original"), 0o755)

	err := Run(context.Background(), Options{
		Repo:           "example/rihha",
		CurrentVersion: "v1.0.0",
		WebBaseURL:     srv.URL,
		HTTPClient:     srv.Client(),
		ExePath:        exePath,
		GOOS:           "linux",
		GOARCH:         "arm64",
		Out:            &bytes.Buffer{},
	})
	if err == nil || !strings.Contains(err.Error(), "SHA-256 mismatch") {
		t.Fatalf("expected SHA-256 mismatch error, got %v", err)
	}
	got, _ := os.ReadFile(exePath)
	if string(got) != "original" {
		t.Fatalf("original binary must remain untouched on checksum failure")
	}
}

func TestIsUpdateAvailableSemver(t *testing.T) {
	cases := []struct {
		current string
		latest  string
		want    bool
	}{
		{"v0.1.0", "v0.2.0", true},
		{"v0.2.0", "v0.2.0", false},
		{"v0.3.0", "v0.2.9", false},
		{"0.1.0", "v0.1.1", true},
		{"dev", "v0.1.0", true},
		{"", "v0.1.0", true},
	}
	for _, tc := range cases {
		if got := IsUpdateAvailable(tc.current, tc.latest); got != tc.want {
			t.Fatalf("IsUpdateAvailable(%q, %q) = %v, want %v", tc.current, tc.latest, got, tc.want)
		}
	}
}

func TestRunAutoInstallsAndWritesNotice(t *testing.T) {
	newPayload := []byte("fake-auto-update-binary")
	sum := sha256.Sum256(newPayload)
	sumHex := hex.EncodeToString(sum[:])
	asset := AssetName("linux", "amd64")

	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/example/rihha/releases/latest":
			w.Header().Set("Location", srv.URL+"/example/rihha/releases/tag/v2.0.0")
			w.WriteHeader(http.StatusFound)
		case "/example/rihha/releases/download/v2.0.0/" + asset:
			_, _ = w.Write(newPayload)
		case "/example/rihha/releases/download/v2.0.0/checksums.txt":
			fmt.Fprintf(w, "%s  %s\n", sumHex, asset)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	dir := t.TempDir()
	stateDir := filepath.Join(dir, "state")
	exePath := filepath.Join(dir, "rihha")
	if err := os.WriteFile(exePath, []byte("old"), 0o755); err != nil {
		t.Fatalf("write old binary: %v", err)
	}

	restarted := false
	resumed := false
	err := RunAuto(context.Background(), AutoOptions{
		Repo:           "example/rihha",
		CurrentVersion: "v1.0.0",
		StateDir:       stateDir,
		ExePath:        exePath,
		GOOS:           "linux",
		GOARCH:         "amd64",
		WebBaseURL:     srv.URL,
		HTTPClient:     srv.Client(),
		Out:            &bytes.Buffer{},
		Interval:       time.Hour,
		NotifyCard:     true,
		PauseAndWait: func(context.Context) (func(), bool) {
			return func() { resumed = true }, true
		},
		Restart: func() error {
			restarted = true
			return nil
		},
	})
	if err != nil {
		t.Fatalf("RunAuto failed: %v", err)
	}
	if !restarted {
		t.Fatalf("expected Restart to be called")
	}
	if resumed {
		t.Fatalf("expected Resume not to be called after successful install")
	}
	got, err := os.ReadFile(exePath)
	if err != nil {
		t.Fatalf("read replaced binary: %v", err)
	}
	if !bytes.Equal(got, newPayload) {
		t.Fatalf("binary was not replaced: %q", string(got))
	}
	notice, err := ReadPendingNotice(stateDir)
	if err != nil || notice == nil {
		t.Fatalf("expected pending notice, got %v, err=%v", notice, err)
	}
	if notice.Version != "v2.0.0" || notice.PreviousVersion != "v1.0.0" {
		t.Fatalf("unexpected notice: %+v", notice)
	}
	if !strings.Contains(notice.ReleaseURL, "/example/rihha/releases/tag/v2.0.0") {
		t.Fatalf("unexpected release URL: %q", notice.ReleaseURL)
	}
}
