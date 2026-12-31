package dida

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"strings"
)

// Task mirrors the relevant fields returned by dida-cli JSON outputs.
type Task struct {
	ID               string   `json:"id"`
	ProjectID        string   `json:"projectId"`
	Title            string   `json:"title"`
	Content          string   `json:"content"`
	Desc             string   `json:"desc,omitempty"`
	Status           int      `json:"status"`
	Priority         int      `json:"priority"`
	ColumnID         string   `json:"columnId,omitempty"`
	ColumnName       string   `json:"columnName,omitempty"`
	AssigneeUsername string   `json:"assigneeUsername,omitempty"`
	StartDate        string   `json:"startDate,omitempty"`
	DueDate          string   `json:"dueDate,omitempty"`
	RepeatFlag       string   `json:"repeatFlag,omitempty"`
	Tags             []string `json:"tags,omitempty"`
	ETag             string   `json:"etag,omitempty"`
	ModifiedTime     string   `json:"modifiedTime,omitempty"`
	CreatedTime      string   `json:"createdTime,omitempty"`
}

// Comment mirrors a task comment returned by dida-cli task comment list --json.
type Comment struct {
	ID             string `json:"id"`
	UserID         int64  `json:"userId"`
	Title          string `json:"title"`
	CreatedTime    int64  `json:"createdTime"`
	ModifiedTime   int64  `json:"modifiedTime"`
	ReplyCommentID string `json:"replyCommentId,omitempty"`
	ReplyUserID    int64  `json:"replyUserId,omitempty"`
}

// Project mirrors a project returned by dida-cli project list --json.
type Project struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Closed   bool   `json:"closed"`
	ViewMode string `json:"viewMode,omitempty"`
	Kind     string `json:"kind,omitempty"`
}

// Member mirrors a project collaborator returned by dida-cli project members --json.
type Member struct {
	Username    string `json:"username"`
	DisplayName string `json:"displayName"`
	Self        bool   `json:"self"`
}

// Column mirrors a kanban column returned by dida-cli project column list --json.
type Column struct {
	ID        string `json:"id"`
	ProjectID string `json:"projectId"`
	Name      string `json:"name"`
	Color     string `json:"color,omitempty"`
}

// Client defines the minimal dida-cli operations required by the worker.
type Client interface {
	FilterTasks(ctx context.Context, projectIDs []string) ([]Task, error)
	GetTask(ctx context.Context, projectID, taskID string) (Task, error)
	CreateTask(ctx context.Context, projectID, title, content string) (Task, error)
	ListComments(ctx context.Context, projectID, taskID string) ([]Comment, error)
	AddComment(ctx context.Context, projectID, taskID, text string) error
	MoveToColumn(ctx context.Context, projectID, taskID, columnName string) error
	Assign(ctx context.Context, projectID, taskID, username string) error
	Unassign(ctx context.Context, projectID, taskID string) error
}

// CLIClient invokes the dida-cli binary.
type CLIClient struct {
	Bin string
}

// NewCLIClient constructs a CLIClient using the provided executable name or path.
func NewCLIClient(bin string) *CLIClient {
	if bin == "" {
		bin = "dida-cli"
	}
	return &CLIClient{Bin: bin}
}

