package pi

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// RunRequest describes a single non-interactive pi invocation.
type RunRequest struct {
	PiBin              string
	WorkDir            string
	SessionDir         string
	SessionID          string
	SessionName        string
	ProtocolPromptPath string
	Prompt             string
	PromptFile         string
	LogPath            string
	NoExtensions       bool
	NoSkills           bool
	Approve            bool
	OnStart            func(pid int)
}

// RunResult summarizes the outcome observed from pi's JSONL event stream and exit code.
type RunResult struct {
	SessionID      string
	ExitCode       int
	Settled        bool
	Aborted        bool
	LastStopReason string
	LastText       string
	LastError      string
	LogPath        string
	Duration       time.Duration
}

// Succeeded reports whether pi settled cleanly without model error or abort.
func (r RunResult) Succeeded() bool {
	if r.ExitCode != 0 || !r.Settled || r.Aborted {
		return false
	}
	switch r.LastStopReason {
	case "error", "aborted":
		return false
	default:
		return true
	}
}

// Runner executes pi in JSON mode and parses its lifecycle stream.
type Runner interface {
	Run(ctx context.Context, req RunRequest) (RunResult, error)
}

// CLIRunner invokes the local pi CLI binary.
type CLIRunner struct{}

// NewCLIRunner returns a CLIRunner.
func NewCLIRunner() *CLIRunner {
	return &CLIRunner{}
}

// BuildArgs builds the command-line arguments for a single pi --mode json run.
func BuildArgs(req RunRequest) []string {
	args := []string{}
	if req.SessionDir != "" {
		args = append(args, "--session-dir", req.SessionDir)
	}
	if req.SessionID != "" {
		args = append(args, "--session-id", req.SessionID)
	}
	if req.SessionName != "" {
		args = append(args, "--name", sanitizeSingleLine(req.SessionName))
	}
	if req.ProtocolPromptPath != "" {
		args = append(args, "--append-system-prompt", req.ProtocolPromptPath)
	}
	if req.Approve {
		args = append(args, "--approve")
	}
	if req.NoExtensions {
		args = append(args, "--no-extensions")
	}
	if req.NoSkills {
		args = append(args, "--no-skills")
	}
	if req.PromptFile != "" {
		args = append(args, "--mode", "json", "-p", "@"+req.PromptFile, "请按附件中的唤醒上下文执行当前任务。")
	} else {
		args = append(args, "--mode", "json", "-p", req.Prompt)
	}
	return args
}

// Version returns the installed pi CLI version string.
func Version(ctx context.Context, piBin string) (string, error) {
	if piBin == "" {
		piBin = "pi"
	}
	cmd := exec.CommandContext(ctx, piBin, "--version")
	cmd.Stdin = nil
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("%s --version failed: %w (%s)", piBin, err, strings.TrimSpace(string(out)))
	}
	return strings.TrimSpace(string(out)), nil
}

