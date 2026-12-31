package service

import (
	"strings"
	"testing"
)

func TestRenderTemplates(t *testing.T) {
	spec := Spec{
		ExePath:    "/usr/local/bin/rihha",
		ConfigPath: "/home/pi/.rihha/config.json",
		StateDir:   "/home/pi/.rihha",
		PathEnv:    "/home/pi/.local/bin:/usr/bin",
	}

	unit := RenderSystemdUnit(spec)
	for _, want := range []string{
		`ExecStart="/usr/local/bin/rihha" run --config "/home/pi/.rihha/config.json"`,
		`Environment="PATH=/home/pi/.local/bin:/usr/bin"`,
		`WantedBy=default.target`,
	} {
		if !strings.Contains(unit, want) {
			t.Fatalf("systemd unit missing %q:\n%s", want, unit)
		}
	}

	plist := RenderLaunchdPlist(spec)
	if !strings.Contains(plist, "<string>com.rihha.runner</string>") {
		t.Fatalf("plist missing label:\n%s", plist)
	}

	winSpec := Spec{
		ExePath:    `C:\Users\Alice\bin\rihha.exe`,
		ConfigPath: `C:\Users\Alice\.rihha\config.json`,
		StateDir:   `C:\Users\Alice\.rihha`,
	}
	taskXML := RenderWindowsTaskXML(winSpec, `DESKTOP-X\Alice`)
	for _, want := range []string{
		`<LogonType>S4U</LogonType>`,
		`<RunLevel>LeastPrivilege</RunLevel>`,
		`<BootTrigger>`,
		`<DisallowStartIfOnBatteries>false</DisallowStartIfOnBatteries>`,
		`<ExecutionTimeLimit>PT0S</ExecutionTimeLimit>`,
		`<UserId>DESKTOP-X\Alice</UserId>`,
		`<Command>C:\Users\Alice\bin\rihha.exe</Command>`,
		`run --config &quot;C:\Users\Alice\.rihha\config.json&quot;`,
	} {
		if !strings.Contains(taskXML, want) {
			t.Fatalf("task XML missing %q:\n%s", want, taskXML)
		}
	}
	if strings.Contains(taskXML, "wscript") || strings.Contains(taskXML, ".vbs") {
		t.Fatalf("task XML must not reference wscript/vbs:\n%s", taskXML)
	}
}