func (c *CLIClient) Version(ctx context.Context) (string, error) {
	out, err := c.run(ctx, "--version")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

func (c *CLIClient) AuthStatus(ctx context.Context) (string, error) {
	out, err := c.run(ctx, "auth", "status")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

func (c *CLIClient) ListProjects(ctx context.Context) ([]Project, error) {
	out, err := c.run(ctx, "project", "list", "--json")
	if err != nil {
		return nil, err
	}
	var projects []Project
	if err := json.Unmarshal(out, &projects); err != nil {
		return nil, fmt.Errorf("parse dida project list output: %w", err)
	}
	return projects, nil
}

func (c *CLIClient) ListMembers(ctx context.Context, projectID string) ([]Member, error) {
	out, err := c.run(ctx, "project", "members", projectID, "--json")
	if err != nil {
		return nil, err
	}
	var members []Member
	if err := json.Unmarshal(out, &members); err != nil {
		return nil, fmt.Errorf("parse dida project members output: %w", err)
	}
	return members, nil
}

func (c *CLIClient) ListColumns(ctx context.Context, projectID string) ([]Column, error) {
	out, err := c.run(ctx, "project", "column", "list", projectID, "--json")
	if err != nil {
		return nil, err
	}
	var cols []Column
	if err := json.Unmarshal(out, &cols); err != nil {
		return nil, fmt.Errorf("parse dida column list output: %w", err)
	}
	return cols, nil
}

func (c *CLIClient) CreateColumn(ctx context.Context, projectID, name string) (Column, error) {
	out, err := c.run(ctx, "project", "column", "create", projectID, "--name", name, "--json")
	if err != nil {
		return Column{}, err
	}
	var col Column
	if err := json.Unmarshal(out, &col); err != nil {
		return Column{}, fmt.Errorf("parse dida column create output: %w", err)
	}
	return col, nil
}

func (c *CLIClient) CreateTask(ctx context.Context, projectID, title, content string) (Task, error) {
	args := []string{"task", "create", "--project", projectID, "--title", title}
	if content != "" {
		args = append(args, "--content", content)
	}
	args = append(args, "--json")
	out, err := c.run(ctx, args...)
	if err != nil {
		return Task{}, err
	}
	var t Task
	if err := json.Unmarshal(out, &t); err != nil {
		return Task{}, fmt.Errorf("parse dida task create output: %w", err)
	}
	return t, nil
}

func (c *CLIClient) FilterTasks(ctx context.Context, projectIDs []string) ([]Task, error) {
	args := []string{"task", "filter", "--status", "0", "--json"}
	if len(projectIDs) > 0 {
		args = append(args, "--projects", strings.Join(projectIDs, ","))
	}
	out, err := c.run(ctx, args...)
	if err != nil {
		return nil, err
	}
	var tasks []Task
	if err := json.Unmarshal(out, &tasks); err != nil {
		return nil, fmt.Errorf("parse dida task filter output: %w", err)
	}
	return tasks, nil
}

func (c *CLIClient) GetTask(ctx context.Context, projectID, taskID string) (Task, error) {
	out, err := c.run(ctx, "task", "get", projectID, taskID, "--json")
	if err != nil {
		return Task{}, err
	}
	var t Task
	if err := json.Unmarshal(out, &t); err != nil {
		return Task{}, fmt.Errorf("parse dida task get output: %w", err)
	}
	return t, nil
}

func (c *CLIClient) ListComments(ctx context.Context, projectID, taskID string) ([]Comment, error) {
	out, err := c.run(ctx, "task", "comment", "list", projectID, taskID, "--json")
	if err != nil {
		return nil, err
	}
	var comments []Comment
	if err := json.Unmarshal(out, &comments); err != nil {
		return nil, fmt.Errorf("parse dida comment list output: %w", err)
	}
	return comments, nil
}

func (c *CLIClient) AddComment(ctx context.Context, projectID, taskID, text string) error {
	_, err := c.run(ctx, "task", "comment", "add", projectID, taskID, "--title", text, "--json")
	return err
}

func (c *CLIClient) MoveToColumn(ctx context.Context, projectID, taskID, columnName string) error {
	// dida-cli task update requires both positional <taskId> and --id <taskId>.
	_, err := c.run(ctx,
		"task", "update", taskID,
		"--id", taskID,
		"--project", projectID,
		"--column-name", columnName,
		"--json",
	)
	return err
}

func (c *CLIClient) Assign(ctx context.Context, projectID, taskID, username string) error {
	_, err := c.run(ctx,
		"task", "assign",
		"--project", projectID,
		"--task", taskID,
		"--assignee", username,
		"--json",
	)
	return err
}

func (c *CLIClient) Unassign(ctx context.Context, projectID, taskID string) error {
	_, err := c.run(ctx,
		"task", "unassign",
		"--project", projectID,
		"--task", taskID,
		"--json",
	)
	return err
}

func (c *CLIClient) run(ctx context.Context, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, c.Bin, args...)
	cmd.Stdin = nil
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = strings.TrimSpace(stdout.String())
		}
		return nil, fmt.Errorf("%s %s failed: %w (%s)", c.Bin, strings.Join(args, " "), err, msg)
	}
	return stdout.Bytes(), nil
}
