package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// Config holds the single-machine configuration for the rihha runner.
type Config struct {
	DeviceName         string   `json:"device_name"`
	DeviceColumn       string   `json:"device_column"`
	BacklogColumn      string   `json:"backlog_column,omitempty"`
	NeedMeColumn       string   `json:"need_me_column"`
	DoneColumn         string   `json:"done_column,omitempty"`
	ProjectsRoot       string   `json:"projects_root,omitempty"`
	WorkCWD            string   `json:"work_cwd"`
	ShadowCWD          string   `json:"shadow_cwd,omitempty"` // legacy alias for work_cwd
	ProtocolPromptPath string   `json:"protocol_prompt_path,omitempty"`
	StateDir           string   `json:"state_dir"`
	LogFile            string   `json:"log_file"`
	SessionDir         string   `json:"session_dir,omitempty"`
	ProjectIDs         []string `json:"project_ids,omitempty"`

	DidaBin string `json:"dida_bin"`
	PiBin   string `json:"pi_bin"`

	// Collaborator identity settings. Leave bot_username empty (or equal to
	// human_username) to run in single-account mode without cross-user assignment.
	BotName       string `json:"bot_name,omitempty"`
	BotUsername   string `json:"bot_username,omitempty"`
	BotUserID     int64  `json:"bot_user_id,omitempty"`
	HumanName     string `json:"human_name,omitempty"`
	HumanUsername string `json:"human_username,omitempty"`
	HumanUserID   int64  `json:"human_user_id,omitempty"`

	PollIntervalSeconds int  `json:"poll_interval_seconds"`
	RunTimeoutMinutes   int  `json:"run_timeout_minutes"`
	MaxParallelRuns     int  `json:"max_parallel_runs"`
	LogRetentionDays    int  `json:"log_retention_days"`
	LogMaxFiles         int  `json:"log_max_files"`
	PiNoExtensions      bool `json:"pi_no_extensions"`
	PiNoSkills          bool `json:"pi_no_skills"`
	PiApprove           bool `json:"pi_approve"`

	AutoUpdate              bool `json:"auto_update"`
	AutoUpdateIntervalHours int  `json:"auto_update_interval_hours"`
	AutoUpdateNotifyCard    bool `json:"auto_update_notify_card"`
}

// DefaultConfigPath returns ~/.rihha/config.json.
func DefaultConfigPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".rihha", "config.json"), nil
}

// DefaultDeviceColumn returns a sensible default device column name for the current OS.
func DefaultDeviceColumn() string {
	switch runtime.GOOS {
	case "windows":
		return "PC"
	case "darwin":
		return "Mac"
	default:
		return "RPi"
	}
}

// Default returns a populated starter configuration for the current OS.
func Default() Config {
	home, _ := os.UserHomeDir()
	stateDir := filepath.Join(home, ".rihha")
	devCol := DefaultDeviceColumn()
	return Config{
		DeviceName:          devCol,
		DeviceColumn:        devCol,
		BacklogColumn:       "Backlog",
		NeedMeColumn:        "Need Me",
		DoneColumn:          "Done",
		ProjectsRoot:        "",
		WorkCWD:             filepath.Join(stateDir, "work"),
		ProtocolPromptPath:  "",
		StateDir:            stateDir,
		DidaBin:             "dida-cli",
		PiBin:               "pi",
		BotName:             "Rihha",
		HumanName:           "Human",
		PollIntervalSeconds: 45,
		RunTimeoutMinutes:   45,
		MaxParallelRuns:     1,
		LogRetentionDays:    14,
		LogMaxFiles:         200,
		PiNoExtensions:      false,
		PiNoSkills:          false,
		PiApprove:           true,

		AutoUpdate:              true,
		AutoUpdateIntervalHours: 24,
		AutoUpdateNotifyCard:    true,
	}
}

// Load reads and validates a JSON configuration file.
func Load(path string) (Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Config{}, fmt.Errorf("read config %q: %w", path, err)
	}
	cfg := Default()
	// Clear defaulted WorkCWD before unmarshaling so an explicit legacy shadow_cwd
	// in the file can take precedence when work_cwd is omitted.
	cfg.WorkCWD = ""
	if err := json.Unmarshal(data, &cfg); err != nil {
		return Config{}, fmt.Errorf("parse config %q: %w", path, err)
	}
	cfg.Normalize(filepath.Dir(path))
	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// Save writes cfg as formatted JSON to path, creating parent directories if needed.
func Save(path string, cfg Config) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create config dir: %w", err)
	}
	// Do not persist deprecated shadow_cwd alias when work_cwd is populated.
	if cfg.WorkCWD != "" {
		cfg.ShadowCWD = ""
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return fmt.Errorf("write config %q: %w", path, err)
	}
	return nil
}

