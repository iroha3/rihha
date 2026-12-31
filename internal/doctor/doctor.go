package doctor

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"rihha/internal/config"
	"rihha/internal/dida"
	"rihha/internal/lock"
	"rihha/internal/pi"
)

// Level represents the severity of a doctor check.
type Level string

const (
	LevelOK   Level = "OK"
	LevelWarn Level = "WARN"
	LevelFail Level = "FAIL"
	LevelInfo Level = "INFO"
)

// CheckResult is a single diagnostic line.
type CheckResult struct {
	Level  Level
	Name   string
	Detail string
	Hint   string
}

// Report aggregates all doctor checks.
type Report struct {
	Checks []CheckResult
}

// HasFailures reports whether any check failed.
func (r Report) HasFailures() bool {
	for _, c := range r.Checks {
		if c.Level == LevelFail {
			return true
		}
	}
	return false
}

// Print renders the report in a clean human-readable format.
func (r Report) Print(w io.Writer) {
	for _, c := range r.Checks {
		fmt.Fprintf(w, "[%-4s] %-18s %s\n", c.Level, c.Name, c.Detail)
		if c.Hint != "" {
			fmt.Fprintf(w, "       -> %s\n", c.Hint)
		}
	}
}

func (r *Report) add(level Level, name, detail, hint string) {
	r.Checks = append(r.Checks, CheckResult{
		Level:  level,
		Name:   name,
		Detail: detail,
		Hint:   hint,
	})
}

// Run executes read-only environment, configuration, and Dida365 board checks.
func Run(ctx context.Context, cfgPath string) Report {
	var rep Report

	// 1. Config check (load if exists; still run CLI checks even if config is missing).
	var cfg config.Config
	cfgLoaded := false
	if _, err := os.Stat(cfgPath); err != nil {
		rep.add(LevelWarn, "config", fmt.Sprintf("not found at %s", cfgPath), "Run `rihha init` to generate your configuration.")
		cfg = config.Default()
	} else if loaded, err := config.Load(cfgPath); err != nil {
		rep.add(LevelFail, "config", fmt.Sprintf("invalid config at %s: %v", cfgPath, err), "Fix the JSON or re-run `rihha init`.")
		cfg = config.Default()
	} else {
		cfg = loaded
		cfgLoaded = true
		mode := "single-account"
		if cfg.DualAccountMode() {
			mode = fmt.Sprintf("dual-account (bot=%s, human=%s)", cfg.BotUsername, cfg.HumanUsername)
		}
		rep.add(LevelOK, "config", fmt.Sprintf("%s (column=%q, %s)", cfgPath, cfg.DeviceColumn, mode), "")
	}

	// 2. Check pi CLI.
	piBin := cfg.PiBin
	if piBin == "" {
		piBin = "pi"
	}
	if resolved, err := exec.LookPath(piBin); err != nil {
		rep.add(LevelFail, "pi", fmt.Sprintf("%q not found in PATH", piBin), "Install pi coding agent from https://pi.dev and ensure `pi` is in PATH.")
	} else {
		pCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		ver, vErr := pi.Version(pCtx, piBin)
		cancel()
		if vErr != nil {
			rep.add(LevelFail, "pi", fmt.Sprintf("found at %s but failed --version: %v", resolved, vErr), "Verify Node.js / pi installation.")
		} else {
			rep.add(LevelOK, "pi", fmt.Sprintf("v%s (%s)", strings.TrimPrefix(ver, "v"), resolved), "")
		}
	}

	// 3. Check dida-cli + login status.
	didaBin := cfg.DidaBin
	if didaBin == "" {
		didaBin = "dida-cli"
	}
	didaClient := dida.NewCLIClient(didaBin)
	didaReady := false
	if resolved, err := exec.LookPath(didaBin); err != nil {
		rep.add(LevelFail, "dida-cli", fmt.Sprintf("%q not found in PATH", didaBin), "Install dida-cli and log in with `dida-cli auth login`.")
	} else {
		dCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		ver, vErr := didaClient.Version(dCtx)
		cancel()
		if vErr != nil {
			rep.add(LevelFail, "dida-cli", fmt.Sprintf("found at %s but failed --version: %v", resolved, vErr), "")
		} else {
			rep.add(LevelOK, "dida-cli", fmt.Sprintf("v%s (%s)", strings.TrimPrefix(ver, "v"), resolved), "")
			aCtx, aCancel := context.WithTimeout(ctx, 10*time.Second)
			status, aErr := didaClient.AuthStatus(aCtx)
			aCancel()
			if aErr != nil {
				rep.add(LevelFail, "dida-auth", fmt.Sprintf("not logged in (%v)", aErr), "Run `dida-cli auth login` to authenticate.")
			} else {
				firstLine := strings.Split(strings.TrimSpace(status), "\n")[0]
				rep.add(LevelOK, "dida-auth", firstLine, "")
				didaReady = true
			}
		}
	}

	// 4. Optional external doc tool hints (pure info, zero coupling).
	if p, err := exec.LookPath("feishu-cli"); err == nil {
		rep.add(LevelInfo, "ext:feishu-cli", fmt.Sprintf("detected (%s) - agent can use it for long deliverables", p), "")
	} else {
		rep.add(LevelInfo, "ext:docs", "no optional external doc CLI (e.g. feishu-cli) detected in PATH", "")
	}

	// 5. Local directories & runner lock.
	if cfgLoaded {
		if info, err := os.Stat(cfg.WorkCWD); err == nil && info.IsDir() {
			rep.add(LevelOK, "work_cwd", cfg.WorkCWD, "")
		} else {
			rep.add(LevelInfo, "work_cwd", fmt.Sprintf("%s (will be created automatically on first run)", cfg.WorkCWD), "")
		}
		if cfg.ProtocolPromptPath != "" {
			if _, err := os.Stat(cfg.ProtocolPromptPath); err != nil {
				rep.add(LevelFail, "protocol_prompt", fmt.Sprintf("custom prompt not found: %s", cfg.ProtocolPromptPath), "Fix protocol_prompt_path or clear it to use the built-in template.")
			} else {
				rep.add(LevelOK, "protocol_prompt", fmt.Sprintf("custom override (%s)", cfg.ProtocolPromptPath), "")
			}
		} else {
			rep.add(LevelOK, "protocol_prompt", "built-in embedded template", "")
		}
		if locked, pid := lock.IsLocked(cfg.StateDir); locked {
			rep.add(LevelInfo, "runner_lock", fmt.Sprintf("active instance running (pid=%d, lock=%s)", pid, filepath.Join(cfg.StateDir, "rihha.lock")), "")
		} else {
			rep.add(LevelInfo, "runner_lock", "idle (no running instance detected)", "")
		}
	}

	// 6. Remote Dida board, columns, and collaborator verification.
	if didaReady && cfgLoaded {
		checkBoards(ctx, didaClient, cfg, &rep)
	}

	return rep
}

