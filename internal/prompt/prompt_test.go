package prompt

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"rihha/internal/config"
)

func TestRenderEmbeddedDualAccount(t *testing.T) {
	cfg := config.Default()
	cfg.DeviceName = "PC-Home"
	cfg.DeviceColumn = "PC"
	cfg.NeedMeColumn = "Review"
	cfg.BacklogColumn = "Ideas"
	cfg.DoneColumn = "Finished"
	cfg.BotName = "MyBot"
	cfg.BotUsername = "bot@example.com"
	cfg.BotUserID = 111
	cfg.HumanName = "Alice"
	cfg.HumanUsername = "alice@example.com"
	cfg.HumanUserID = 222
	cfg.WorkCWD = "/tmp/work"
	cfg.ProjectsRoot = "/tmp/projects"

	out, err := Render(cfg)
	if err != nil {
		t.Fatalf("Render failed: %v", err)
	}
	for _, want := range []string{
		"MyBot",
		"bot@example.com",
		"Alice",
		"alice@example.com",
		"Review",
		"1024",
		"来源卡片",
		"task unassign",
		"task assign --project <projectId> --task <taskId> --assignee alice@example.com",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("expected rendered prompt to contain %q", want)
		}
	}
	if strings.Contains(out, "单账号模式") {
		t.Fatalf("dual account prompt should not contain single-account note")
	}
}

func TestRenderEmbeddedSingleAccount(t *testing.T) {
	cfg := config.Default()
	cfg.BotName = "Rihha"
	cfg.BotUsername = ""
	cfg.HumanUsername = ""

	out, err := Render(cfg)
	if err != nil {
		t.Fatalf("Render failed: %v", err)
	}
	if !strings.Contains(out, "[Rihha]") {
		t.Fatalf("expected single-account prefix guidance in rendered prompt")
	}
	if strings.Contains(out, "task assign --project") {
		t.Fatalf("single-account prompt should omit cross-user task assign command")
	}
}

func TestRenderToFileAndCustomOverride(t *testing.T) {
	dir := t.TempDir()
	customPath := filepath.Join(dir, "custom.tmpl.md")
	if err := os.WriteFile(customPath, []byte("Hello {{.HumanName}} from {{.DeviceColumn}}"), 0o644); err != nil {
		t.Fatalf("write custom: %v", err)
	}

	cfg := config.Default()
	cfg.StateDir = dir
	cfg.DeviceColumn = "NAS"
	cfg.HumanName = "Bob"
	cfg.ProtocolPromptPath = customPath

	p, err := RenderToFile(cfg)
	if err != nil {
		t.Fatalf("RenderToFile failed: %v", err)
	}
	got, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("read rendered file: %v", err)
	}
	if string(got) != "Hello Bob from NAS" {
		t.Fatalf("unexpected rendered content: %q", string(got))
	}
}