func sanitizeSingleLine(s string) string {
	s = strings.ReplaceAll(s, "\r\n", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.ReplaceAll(s, "\r", " ")
	return strings.TrimSpace(s)
}

func (r *CLIRunner) Run(ctx context.Context, req RunRequest) (RunResult, error) {
	started := time.Now()
	bin := req.PiBin
	if bin == "" {
		bin = "pi"
	}

	var logFile *os.File
	if req.LogPath != "" {
		if err := os.MkdirAll(filepath.Dir(req.LogPath), 0o755); err != nil {
			return RunResult{}, fmt.Errorf("create log dir: %w", err)
		}
		f, err := os.Create(req.LogPath)
		if err != nil {
			return RunResult{}, fmt.Errorf("create log file %q: %w", req.LogPath, err)
		}
		logFile = f
		defer logFile.Close()
	}

	// Avoid passing multiline prompts via CLI args (Windows .cmd wrappers truncate at newlines).
	if req.PromptFile == "" && strings.ContainsAny(req.Prompt, "\r\n") {
		tmpFile, err := os.CreateTemp("", "rihha-wakeup-*.md")
		if err != nil {
			return RunResult{}, fmt.Errorf("create wakeup prompt file: %w", err)
		}
		tmpPath := tmpFile.Name()
		if _, wErr := tmpFile.WriteString(req.Prompt); wErr != nil {
			_ = tmpFile.Close()
			_ = os.Remove(tmpPath)
			return RunResult{}, fmt.Errorf("write wakeup prompt file: %w", wErr)
		}
		if cErr := tmpFile.Close(); cErr != nil {
			_ = os.Remove(tmpPath)
			return RunResult{}, fmt.Errorf("close wakeup prompt file: %w", cErr)
		}
		defer os.Remove(tmpPath)
		req.PromptFile = tmpPath
	}

	args := BuildArgs(req)
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Dir = req.WorkDir
	// Close stdin immediately so pi -p / --mode json never hangs waiting for piped stdin EOF.
	cmd.Stdin = nil
	configureProcAttr(cmd)
	cmd.WaitDelay = 5 * time.Second
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return nil
		}
		return killProcessTree(cmd.Process.Pid)
	}

	stdoutPipe, err := cmd.StdoutPipe()
	if err != nil {
		return RunResult{}, fmt.Errorf("stdout pipe: %w", err)
	}
	var stderrBuf bytes.Buffer
	cmd.Stderr = &stderrBuf

	if err := cmd.Start(); err != nil {
		return RunResult{}, fmt.Errorf("start %s: %w", bin, err)
	}
	if req.OnStart != nil && cmd.Process != nil {
		req.OnStart(cmd.Process.Pid)
	}

	// Read stdout continuously in a goroutine to prevent the 4KB OS pipe buffer deadlock.
	var parseErr error
	var res RunResult
	res.SessionID = req.SessionID
	res.LogPath = req.LogPath

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		var out io.Reader = stdoutPipe
		if logFile != nil {
			out = io.TeeReader(stdoutPipe, logFile)
		}
		parsed, err := ParseJSONLStream(out)
		res.SessionID = firstNonEmpty(parsed.SessionID, req.SessionID)
		res.Settled = parsed.Settled
		res.Aborted = parsed.Aborted
		res.LastStopReason = parsed.LastStopReason
		res.LastText = parsed.LastText
		res.LastError = parsed.LastError
		parseErr = err
	}()

	waitErr := cmd.Wait()
	wg.Wait()
	res.Duration = time.Since(started)

	if logFile != nil && stderrBuf.Len() > 0 {
		_, _ = fmt.Fprintf(logFile, "\n[stderr]\n%s\n", stderrBuf.String())
	}

	if waitErr != nil {
		var exitErr *exec.ExitError
		if errors.As(waitErr, &exitErr) {
			res.ExitCode = exitErr.ExitCode()
		} else {
			res.ExitCode = -1
		}
		if res.LastError == "" {
			if ctx.Err() != nil {
				res.LastError = ctx.Err().Error()
			} else if msg := strings.TrimSpace(stderrBuf.String()); msg != "" {
				res.LastError = msg
			} else {
				res.LastError = waitErr.Error()
			}
		}
		return res, waitErr
	}

	if parseErr != nil {
		return res, parseErr
	}
	return res, nil
}

type jsonEvent struct {
	Type       string `json:"type"`
	ID         string `json:"id"`
	Aborted    bool   `json:"aborted"`
	Success    bool   `json:"success"`
	FinalError string `json:"finalError"`
	Message    *struct {
		Role         string `json:"role"`
		StopReason   string `json:"stopReason"`
		ErrorMessage string `json:"errorMessage"`
		Content      []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
	} `json:"message"`
}

// ParseJSONLStream consumes strict LF-delimited JSONL records of arbitrary line length.
func ParseJSONLStream(r io.Reader) (RunResult, error) {
	var res RunResult
	reader := bufio.NewReaderSize(r, 64*1024)
	for {
		line, err := reader.ReadBytes('\n')
		trimmed := bytes.TrimSpace(line)
		if len(trimmed) > 0 {
			var ev jsonEvent
			if uErr := json.Unmarshal(trimmed, &ev); uErr == nil {
				switch ev.Type {
				case "session":
					if ev.ID != "" {
						res.SessionID = ev.ID
					}
				case "message_end":
					if ev.Message != nil && ev.Message.Role == "assistant" {
						if ev.Message.StopReason != "" {
							res.LastStopReason = ev.Message.StopReason
						}
						if ev.Message.ErrorMessage != "" {
							res.LastError = ev.Message.ErrorMessage
						}
						var parts []string
						for _, blk := range ev.Message.Content {
							if blk.Type == "text" && blk.Text != "" {
								parts = append(parts, blk.Text)
							}
						}
						if len(parts) > 0 {
							res.LastText = strings.Join(parts, "\n")
						}
					}
				case "auto_retry_end":
					if !ev.Success && ev.FinalError != "" {
						res.LastError = ev.FinalError
					}
				case "agent_settled":
					res.Settled = true
					res.Aborted = ev.Aborted
				}
			}
		}
		if err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			return res, err
		}
	}
	return res, nil
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}
