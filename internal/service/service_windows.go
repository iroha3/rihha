//go:build windows

package service

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

var (
	modadvapi32             = syscall.NewLazyDLL("advapi32.dll")
	procOpenProcessToken    = modadvapi32.NewProc("OpenProcessToken")
	procGetTokenInformation = modadvapi32.NewProc("GetTokenInformation")
	modshell32              = syscall.NewLazyDLL("shell32.dll")
	procShellExecuteW       = modshell32.NewProc("ShellExecuteW")
)

const (
	tokenQuery     = 0x0008
	tokenElevation = 20
)

func isElevated() bool {
	var token syscall.Handle
	current, err := syscall.GetCurrentProcess()
	if err != nil {
		return false
	}
	r1, _, _ := procOpenProcessToken.Call(uintptr(current), tokenQuery, uintptr(unsafe.Pointer(&token)))
	if r1 == 0 {
		return false
	}
	defer syscall.CloseHandle(token)
	var level, retLen uint32
	r1, _, _ = procGetTokenInformation.Call(uintptr(token), tokenElevation,
		uintptr(unsafe.Pointer(&level)), unsafe.Sizeof(level), uintptr(unsafe.Pointer(&retLen)))
	return r1 != 0 && level != 0
}

// relaunchElevated re-runs the current executable via the "runas" verb,
// which triggers the standard UAC consent dialog.
func relaunchElevated(exe string, args []string) error {
	quoted := make([]string, len(args))
	for i, a := range args {
		if strings.ContainsAny(a, " \t") {
			quoted[i] = `"` + a + `"`
		} else {
			quoted[i] = a
		}
	}
	verb, err := syscall.UTF16PtrFromString("runas")
	if err != nil {
		return err
	}
	file, err := syscall.UTF16PtrFromString(exe)
	if err != nil {
		return err
	}
	params, err := syscall.UTF16PtrFromString(strings.Join(quoted, " "))
	if err != nil {
		return err
	}
	r1, _, _ := procShellExecuteW.Call(0,
		uintptr(unsafe.Pointer(verb)),
		uintptr(unsafe.Pointer(file)),
		uintptr(unsafe.Pointer(params)),
		0, 1)
	if r1 <= 32 {
		return fmt.Errorf("shell runas failed (code %d)", r1)
	}
	return nil
}

func installPlatform(spec Spec, out io.Writer) error {
	if !isElevated() {
		exe, err := os.Executable()
		if err != nil {
			return fmt.Errorf("resolve executable: %w", err)
		}
		if err := relaunchElevated(exe, os.Args[1:]); err != nil {
			return fmt.Errorf("installing an S4U boot task requires admin; relaunch failed: %w", err)
		}
		fmt.Fprintln(out, "UAC consent requested; the install continues in an elevated console.")
		return nil
	}

	account, err := user.Current()
	if err != nil {
		return fmt.Errorf("resolve current user: %w", err)
	}

	taskXML := RenderWindowsTaskXML(spec, account.Username)
	xmlPath := filepath.Join(spec.StateDir, "rihha-task.xml")
	if err := os.MkdirAll(spec.StateDir, 0o755); err != nil {
		return fmt.Errorf("create state dir: %w", err)
	}
	if err := os.WriteFile(xmlPath, []byte(taskXML), 0o644); err != nil {
		return fmt.Errorf("write task definition %q: %w", xmlPath, err)
	}

	cmd := exec.Command("schtasks",
		"/Create",
		"/TN", windowsTaskName,
		"/XML", xmlPath,
		"/F",
	)
	if b, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("schtasks /Create failed: %w (%s)", err, strings.TrimSpace(string(b)))
	}

	fmt.Fprintf(out, "Registered Windows boot Scheduled Task %q (S4U, runs at boot without logon).\n", windowsTaskName)
	fmt.Fprintf(out, "Account: %s (least-privilege token, no elevation)\n", account.Username)
	fmt.Fprintf(out, "Task definition: %s\n", xmlPath)
	fmt.Fprintf(out, "Service log: %s\n", filepath.Join(spec.StateDir, "service.log"))
	fmt.Fprintf(out, "To start immediately without rebooting:\n  schtasks /Run /TN %s\n", windowsTaskName)
	return nil
}

func uninstallPlatform(spec Spec, out io.Writer) error {
	_ = exec.Command("schtasks", "/End", "/TN", windowsTaskName).Run()
	cmd := exec.Command("schtasks", "/Delete", "/TN", windowsTaskName, "/F")
	if b, err := cmd.CombinedOutput(); err != nil {
		msg := strings.TrimSpace(string(b))
		if !strings.Contains(strings.ToLower(msg), "cannot find") {
			return fmt.Errorf("schtasks /Delete failed: %w (%s)", err, msg)
		}
	}
	// Clean up the generated task definition XML.
	xmlPath := filepath.Join(spec.StateDir, "rihha-task.xml")
	if err := os.Remove(xmlPath); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("remove %q: %w", xmlPath, err)
	}
	fmt.Fprintf(out, "Removed Windows Scheduled Task %q.\n", windowsTaskName)
	return nil
}
