package pi

import (
	"fmt"
	"strings"
	"testing"
)

func TestParseJSONLStreamLargeLineAndSettled(t *testing.T) {
	// Exceed bufio.Scanner's 64KB default limit to ensure bufio.Reader handles huge lines.
	hugeText := strings.Repeat("a", 120*1024)
	stream := strings.Join([]string{
		`{"type":"session","version":3,"id":"dida-t1","cwd":"D:\\Projects"}`,
		fmt.Sprintf(`{"type":"message_end","message":{"role":"assistant","stopReason":"toolUse","content":[{"type":"text","text":%q}]}}`, hugeText),
		`{"type":"message_end","message":{"role":"assistant","stopReason":"stop","content":[{"type":"text","text":"done"}]}}`,
		`{"type":"agent_settled","aborted":false}`,
	}, "\n") + "\n"

	res, err := ParseJSONLStream(strings.NewReader(stream))
	if err != nil {
		t.Fatalf("ParseJSONLStream error: %v", err)
	}
	if res.SessionID != "dida-t1" {
		t.Fatalf("expected session dida-t1, got %q", res.SessionID)
	}
	if !res.Settled || res.Aborted {
		t.Fatalf("expected settled=true aborted=false, got %+v", res)
	}
	if res.LastStopReason != "stop" || res.LastText != "done" {
		t.Fatalf("unexpected stopReason/text: %+v", res)
	}
	if !res.Succeeded() {
		t.Fatalf("expected Succeeded() == true")
	}
}

func TestParseJSONLStreamErrors(t *testing.T) {
	stream := strings.Join([]string{
		`{"type":"session","id":"dida-err"}`,
		`{"type":"auto_retry_end","success":false,"finalError":"529 overloaded"}`,
		`{"type":"message_end","message":{"role":"assistant","stopReason":"error","errorMessage":"provider failed","content":[]}}`,
		`{"type":"agent_settled","aborted":false}`,
	}, "\n")

	res, err := ParseJSONLStream(strings.NewReader(stream))
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if res.Succeeded() {
		t.Fatalf("expected Succeeded() == false when stopReason=error")
	}
	if res.LastError != "provider failed" {
		t.Fatalf("expected provider failed, got %q", res.LastError)
	}
}

func TestBuildArgs(t *testing.T) {
	args := BuildArgs(RunRequest{
		SessionDir:         "/tmp/sessions",
		SessionID:          "dida-123",
		SessionName:        "Fix\nbug",
		ProtocolPromptPath: "/tmp/board.md",
		Prompt:             "hello",
		NoExtensions:       true,
		NoSkills:           true,
		Approve:            true,
	})
	joined := strings.Join(args, " ")
	for _, want := range []string{
		"--session-dir /tmp/sessions",
		"--session-id dida-123",
		"--name Fix bug",
		"--append-system-prompt /tmp/board.md",
		"--approve",
		"--no-extensions",
		"--no-skills",
		"--mode json -p hello",
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("missing %q in args: %q", want, joined)
		}
	}

	fileArgs := BuildArgs(RunRequest{
		SessionID:  "dida-456",
		PromptFile: "/tmp/wakeup.md",
	})
	joinedFile := strings.Join(fileArgs, " ")
	if !strings.Contains(joinedFile, "--mode json -p @/tmp/wakeup.md") {
		t.Fatalf("expected @PromptFile in args, got %q", joinedFile)
	}
}
