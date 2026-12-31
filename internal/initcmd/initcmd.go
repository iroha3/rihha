package initcmd

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"rihha/internal/config"
	"rihha/internal/dida"
	"rihha/internal/pi"
)

// Options configures the interactive init wizard.
type Options struct {
	ConfigPath     string
	In             io.Reader
	Out            io.Writer
	RunOnce        func(ctx context.Context, cfgPath string) error
	InstallService func(cfgPath string) error
}

// Run executes the interactive 60-second setup wizard for a new user or new device.
func Run(ctx context.Context, opts Options) error {
	if opts.In == nil {
		opts.In = os.Stdin
	}
	if opts.Out == nil {
		opts.Out = os.Stdout
	}
	reader := bufio.NewReader(opts.In)
	out := opts.Out

	fmt.Fprintln(out, "=== Rihha Interactive Setup ===")
	fmt.Fprintln(out)

	// Step 1: Verify external prerequisites (never install third-party CLIs).
	fmt.Fprintln(out, "[1/5] Checking dependencies (pi & dida-cli)...")
	if err := checkPrerequisites(ctx, out); err != nil {
		return err
	}

	// Check existing config file before overwriting.
	if _, err := os.Stat(opts.ConfigPath); err == nil {
		if !askYesNo(reader, out, fmt.Sprintf("Config already exists at %s. Overwrite?", opts.ConfigPath), false) {
			fmt.Fprintln(out, "Aborted without modifying existing config.")
			return nil
		}
	}

	cfg := config.Default()
	client := dida.NewCLIClient(cfg.DidaBin)

	// Step 2: Discover Dida365 projects.
	fmt.Fprintln(out, "\n[2/5] Discovering Dida365 boards...")
	pCtx, pCancel := context.WithTimeout(ctx, 15*time.Second)
	projects, err := client.ListProjects(pCtx)
	pCancel()
	if err != nil {
		return fmt.Errorf("list Dida365 projects: %w", err)
	}
	var openProjects []dida.Project
	for _, p := range projects {
		if !p.Closed {
			openProjects = append(openProjects, p)
		}
	}
	if len(openProjects) == 0 {
		return fmt.Errorf("no open Dida365 projects found; please create a Kanban project in Dida365 first")
	}

	for i, p := range openProjects {
		mode := p.ViewMode
		if mode == "" {
			mode = "list"
		}
		fmt.Fprintf(out, "  [%d] %s (id=%s, view=%s)\n", i+1, p.Name, p.ID, mode)
	}
	fmt.Fprintln(out, "  [0] Watch ALL open boards (no project filter)")

	primaryProject := openProjects[0]
	choice := askString(reader, out, "Select board number(s) (e.g. 1, or 1,2, or 0 for all)", "1")
	if strings.TrimSpace(choice) == "0" {
		cfg.ProjectIDs = nil
	} else {
		var selected []string
		for _, part := range strings.Split(choice, ",") {
			idx, convErr := strconv.Atoi(strings.TrimSpace(part))
			if convErr == nil && idx >= 1 && idx <= len(openProjects) {
				if len(selected) == 0 {
					primaryProject = openProjects[idx-1]
				}
				selected = append(selected, openProjects[idx-1].ID)
			}
		}
		if len(selected) == 0 {
			selected = []string{primaryProject.ID}
		}
		cfg.ProjectIDs = selected
	}

	// Step 3: Discover collaborators (dual-account vs single-account).
	fmt.Fprintf(out, "\n[3/5] Detecting account mode on board %q...\n", primaryProject.Name)
	mCtx, mCancel := context.WithTimeout(ctx, 15*time.Second)
	members, mErr := client.ListMembers(mCtx, primaryProject.ID)
	mCancel()
	if mErr != nil || len(members) <= 1 {
		if mErr != nil {
			fmt.Fprintf(out, "  Note: could not list project members (%v); defaulting to single-account mode.\n", mErr)
		} else {
			fmt.Fprintln(out, "  Single member detected -> enabling single-account mode (no Bot account required).")
		}
		cfg.BotName = askString(reader, out, "Bot display name (used for [Bot] comment prefix)", cfg.BotName)
		cfg.HumanName = askString(reader, out, "Your display name", cfg.HumanName)
		cfg.BotUsername = ""
		cfg.HumanUsername = ""
	} else {
		var selfMember *dida.Member
		var others []dida.Member
		for i := range members {
			if members[i].Self {
				selfMember = &members[i]
			} else {
				others = append(others, members[i])
			}
		}
		fmt.Fprintln(out, "  Collaborators found:")
		for i, m := range members {
			tag := ""
			if m.Self {
				tag = " (current dida-cli login -> Bot)"
			}
			fmt.Fprintf(out, "  [%d] %s <%s>%s\n", i+1, m.DisplayName, m.Username, tag)
		}
		useDual := askYesNo(reader, out, "Enable dual-account mode (Bot avatar while running + auto-assign Human on Need Me)?", true)
		if useDual && selfMember != nil && len(others) > 0 {
			cfg.BotUsername = selfMember.Username
			if selfMember.DisplayName != "" {
				cfg.BotName = selfMember.DisplayName
			}
			human := others[0]
			if len(others) > 1 {
				for i, o := range others {
					fmt.Fprintf(out, "  [%d] %s <%s>\n", i+1, o.DisplayName, o.Username)
				}
				hIdxStr := askString(reader, out, "Select human collaborator number", "1")
				if idx, err := strconv.Atoi(strings.TrimSpace(hIdxStr)); err == nil && idx >= 1 && idx <= len(others) {
					human = others[idx-1]
				}
			}
			cfg.HumanUsername = human.Username
			if human.DisplayName != "" {
				cfg.HumanName = human.DisplayName
			}
			fmt.Fprintf(out, "  Configured dual-account: Bot=%s <%s>, Human=%s <%s>\n",
				cfg.BotName, cfg.BotUsername, cfg.HumanName, cfg.HumanUsername)
		} else {
			cfg.BotUsername = ""
			cfg.HumanUsername = ""
			fmt.Fprintln(out, "  Using single-account mode.")
		}
	}

	// Step 4: Local device settings & standard columns.
	fmt.Fprintln(out, "\n[4/5] Configuring this device...")
	cfg.DeviceColumn = askString(reader, out, "Device queue column name for this machine", cfg.DeviceColumn)
	cfg.DeviceName = cfg.DeviceColumn
	cfg.ProjectsRoot = askString(reader, out, "Local projects root directory (optional, Enter to skip)", "")
	maxRunsStr := askString(reader, out, "Max parallel runs (1 = serial, safest; >1 = concurrent, no file locks)", "1")
	if n, convErr := strconv.Atoi(strings.TrimSpace(maxRunsStr)); convErr == nil && n >= 1 {
		cfg.MaxParallelRuns = n
	} else {
		fmt.Fprintf(out, "  Invalid value %q; using 1 (serial).\n", maxRunsStr)
		cfg.MaxParallelRuns = 1
	}
	if cfg.MaxParallelRuns > 1 {
		fmt.Fprintf(out, "  WARNING: parallel mode has no repo/file lock. NEVER run two cards that modify the same repo or path at the same time — their edits will collide.\n")
	}

	ensureStandardColumns(ctx, reader, out, client, primaryProject, cfg)

	// Step 5: Create work_cwd & write config.json.
	fmt.Fprintln(out, "\n[5/5] Writing configuration...")
	cfg.Normalize("")
	if err := os.MkdirAll(cfg.WorkCWD, 0o755); err != nil {
		return fmt.Errorf("create work_cwd %q: %w", cfg.WorkCWD, err)
	}
	if err := config.Save(opts.ConfigPath, cfg); err != nil {
		return err
	}
	fmt.Fprintf(out, "  Created workspace: %s\n", cfg.WorkCWD)
	fmt.Fprintf(out, "  Saved config:      %s\n", opts.ConfigPath)

	// Optional icebreaker "Hello Rihha" card.
	fmt.Fprintln(out)
	if askYesNo(reader, out, fmt.Sprintf("Send a \"Hello Rihha\" test card to %q -> %q now?", primaryProject.Name, cfg.DeviceColumn), false) {
		if err := sendIcebreaker(ctx, out, client, primaryProject, cfg, opts.ConfigPath, opts.RunOnce); err != nil {
			fmt.Fprintf(out, "  Icebreaker warning: %v\n", err)
		}
	}

	// Optional auto-start service registration.
	autoStartInstalled := false
	if opts.InstallService != nil && askYesNo(reader, out, "Enable auto-start on boot/login now (runs `rihha service install`)?", false) {
		if err := opts.InstallService(opts.ConfigPath); err != nil {
			fmt.Fprintf(out, "  Auto-start warning: %v\n", err)
			fmt.Fprintln(out, "  You can retry later with: rihha service install")
		} else {
			autoStartInstalled = true
			fmt.Fprintln(out, "  Auto-start installed.")
		}
	}

	fmt.Fprintln(out, "\nAll set! Next steps:")
	fmt.Fprintln(out, "  rihha doctor           # Verify full setup")
	fmt.Fprintln(out, "  rihha run              # Start watching your queue")
	if !autoStartInstalled {
		fmt.Fprintln(out, "  rihha service install  # Enable auto-start on boot/login")
	}
	return nil
}

