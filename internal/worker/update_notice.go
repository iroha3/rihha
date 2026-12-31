package worker

import (
	"context"
	"fmt"
	"strings"

	"rihha/internal/update"
)

// notifyPendingUpdate creates a one-time Need Me notification card after an
// auto-update restart. The marker is written before installing the new binary
// and cleared once card creation succeeds; failures are retried on later polls.
func (w *Worker) notifyPendingUpdate(ctx context.Context) {
	notice, err := update.ReadPendingNotice(w.cfg.StateDir)
	if err != nil {
		w.logger.Printf("update notice warning: %v", err)
		_ = update.ClearPendingNotice(w.cfg.StateDir)
		return
	}
	if notice == nil {
		return
	}
	if !w.cfg.AutoUpdateNotifyCard {
		_ = update.ClearPendingNotice(w.cfg.StateDir)
		return
	}
	if len(w.cfg.ProjectIDs) == 0 {
		w.logger.Printf("update notice: skipping card because project_ids is empty")
		_ = update.ClearPendingNotice(w.cfg.StateDir)
		return
	}

	projectID := w.cfg.ProjectIDs[0]
	device := strings.TrimSpace(w.cfg.DeviceName)
	title := fmt.Sprintf("Rihha 已自动更新到 %s", notice.Version)
	if device != "" {
		title = fmt.Sprintf("Rihha 已自动更新到 %s（%s）", notice.Version, device)
	}
	content := buildUpdateNoticeContent(notice)

	task, err := w.dida.CreateTask(ctx, projectID, title, content)
	if err != nil {
		w.logger.Printf("update notice: create card failed (will retry): %v", err)
		return
	}
	_ = update.ClearPendingNotice(w.cfg.StateDir)

	if err := w.dida.MoveToColumn(ctx, projectID, task.ID, w.cfg.NeedMeColumn); err != nil {
		w.logger.Printf("update notice: move card %s to %q failed: %v", task.ID, w.cfg.NeedMeColumn, err)
	}
	if w.cfg.CanAssignHuman() {
		if err := w.dida.Assign(ctx, projectID, task.ID, w.cfg.HumanUsername); err != nil {
			w.logger.Printf("update notice: assign card %s to %q failed: %v", task.ID, w.cfg.HumanUsername, err)
		}
	}
	w.logger.Printf("update notice: created card %s in %q for %s", task.ID, w.cfg.NeedMeColumn, notice.Version)
}

func buildUpdateNoticeContent(notice *update.PendingNotice) string {
	var b strings.Builder
	prev := strings.TrimSpace(notice.PreviousVersion)
	if prev != "" {
		fmt.Fprintf(&b, "Rihha 已自动更新完成：%s → %s\n\n", prev, notice.Version)
	} else {
		fmt.Fprintf(&b, "Rihha 已自动更新到 %s\n\n", notice.Version)
	}
	if url := strings.TrimSpace(notice.ReleaseURL); url != "" {
		fmt.Fprintf(&b, "Release Notes: %s\n\n", url)
	}
	b.WriteString("这是一条自动更新通知，无需操作。欢迎继续使用！")
	return b.String()
}