func checkBoards(ctx context.Context, client *dida.CLIClient, cfg config.Config, rep *Report) {
	pCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	projects, err := client.ListProjects(pCtx)
	if err != nil {
		rep.add(LevelFail, "dida-boards", fmt.Sprintf("failed to list projects: %v", err), "Check network connectivity or re-run `dida-cli auth login`.")
		return
	}

	var targetProjects []dida.Project
	if len(cfg.ProjectIDs) > 0 {
		byID := make(map[string]dida.Project, len(projects))
		for _, p := range projects {
			byID[p.ID] = p
		}
		for _, id := range cfg.ProjectIDs {
			p, ok := byID[id]
			if !ok {
				rep.add(LevelFail, "dida-board", fmt.Sprintf("configured project_id %q not found", id), "Run `dida-cli project list --json` and update project_ids.")
				continue
			}
			targetProjects = append(targetProjects, p)
		}
	} else {
		for _, p := range projects {
			if !p.Closed {
				targetProjects = append(targetProjects, p)
			}
		}
	}

	if len(targetProjects) == 0 {
		rep.add(LevelWarn, "dida-boards", "no open target projects found", "Create a Kanban project in Dida365 and run `rihha init`.")
		return
	}

	names := make([]string, 0, len(targetProjects))
	for _, p := range targetProjects {
		names = append(names, fmt.Sprintf("%s (%s)", p.Name, p.ID))
	}
	rep.add(LevelOK, "dida-boards", strings.Join(names, ", "), "")

	requiredCols := []string{cfg.DeviceColumn, cfg.NeedMeColumn}
	if cfg.BacklogColumn != "" {
		requiredCols = append(requiredCols, cfg.BacklogColumn)
	}

	foundDeviceCol := false
	for _, p := range targetProjects {
		cCtx, cCancel := context.WithTimeout(ctx, 10*time.Second)
		cols, cErr := client.ListColumns(cCtx, p.ID)
		cCancel()
		if cErr != nil {
			rep.add(LevelWarn, "columns:"+p.Name, fmt.Sprintf("could not list columns: %v", cErr), "")
		} else {
			colSet := make(map[string]bool, len(cols))
			for _, col := range cols {
				colSet[col.Name] = true
			}
			if colSet[cfg.DeviceColumn] {
				foundDeviceCol = true
			}
			var missing []string
			for _, req := range requiredCols {
				if !colSet[req] {
					missing = append(missing, req)
				}
			}
			if len(missing) == 0 {
				rep.add(LevelOK, "columns:"+p.Name, fmt.Sprintf("all standard columns present (%s)", strings.Join(requiredCols, ", ")), "")
			} else {
				rep.add(LevelWarn, "columns:"+p.Name, fmt.Sprintf("missing columns: %s", strings.Join(missing, ", ")),
					fmt.Sprintf("Create them via `dida-cli project column create %s --name \"<col>\"` or re-run `rihha init`.", p.ID))
			}
		}

		if cfg.DualAccountMode() {
			mCtx, mCancel := context.WithTimeout(ctx, 10*time.Second)
			members, mErr := client.ListMembers(mCtx, p.ID)
			mCancel()
			if mErr != nil {
				rep.add(LevelWarn, "members:"+p.Name, fmt.Sprintf("could not list members: %v", mErr), "")
				continue
			}
			hasBot, hasHuman := false, false
			for _, m := range members {
				if strings.EqualFold(m.Username, cfg.BotUsername) {
					hasBot = true
				}
				if strings.EqualFold(m.Username, cfg.HumanUsername) {
					hasHuman = true
				}
			}
			if hasBot && hasHuman {
				rep.add(LevelOK, "members:"+p.Name, fmt.Sprintf("bot (%s) and human (%s) are collaborators", cfg.BotUsername, cfg.HumanUsername), "")
			} else {
				rep.add(LevelFail, "members:"+p.Name,
					fmt.Sprintf("collaborator mismatch (bot=%v, human=%v)", hasBot, hasHuman),
					"Invite the missing collaborator to this project in the Dida365 app or check bot_username / human_username.")
			}
		}
	}

	if !foundDeviceCol {
		rep.add(LevelFail, "device_column",
			fmt.Sprintf("column %q was not found on any watched board", cfg.DeviceColumn),
			"Create the column on your board or update device_column in config.json.")
	}
}