// Normalize expands paths and applies safe defaults for omitted fields.
func (c *Config) Normalize(baseDir string) {
	c.StateDir = expandPath(c.StateDir, baseDir)
	if c.StateDir == "" {
		home, _ := os.UserHomeDir()
		c.StateDir = filepath.Join(home, ".rihha")
	}

	if c.WorkCWD == "" && c.ShadowCWD != "" {
		c.WorkCWD = c.ShadowCWD
	}
	if c.WorkCWD == "" {
		c.WorkCWD = filepath.Join(c.StateDir, "work")
	} else {
		c.WorkCWD = expandPath(c.WorkCWD, baseDir)
	}
	c.ShadowCWD = ""

	c.ProtocolPromptPath = expandPath(c.ProtocolPromptPath, baseDir)
	c.LogFile = expandPath(c.LogFile, baseDir)
	c.SessionDir = expandPath(c.SessionDir, baseDir)
	c.ProjectsRoot = expandPath(c.ProjectsRoot, baseDir)

	if c.DeviceName == "" {
		c.DeviceName = c.DeviceColumn
	}
	if c.BacklogColumn == "" {
		c.BacklogColumn = "Backlog"
	}
	if c.NeedMeColumn == "" {
		c.NeedMeColumn = "Need Me"
	}
	if c.DoneColumn == "" {
		c.DoneColumn = "Done"
	}
	if c.DidaBin == "" {
		c.DidaBin = "dida-cli"
	}
	if c.PiBin == "" {
		c.PiBin = "pi"
	}
	if c.BotName == "" {
		c.BotName = "Rihha"
	}
	if c.HumanName == "" {
		c.HumanName = "Human"
	}
	if c.PollIntervalSeconds <= 0 {
		c.PollIntervalSeconds = 45
	}
	if c.RunTimeoutMinutes <= 0 {
		c.RunTimeoutMinutes = 45
	}
	if c.MaxParallelRuns <= 0 {
		c.MaxParallelRuns = 1
	}
	if c.LogRetentionDays < 0 {
		c.LogRetentionDays = 14
	}
	if c.LogMaxFiles < 0 {
		c.LogMaxFiles = 200
	}
	if c.AutoUpdateIntervalHours <= 0 {
		c.AutoUpdateIntervalHours = 24
	}
}

// Validate ensures required fields are present and valid.
func (c Config) Validate() error {
	if c.DeviceColumn == "" {
		return errors.New("config: device_column is required")
	}
	if c.WorkCWD == "" {
		return errors.New("config: work_cwd is required")
	}
	if c.StateDir == "" {
		return errors.New("config: state_dir is required")
	}
	return nil
}

// DualAccountMode reports whether separate bot and human accounts are configured.
func (c Config) DualAccountMode() bool {
	bot := strings.TrimSpace(c.BotUsername)
	human := strings.TrimSpace(c.HumanUsername)
	return bot != "" && human != "" && !strings.EqualFold(bot, human)
}

// CanAssignBot reports whether the runner should claim tasks by assigning to bot_username.
func (c Config) CanAssignBot() bool {
	return c.DualAccountMode()
}

// CanAssignHuman reports whether the runner should assign tasks to human_username on Need Me handoff.
func (c Config) CanAssignHuman() bool {
	human := strings.TrimSpace(c.HumanUsername)
	if human == "" {
		return false
	}
	bot := strings.TrimSpace(c.BotUsername)
	return bot == "" || !strings.EqualFold(bot, human)
}

// PollInterval returns the polling cadence as a time.Duration.
func (c Config) PollInterval() time.Duration {
	return time.Duration(c.PollIntervalSeconds) * time.Second
}

// AutoUpdateInterval returns the auto-update check cadence as a time.Duration.
func (c Config) AutoUpdateInterval() time.Duration {
	hours := c.AutoUpdateIntervalHours
	if hours <= 0 {
		hours = 24
	}
	return time.Duration(hours) * time.Hour
}

// RunTimeout returns the single-run hard timeout as a time.Duration.
func (c Config) RunTimeout() time.Duration {
	return time.Duration(c.RunTimeoutMinutes) * time.Minute
}

// MaxConcurrentRuns returns the maximum number of simultaneous pi runs.
func (c Config) MaxConcurrentRuns() int {
	if c.MaxParallelRuns <= 0 {
		return 1
	}
	return c.MaxParallelRuns
}

func expandPath(p string, baseDir string) string {
	p = strings.TrimSpace(p)
	if p == "" {
		return ""
	}
	if p == "~" || len(p) >= 2 && p[0] == '~' && (p[1] == '/' || p[1] == '\\') {
		if home, err := os.UserHomeDir(); err == nil {
			if p == "~" {
				p = home
			} else {
				p = filepath.Join(home, p[2:])
			}
		}
	}
	if !filepath.IsAbs(p) && baseDir != "" {
		return filepath.Clean(filepath.Join(baseDir, p))
	}
	return filepath.Clean(p)
}
