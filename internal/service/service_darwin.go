//go:build darwin

package service

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func plistPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, "Library", "LaunchAgents", "com.rihha.runner.plist"), nil
}

func installPlatform(spec Spec, out io.Writer) error {
	p, err := plistPath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return fmt.Errorf("create LaunchAgents dir: %w", err)
	}
	if err := os.WriteFile(p, []byte(RenderLaunchdPlist(spec)), 0o644); err != nil {
		return fmt.Errorf("write plist %q: %w", p, err)
	}
	_ = exec.Command("launchctl", "unload", p).Run()
	if b, err := exec.Command("launchctl", "load", "-w", p).CombinedOutput(); err != nil {
		return fmt.Errorf("launchctl load failed: %w (%s)", err, strings.TrimSpace(string(b)))
	}
	fmt.Fprintf(out, "Installed and loaded LaunchAgent: %s\n", p)
	return nil
}

func uninstallPlatform(spec Spec, out io.Writer) error {
	p, err := plistPath()
	if err != nil {
		return err
	}
	_ = exec.Command("launchctl", "unload", "-w", p).Run()
	if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("remove plist %q: %w", p, err)
	}
	fmt.Fprintf(out, "Removed LaunchAgent: %s\n", p)
	return nil
}