func checkPrerequisites(ctx context.Context, out io.Writer) error {
	var missing []string

	if _, err := exec.LookPath("pi"); err != nil {
		missing = append(missing, "- `pi` not found in PATH. Install from https://pi.dev and verify `pi --version`.")
	} else {
		pCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		ver, err := pi.Version(pCtx, "pi")
		cancel()
		if err != nil {
			missing = append(missing, fmt.Sprintf("- `pi --version` failed (%v). Please check your pi installation.", err))
		} else {
			fmt.Fprintf(out, "  [OK] pi %s\n", ver)
		}
	}

	if _, err := exec.LookPath("dida-cli"); err != nil {
		missing = append(missing, "- `dida-cli` not found in PATH. Install dida-cli first, then run `dida-cli auth login`.")
	} else {
		client := dida.NewCLIClient("dida-cli")
		dCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		ver, vErr := client.Version(dCtx)
		cancel()
		if vErr != nil {
			missing = append(missing, fmt.Sprintf("- `dida-cli --version` failed (%v).", vErr))
		} else {
			fmt.Fprintf(out, "  [OK] dida-cli %s\n", ver)
			aCtx, aCancel := context.WithTimeout(ctx, 10*time.Second)
			_, aErr := client.AuthStatus(aCtx)
			aCancel()
			if aErr != nil {
				missing = append(missing, "- `dida-cli` is not logged in. Run `dida-cli auth login` and re-run `rihha init`.")
			} else {
				fmt.Fprintln(out, "  [OK] dida-cli authenticated")
			}
		}
	}

	if len(missing) > 0 {
		fmt.Fprintln(out, "\nMissing prerequisites:")
		for _, m := range missing {
			fmt.Fprintln(out, " ", m)
		}
		return fmt.Errorf("please resolve the prerequisite(s) above and re-run `rihha init`")
	}
	return nil
}

