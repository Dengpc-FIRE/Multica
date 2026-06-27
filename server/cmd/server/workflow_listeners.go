package main

import (
	"context"
	"log/slog"

	"github.com/multica-ai/multica/server/internal/events"
	"github.com/multica-ai/multica/server/internal/service"
	"github.com/multica-ai/multica/server/pkg/protocol"
)

// registerWorkflowListeners keeps workflow steps in sync with linked agent
// tasks. Workflow tasks are optional sidecars on agent_task_queue, so normal
// issue/chat/autopilot task behavior remains unchanged.
func registerWorkflowListeners(bus *events.Bus, svc *service.WorkflowService) {
	if svc == nil {
		return
	}
	ctx := context.Background()
	for _, eventType := range []string{protocol.EventTaskCompleted, protocol.EventTaskFailed, protocol.EventTaskCancelled} {
		bus.Subscribe(eventType, func(e events.Event) {
			payload, ok := e.Payload.(map[string]any)
			if !ok {
				return
			}
			taskID, ok := payload["task_id"].(string)
			if !ok || taskID == "" {
				return
			}
			task, err := svc.Queries.GetAgentTask(ctx, parseUUID(taskID))
			if err != nil {
				return
			}
			svc.SyncFromTask(ctx, task)
			slog.Debug("workflow listener synced task", "task_id", taskID, "event", e.Type)
		})
	}
}
