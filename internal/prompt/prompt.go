package prompt

import (
	"bytes"
	_ "embed"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"text/template"

	"rihha/internal/config"
)

//go:embed board-protocol.tmpl.md
var defaultProtocolTemplate string

// TemplateData holds the runtime values injected into the protocol prompt template.
type TemplateData struct {
	BotName       string
	BotUsername   string
	BotUserID     int64
	HumanName     string
	HumanUsername string
	HumanUserID   int64
	DualAccount   bool
	DeviceName    string
	DeviceColumn  string
	BacklogColumn string
	NeedMeColumn  string
	DoneColumn    string
	WorkCWD       string
	ProjectsRoot  string
}

// DataFromConfig builds TemplateData from a normalized Config.
func DataFromConfig(cfg config.Config) TemplateData {
	return TemplateData{
		BotName:       cfg.BotName,
		BotUsername:   cfg.BotUsername,
		BotUserID:     cfg.BotUserID,
		HumanName:     cfg.HumanName,
		HumanUsername: cfg.HumanUsername,
		HumanUserID:   cfg.HumanUserID,
		DualAccount:   cfg.DualAccountMode(),
		DeviceName:    cfg.DeviceName,
		DeviceColumn:  cfg.DeviceColumn,
		BacklogColumn: cfg.BacklogColumn,
		NeedMeColumn:  cfg.NeedMeColumn,
		DoneColumn:    cfg.DoneColumn,
		WorkCWD:       cfg.WorkCWD,
		ProjectsRoot:  cfg.ProjectsRoot,
	}
}

// Render renders either the custom template at cfg.ProtocolPromptPath (if set)
// or the embedded default protocol template.
func Render(cfg config.Config) (string, error) {
	raw := defaultProtocolTemplate
	if strings.TrimSpace(cfg.ProtocolPromptPath) != "" {
		b, err := os.ReadFile(cfg.ProtocolPromptPath)
		if err != nil {
			return "", fmt.Errorf("read custom protocol prompt %q: %w", cfg.ProtocolPromptPath, err)
		}
		raw = string(b)
	}
	return RenderString(raw, DataFromConfig(cfg))
}

// RenderString parses and executes a Go text/template with the given data.
func RenderString(tmplText string, data TemplateData) (string, error) {
	t, err := template.New("protocol").Option("missingkey=zero").Parse(tmplText)
	if err != nil {
		return "", fmt.Errorf("parse protocol template: %w", err)
	}
	var buf bytes.Buffer
	if err := t.Execute(&buf, data); err != nil {
		return "", fmt.Errorf("execute protocol template: %w", err)
	}
	return buf.String(), nil
}

// RenderToFile renders the protocol prompt and writes it to <stateDir>/protocol.rendered.md,
// returning the written file path for passing to pi --append-system-prompt.
func RenderToFile(cfg config.Config) (string, error) {
	rendered, err := Render(cfg)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(cfg.StateDir, 0o755); err != nil {
		return "", fmt.Errorf("create state dir for protocol: %w", err)
	}
	outPath := filepath.Join(cfg.StateDir, "protocol.rendered.md")
	if err := os.WriteFile(outPath, []byte(rendered), 0o644); err != nil {
		return "", fmt.Errorf("write rendered protocol %q: %w", outPath, err)
	}
	return outPath, nil
}