func ensureStandardColumns(ctx context.Context, reader *bufio.Reader, out io.Writer, client *dida.CLIClient, proj dida.Project, cfg config.Config) {
	cCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	cols, err := client.ListColumns(cCtx, proj.ID)
	cancel()
	if err != nil {
		fmt.Fprintf(out, "  Note: could not inspect columns on %q (%v).\n", proj.Name, err)
		return
	}

	existing := make(map[string]bool, len(cols))
	for _, c := range cols {
		existing[c.Name] = true
	}

	wanted := []string{cfg.BacklogColumn, cfg.DeviceColumn, cfg.NeedMeColumn}
	var missing []string
	for _, name := range wanted {
		if name != "" && !existing[name] {
			missing = append(missing, name)
		}
	}
	if len(missing) == 0 {
		fmt.Fprintf(out, "  [OK] Board %q already has standard columns (%s).\n", proj.Name, strings.Join(wanted, ", "))
		return
	}

	fmt.Fprintf(out, "  Board %q is missing columns: %s\n", proj.Name, strings.Join(missing, ", "))
	if !askYesNo(reader, out, "Create missing columns automatically now?", true) {
		return
	}
	for _, name := range missing {
		crCtx, crCancel := context.WithTimeout(ctx, 10*time.Second)
		_, crErr := client.CreateColumn(crCtx, proj.ID, name)
		crCancel()
		if crErr != nil {
			fmt.Fprintf(out, "  [WARN] failed to create column %q: %v\n", name, crErr)
		} else {
			fmt.Fprintf(out, "  [OK] created column %q\n", name)
		}
	}
}

func sendIcebreaker(ctx context.Context, out io.Writer, client *dida.CLIClient, proj dida.Project, cfg config.Config, cfgPath string, runOnce func(context.Context, string) error) error {
	content := fmt.Sprintf("这是一张由 `rihha init` 自动创建的破冰测试卡。\n请用一句简短友好的中文打个招呼（顺便汇报当前设备名 %q 与工作目录），然后把卡片移至 %q 即可！",
		cfg.DeviceName, cfg.NeedMeColumn)

	tCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	task, err := client.CreateTask(tCtx, proj.ID, "Hello Rihha", content)
	cancel()
	if err != nil {
		return fmt.Errorf("create icebreaker card: %w", err)
	}

	mCtx, mCancel := context.WithTimeout(ctx, 15*time.Second)
	err = client.MoveToColumn(mCtx, proj.ID, task.ID, cfg.DeviceColumn)
	mCancel()
	if err != nil {
		return fmt.Errorf("move icebreaker card to %q: %w", cfg.DeviceColumn, err)
	}
	fmt.Fprintf(out, "  Created card \"Hello Rihha\" (id=%s) in column %q.\n", task.ID, cfg.DeviceColumn)

	if runOnce != nil {
		fmt.Fprintln(out, "  Running `rihha once` to complete the live end-to-end loop...")
		return runOnce(ctx, cfgPath)
	}
	return nil
}

func askString(r *bufio.Reader, out io.Writer, prompt, def string) string {
	if def != "" {
		fmt.Fprintf(out, "%s [%s]: ", prompt, def)
	} else {
		fmt.Fprintf(out, "%s: ", prompt)
	}
	line, err := r.ReadString('\n')
	if err != nil && len(line) == 0 {
		return def
	}
	val := strings.TrimSpace(line)
	if val == "" {
		return def
	}
	return val
}

func askYesNo(r *bufio.Reader, out io.Writer, prompt string, def bool) bool {
	hint := "y/N"
	if def {
		hint = "Y/n"
	}
	fmt.Fprintf(out, "%s [%s]: ", prompt, hint)
	line, err := r.ReadString('\n')
	if err != nil && len(line) == 0 {
		return def
	}
	val := strings.ToLower(strings.TrimSpace(line))
	if val == "" {
		return def
	}
	return val == "y" || val == "yes"
}
