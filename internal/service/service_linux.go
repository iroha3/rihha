//go:build linux

package service

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func unitPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".config", "systemd", "user", "rihha.service"), nil
}

func installPlatform(spec Spec, out io.Writer) error {
	p, err := unitPath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return fmt.Errorf("create systemd user dir: %w", err)
	}
	content := RenderSystemdUnit(spec)
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		return fmt.Errorf("write unit file %q: %w", p, err)
	}
	fmt.Fprintf(out, "Wrote systemd user unit: %s\n", p)

	for _, args := range [][]string{
		{"--user", "daemon-reload"},
		{"--user", "enable", "--now", "rihha.service"},
	} {
		cmd := exec.Command("systemctl", args...)
		if b, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("systemctl %s failed: %w (%s)", strings.Join(args, " "), err, strings.TrimSpace(string(b)))
		}
	}

	user := os.Getenv("USER")
	if user == "" {
		user = "$USER"
	}
	fmt.Fprintln(out, "Enabled and started rihha.service (systemd --user).")
	fmt.Fprintln(out, "Tip for headless Linux / Raspberry Pi (keep running after SSH logout):")
	fmt.Fprintf(out, "  sudo loginctl enable-linger %s\n", user)
	fmt.Fprintln(out, "View logs with:")
	fmt.Fprintln(out, "  journalctl --user -u rihha.service -f")
	return nil
}

func uninstallPlatform(spec Spec, out io.Writer) error {
	p, err := unitPath()
	if err != nil {
		return err
	}
	_ = exec.Command("systemctl", "--user", "disable", "--now", "rihha.service").Run()
	if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("remove unit file %q: %w", p, err)
	}
	_ = exec.Command("systemctl", "--user", "daemon-reload").Run()
	fmt.Fprintf(out, "Removed systemd user unit: %s\n", p)
	return nil
}
