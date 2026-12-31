package service

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// Spec defines the parameters for installing or uninstalling the user-level background runner.
type Spec struct {
	ExePath    string
	ConfigPath string
	StateDir   string
	PathEnv    string
}

// ResolveSpec fills defaults for ExePath and PathEnv.
func ResolveSpec(cfgPath, stateDir string) (Spec, error) {
	exe, err := os.Executable()
	if err != nil {
		return Spec{}, fmt.Errorf("resolve current executable: %w", err)
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	absCfg, err := filepath.Abs(cfgPath)
	if err == nil {
		cfgPath = absCfg
	}
	if stateDir == "" {
		stateDir = filepath.Dir(cfgPath)
	}
	return Spec{
		ExePath:    exe,
		ConfigPath: cfgPath,
		StateDir:   stateDir,
		PathEnv:    os.Getenv("PATH"),
	}, nil
}

// RenderSystemdUnit generates a systemd --user unit file with pinned PATH.
func RenderSystemdUnit(spec Spec) string {
	pathVal := strings.ReplaceAll(spec.PathEnv, `"`, `\"`)
	return fmt.Sprintf(`[Unit]
Description=Rihha Dida365 x Pi Async Runner
After=network-online.target

[Service]
Type=simple
ExecStart="%s" run --config "%s"
Restart=on-failure
RestartSec=10
Environment="PATH=%s"

[Install]
WantedBy=default.target
`, spec.ExePath, spec.ConfigPath, pathVal)
}

const windowsTaskName = "RihhaRunner"

// RenderWindowsTaskXML renders the Scheduled Task definition:
// an S4U boot-trigger task running as the current user with a
// least-privilege token. It starts at boot without any logon,
// in Session 0 (no console window, so no VBS launcher needed).
func RenderWindowsTaskXML(spec Spec, account string) string {
	arguments := fmt.Sprintf(`run --config "%s"`, spec.ConfigPath)
	return fmt.Sprintf(`<?xml version="1.0" encoding="UTF-16"?>
<Task version="1.2" xmlns="http://schemas.microsoft.com/windows/2004/02/mit/task">
  <RegistrationInfo>
    <Description>Rihha Dida365 x Pi Async Runner (boot-time S4U task, no logon required)</Description>
    <URI>\%s</URI>
  </RegistrationInfo>
  <Principals>
    <Principal id="Author">
      <UserId>%s</UserId>
      <LogonType>S4U</LogonType>
      <RunLevel>LeastPrivilege</RunLevel>
    </Principal>
  </Principals>
  <Settings>
    <MultipleInstancesPolicy>IgnoreNew</MultipleInstancesPolicy>
    <DisallowStartIfOnBatteries>false</DisallowStartIfOnBatteries>
    <StopIfGoingOnBatteries>false</StopIfGoingOnBatteries>
    <Enabled>true</Enabled>
    <Hidden>false</Hidden>
    <ExecutionTimeLimit>PT0S</ExecutionTimeLimit>
    <StartWhenAvailable>true</StartWhenAvailable>
  </Settings>
  <Triggers>
    <BootTrigger>
      <Enabled>true</Enabled>
    </BootTrigger>
  </Triggers>
  <Actions Context="Author">
    <Exec>
      <Command>%s</Command>
      <Arguments>%s</Arguments>
    </Exec>
  </Actions>
</Task>
`, xmlEscape(windowsTaskName), xmlEscape(account), xmlEscape(spec.ExePath), xmlEscape(arguments))
}

// RenderLaunchdPlist generates a macOS LaunchAgent plist.
func RenderLaunchdPlist(spec Spec) string {
	logPath := filepath.Join(spec.StateDir, "service.log")
	return fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>Label</key>
  <string>com.rihha.runner</string>
  <key>ProgramArguments</key>
  <array>
    <string>%s</string>
    <string>run</string>
    <string>--config</string>
    <string>%s</string>
  </array>
  <key>EnvironmentVariables</key>
  <dict>
    <key>PATH</key>
    <string>%s</string>
  </dict>
  <key>RunAtLoad</key>
  <true/>
  <key>KeepAlive</key>
  <true/>
  <key>StandardOutPath</key>
  <string>%s</string>
  <key>StandardErrorPath</key>
  <string>%s</string>
</dict>
</plist>
`, xmlEscape(spec.ExePath), xmlEscape(spec.ConfigPath), xmlEscape(spec.PathEnv), xmlEscape(logPath), xmlEscape(logPath))
}

func xmlEscape(s string) string {
	r := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;")
	return r.Replace(s)
}

// Install registers and starts the background service for the current user.
func Install(spec Spec, out io.Writer) error {
	return installPlatform(spec, out)
}

// Uninstall stops and removes the background service for the current user.
func Uninstall(spec Spec, out io.Writer) error {
	return uninstallPlatform(spec, out)
}
