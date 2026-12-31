package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"syscall"
	"time"

	"rihha/internal/config"
	"rihha/internal/dida"
	"rihha/internal/doctor"
	"rihha/internal/initcmd"
	"rihha/internal/lock"
	"rihha/internal/pi"
	"rihha/internal/service"
	"rihha/internal/state"
	"rihha/internal/update"
	"rihha/internal/version"
	"rihha/internal/worker"
)

func main() {
	update.CleanupOldBinary()
	if err := runCLI(os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}

func runCLI(args []string) error {
	if len(args) == 0 {
		printUsage()
		return nil
	}
	sub := args[0]
	rest := args[1:]

	switch sub {
	case "-h", "--help", "help":
		printUsage()
		return nil
	case "version", "-v", "--version":
		fmt.Println(version.String())
		return nil
	case "doctor":
		return cmdDoctor(rest)
	case "init":
		return cmdInit(rest)
	case "run":
		return cmdRun(rest, false)
	case "once":
		return cmdRun(rest, true)
	case "status":
		return cmdStatus(rest)
	case "takeover":
		return cmdTakeover(rest)
	case "service":
		return cmdService(rest)
	case "update":
		return cmdUpdate(rest)
	default:
		printUsage()
		return fmt.Errorf("unknown command %q", sub)
	}
}

func printUsage() {
	fmt.Print(`rihha - Dida365 x Pi minimal async runner

Usage:
  rihha init     [--config <path>]                    Interactive 60s setup wizard
  rihha doctor   [--config <path>]                    Read-only environment & board health check
  rihha run      [--config <path>]                    Start polling loop (Ctrl+C / SIGTERM to stop)
  rihha once     [--config <path>]                    Run reconcile + one poll cycle and exit
  rihha status   [--config <path>]                    Show local lock/state and queued tasks
  rihha takeover [--config <path>] <taskId>           Attach interactively to a task's pi session
  rihha service  install|uninstall [--config <path>]  Install or remove user-level auto-start service
  rihha update   [--repo <owner/repo>] [--check]      Self-update from GitHub Releases (SHA-256 verified)
  rihha version                                       Print build version info
`)
}

func parseConfigFlag(name string, args []string) (string, []string, error) {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	defaultPath, _ := config.DefaultConfigPath()
	cfgPath := fs.String("config", defaultPath, "path to config JSON")
	if err := fs.Parse(args); err != nil {
		return "", nil, err
	}
	return *cfgPath, fs.Args(), nil
}

func cmdDoctor(args []string) error {
	cfgPath, _, err := parseConfigFlag("doctor", args)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	rep := doctor.Run(ctx, cfgPath)
	rep.Print(os.Stdout)
	if rep.HasFailures() {
		return errors.New("doctor found one or more failing checks")
	}
	return nil
}

func cmdInit(args []string) error {
	cfgPath, _, err := parseConfigFlag("init", args)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	return initcmd.Run(ctx, initcmd.Options{
		ConfigPath: cfgPath,
		In:         os.Stdin,
		Out:        os.Stdout,
		RunOnce: func(runCtx context.Context, path string) error {
			return runWorker(runCtx, path, true)
		},
		InstallService: func(path string) error {
			cfg, err := config.Load(path)
			if err != nil {
				return err
			}
			spec, err := service.ResolveSpec(path, cfg.StateDir)
			if err != nil {
				return err
			}
			return service.Install(spec, os.Stdout)
		},
	})
}

func cmdRun(args []string, once bool) error {
	name := "run"
	if once {
		name = "once"
	}
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	defaultPath, _ := config.DefaultConfigPath()
	cfgPath := fs.String("config", defaultPath, "path to config JSON")
	if err := fs.Parse(args); err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	return runWorker(ctx, *cfgPath, once)
}

func runWorker(ctx context.Context, cfgPath string, once bool) error {
	cfg, err := config.Load(cfgPath)
	if err != nil {
		return err
	}

	var fileLock *lock.FileLock
	fileLock, err = lock.Acquire(cfg.StateDir)
	if err != nil {
		return err
	}
	defer func() { _ = fileLock.Release() }()

	var logOut io.Writer = os.Stdout
	if cfg.LogFile != "" {
		if err := os.MkdirAll(filepath.Dir(cfg.LogFile), 0o755); err != nil {
			return fmt.Errorf("create log file dir: %w", err)
		}
		f, err := os.OpenFile(cfg.LogFile, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
		if err != nil {
			return fmt.Errorf("open log file %q: %w", cfg.LogFile, err)
		}
		defer f.Close()
		logOut = f
	}

	store := state.NewStore(cfg.StateDir)
	w := worker.New(cfg, dida.NewCLIClient(cfg.DidaBin), pi.NewCLIRunner(), store, logOut)

	if once {
		w.CleanupLogs()
		res, err := w.PollOnce(ctx)
		if err != nil {
			return err
		}
		if !res.Ran {
			fmt.Fprintf(logOut, "no ready tasks in column %q\n", cfg.DeviceColumn)
			return nil
		}
		// --once runs the claimed task to completion before exiting.
		w.Wait()
		return nil
	}

	if cfg.AutoUpdate {
		exePath, exeErr := os.Executable()
		if exeErr == nil {
			if resolved, rErr := filepath.EvalSymlinks(exePath); rErr == nil {
				exePath = resolved
			}
		}
		if exeErr != nil {
			fmt.Fprintf(logOut, "[rihha] %s auto-update disabled: resolve executable: %v\n", time.Now().Format("2006/01/02 15:04:05"), exeErr)
		} else {
			autoCtx, cancelAuto := context.WithCancel(ctx)
			defer cancelAuto()
			go func() {
				err := update.RunAuto(autoCtx, update.AutoOptions{
					Repo:           version.DefaultRepo,
					CurrentVersion: version.Version,
					StateDir:       cfg.StateDir,
					ExePath:        exePath,
					Interval:       cfg.AutoUpdateInterval(),
					InitialDelay:   time.Minute,
					NotifyCard:     cfg.AutoUpdateNotifyCard,
					Out:            logOut,
					PauseAndWait:   w.PauseForUpdate,
					Restart: func() error {
						if runtime.GOOS == "windows" {
							if err := fileLock.Release(); err != nil {
								return fmt.Errorf("release lock before restart: %w", err)
							}
							if err := restartSelf(exePath); err != nil {
								if l, aerr := lock.Acquire(cfg.StateDir); aerr == nil {
									fileLock = l
								} else {
									return fmt.Errorf("%w (and reacquire lock failed: %v)", err, aerr)
								}
								return err
							}
							return nil
						}
						return restartSelf(exePath)
					},
				})
				if err != nil && !errors.Is(err, context.Canceled) {
					fmt.Fprintf(logOut, "[rihha] %s auto-update stopped: %v\n", time.Now().Format("2006/01/02 15:04:05"), err)
				}
			}()
		}
	}

	err = w.Run(ctx)
	if errors.Is(err, context.Canceled) {
		return nil
	}
	return err
}

func cmdStatus(args []string) error {
	cfgPath, _, err := parseConfigFlag("status", args)
	if err != nil {
		return err
	}
	cfg, err := config.Load(cfgPath)
	if err != nil {
		return err
	}
	store := state.NewStore(cfg.StateDir)
	st, err := store.Load()
	if err != nil {
		return err
	}

	mode := "single-account"
	if cfg.DualAccountMode() {
		mode = fmt.Sprintf("dual-account (bot=%s, human=%s)", cfg.BotUsername, cfg.HumanUsername)
	}
	fmt.Printf("Device:        %s (column: %s)\n", cfg.DeviceName, cfg.DeviceColumn)
	fmt.Printf("Account Mode:  %s\n", mode)
	fmt.Printf("Work CWD:      %s\n", cfg.WorkCWD)
	fmt.Printf("State File:    %s\n", store.Path())

	if locked, pid := lock.IsLocked(cfg.StateDir); locked {
		fmt.Printf("Runner Lock:   active (pid=%d)\n", pid)
	} else {
		fmt.Println("Runner Lock:   idle")
	}

	if len(st.Runs) == 0 {
		fmt.Println("Active Runs:   none")
	} else {
		for i, r := range st.Runs {
			label := "Active Runs:  "
			if i > 0 {
				label = "              "
			}
			fmt.Printf("%s task=%s session=%s pid=%d started=%s\n",
				label, r.TaskID, r.SessionID, r.PID, r.StartedAt.Format(time.RFC3339))
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	tasks, err := dida.NewCLIClient(cfg.DidaBin).FilterTasks(ctx, cfg.ProjectIDs)
	if err != nil {
		fmt.Printf("Dida Queue:    error (%v)\n", err)
		return nil
	}
	var queued int
	for _, t := range tasks {
		if t.Status == 0 && t.ColumnName == cfg.DeviceColumn {
			queued++
			ready := "ready"
			if !worker.IsReadyToRun(t.StartDate, time.Now()) {
				ready = "scheduled:" + t.StartDate
			}
			assignee := ""
			if t.AssigneeUsername != "" {
				assignee = " @" + t.AssigneeUsername
			}
			fmt.Printf("  - [%s] (%s%s) %s\n", t.ID, ready, assignee, t.Title)
		}
	}
	if queued == 0 {
		fmt.Printf("Dida Queue:    0 tasks in %q\n", cfg.DeviceColumn)
	}
	return nil
}

func cmdTakeover(args []string) error {
	cfgPath, rest, err := parseConfigFlag("takeover", args)
	if err != nil {
		return err
	}
	if len(rest) != 1 {
		return errors.New("usage: rihha takeover [--config <path>] <taskId>")
	}
	taskID := rest[0]
	cfg, err := config.Load(cfgPath)
	if err != nil {
		return err
	}
	st, err := state.NewStore(cfg.StateDir).Load()
	if err != nil {
		return err
	}
	if active := st.FindRun(taskID); active != nil {
		return fmt.Errorf("task %s is currently active (pid=%d); stop runner or wait until it finishes", taskID, active.PID)
	}

	// Resolve deterministic stateless session ID (query Dida best-effort so recurring
	// tasks automatically resolve to dida-<taskId>-<YYYYMMDD>).
	sessionID := "dida-" + taskID
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	tasks, err := dida.NewCLIClient(cfg.DidaBin).FilterTasks(ctx, cfg.ProjectIDs)
	cancel()
	if err == nil {
		for _, t := range tasks {
			if t.ID == taskID {
				sessionID = state.ResolveSessionID(t.ID, t.RepeatFlag, t.StartDate, t.DueDate)
				break
			}
		}
	}

	if err := os.MkdirAll(cfg.WorkCWD, 0o755); err != nil {
		return fmt.Errorf("ensure work_cwd %q: %w", cfg.WorkCWD, err)
	}

	piArgs := []string{}
	if cfg.SessionDir != "" {
		piArgs = append(piArgs, "--session-dir", cfg.SessionDir)
	}
	piArgs = append(piArgs, "--session", sessionID)

	cmd := exec.Command(cfg.PiBin, piArgs...)
	cmd.Dir = cfg.WorkCWD
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

func cmdService(args []string) error {
	if len(args) == 0 {
		return errors.New("usage: rihha service install|uninstall [--config <path>]")
	}
	action := args[0]
	cfgPath, _, err := parseConfigFlag("service "+action, args[1:])
	if err != nil {
		return err
	}

	stateDir := filepath.Dir(cfgPath)
	if cfg, err := config.Load(cfgPath); err == nil {
		stateDir = cfg.StateDir
	} else if action == "install" {
		return fmt.Errorf("cannot install service before config is valid (%w); run `rihha init` first", err)
	}

	spec, err := service.ResolveSpec(cfgPath, stateDir)
	if err != nil {
		return err
	}

	switch action {
	case "install":
		return service.Install(spec, os.Stdout)
	case "uninstall":
		return service.Uninstall(spec, os.Stdout)
	default:
		return fmt.Errorf("unknown service action %q (expected install or uninstall)", action)
	}
}

func cmdUpdate(args []string) error {
	fs := flag.NewFlagSet("update", flag.ContinueOnError)
	repo := fs.String("repo", version.DefaultRepo, "GitHub repository (<owner/repo>)")
	checkOnly := fs.Bool("check", false, "check for updates without installing")
	if err := fs.Parse(args); err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	return update.Run(ctx, update.Options{
		Repo:           *repo,
		CurrentVersion: version.Version,
		CheckOnly:      *checkOnly,
		Out:            os.Stdout,
	})
}
