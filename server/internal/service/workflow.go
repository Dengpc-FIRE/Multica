package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/multica-ai/multica/server/internal/events"
	"github.com/multica-ai/multica/server/internal/util"
	db "github.com/multica-ai/multica/server/pkg/db/generated"
)

const (
	workflowEventCreated     = "workflow:created"
	workflowEventUpdated     = "workflow:updated"
	workflowEventDeleted     = "workflow:deleted"
	workflowRunEventUpdated  = "workflow_run:updated"
	workflowStepEventUpdated = "workflow_step:updated"
)


type WorkflowDB interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

type WorkflowService struct {
	Queries *db.Queries
	DB      WorkflowDB
	Bus     *events.Bus
	TaskSvc *TaskService
}

type Workflow struct {
	ID            pgtype.UUID
	WorkspaceID   pgtype.UUID
	Title         string
	Description   pgtype.Text
	Status        string
	Definition    []byte
	CanvasState   []byte
	CreatedByType string
	CreatedByID   pgtype.UUID
	CreatedAt     pgtype.Timestamptz
	UpdatedAt     pgtype.Timestamptz
}

type WorkflowRun struct {
	ID            pgtype.UUID
	WorkflowID    pgtype.UUID
	WorkspaceID   pgtype.UUID
	Status        string
	Input         []byte
	Output        []byte
	FailureReason pgtype.Text
	CreatedByType string
	CreatedByID   pgtype.UUID
	StartedAt     pgtype.Timestamptz
	CompletedAt   pgtype.Timestamptz
	CreatedAt     pgtype.Timestamptz
}

type WorkflowRunStep struct {
	ID            pgtype.UUID
	WorkflowRunID pgtype.UUID
	NodeID        string
	NodeType      string
	AgentID       pgtype.UUID
	TaskID        pgtype.UUID
	Status        string
	Input         []byte
	Output        []byte
	Error         pgtype.Text
	StartedAt     pgtype.Timestamptz
	CompletedAt   pgtype.Timestamptz
	CreatedAt     pgtype.Timestamptz
}

type WorkflowDefinition struct {
	Version      int            `json:"version"`
	TemplateSlug string         `json:"template_slug,omitempty"`
	Nodes        []WorkflowNode `json:"nodes"`
	Edges        []WorkflowEdge `json:"edges"`
}

type WorkflowNode struct {
	ID       string         `json:"id"`
	Type     string         `json:"type"`
	Label    string         `json:"label"`
	Position map[string]any `json:"position,omitempty"`
	Config   map[string]any `json:"config,omitempty"`
}

type WorkflowEdge struct {
	ID     string `json:"id,omitempty"`
	Source string `json:"source"`
	Target string `json:"target"`
}

type WorkflowValidationIssue struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

func NewWorkflowService(q *db.Queries, executor WorkflowDB, bus *events.Bus, taskSvc *TaskService) *WorkflowService {
	return &WorkflowService{Queries: q, DB: executor, Bus: bus, TaskSvc: taskSvc}
}

func (s *WorkflowService) ListWorkflows(ctx context.Context, workspaceID pgtype.UUID, includeArchived bool) ([]Workflow, error) {
	rows, err := s.DB.Query(ctx, `
SELECT id, workspace_id, title, description, status, definition, canvas_state,
       created_by_type, created_by_id, created_at, updated_at
FROM workflow
WHERE workspace_id = $1
  AND ($2::boolean OR status <> 'archived')
ORDER BY updated_at DESC`, workspaceID, includeArchived)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Workflow
	for rows.Next() {
		var w Workflow
		if err := scanWorkflow(rows, &w); err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	return out, rows.Err()
}

func (s *WorkflowService) GetWorkflowInWorkspace(ctx context.Context, id, workspaceID pgtype.UUID) (Workflow, error) {
	var w Workflow
	err := scanWorkflow(s.DB.QueryRow(ctx, `
SELECT id, workspace_id, title, description, status, definition, canvas_state,
       created_by_type, created_by_id, created_at, updated_at
FROM workflow
WHERE id = $1 AND workspace_id = $2`, id, workspaceID), &w)
	return w, err
}

func (s *WorkflowService) CreateWorkflow(ctx context.Context, workspaceID pgtype.UUID, title string, description pgtype.Text, definition, canvasState []byte, actorType string, actorID pgtype.UUID) (Workflow, error) {
	var w Workflow
	if len(definition) == 0 {
		definition = []byte(`{"version":1,"nodes":[],"edges":[]}`)
	}
	if len(canvasState) == 0 {
		canvasState = []byte(`{}`)
	}
	err := scanWorkflow(s.DB.QueryRow(ctx, `
INSERT INTO workflow (
    workspace_id, title, description, status, definition, canvas_state,
    created_by_type, created_by_id
) VALUES ($1, $2, $3, 'draft', $4, $5, $6, $7)
RETURNING id, workspace_id, title, description, status, definition, canvas_state,
          created_by_type, created_by_id, created_at, updated_at`,
		workspaceID, title, description, definition, canvasState, actorType, actorID), &w)
	if err != nil {
		return w, err
	}
	s.publish(workflowEventCreated, util.UUIDToString(w.WorkspaceID), actorType, util.UUIDToString(actorID), map[string]any{
		"workflow_id": util.UUIDToString(w.ID),
	})
	return w, nil
}

func (s *WorkflowService) UpdateWorkflow(ctx context.Context, id, workspaceID pgtype.UUID, title *string, description pgtype.Text, status *string, definition, canvasState []byte, actorType, actorID string) (Workflow, error) {
	current, err := s.GetWorkflowInWorkspace(ctx, id, workspaceID)
	if err != nil {
		return Workflow{}, err
	}
	if title == nil {
		title = &current.Title
	}
	if !description.Valid {
		description = current.Description
	}
	if status == nil {
		status = &current.Status
	}
	if len(definition) == 0 {
		definition = current.Definition
	}
	if len(canvasState) == 0 {
		canvasState = current.CanvasState
	}
	var w Workflow
	err = scanWorkflow(s.DB.QueryRow(ctx, `
UPDATE workflow
SET title = $3,
    description = $4,
    status = $5,
    definition = $6,
    canvas_state = $7,
    updated_at = now()
WHERE id = $1 AND workspace_id = $2
RETURNING id, workspace_id, title, description, status, definition, canvas_state,
          created_by_type, created_by_id, created_at, updated_at`,
		id, workspaceID, *title, description, *status, definition, canvasState), &w)
	if err != nil {
		return w, err
	}
	s.publish(workflowEventUpdated, util.UUIDToString(w.WorkspaceID), actorType, actorID, map[string]any{
		"workflow_id": util.UUIDToString(w.ID),
	})
	return w, nil
}

func (s *WorkflowService) ArchiveWorkflow(ctx context.Context, id, workspaceID pgtype.UUID, actorType, actorID string) (Workflow, error) {
	var w Workflow
	err := scanWorkflow(s.DB.QueryRow(ctx, `
UPDATE workflow
SET status = 'archived', updated_at = now()
WHERE id = $1 AND workspace_id = $2
RETURNING id, workspace_id, title, description, status, definition, canvas_state,
          created_by_type, created_by_id, created_at, updated_at`, id, workspaceID), &w)
	if err != nil {
		return w, err
	}
	s.publish(workflowEventDeleted, util.UUIDToString(w.WorkspaceID), actorType, actorID, map[string]any{
		"workflow_id": util.UUIDToString(w.ID),
	})
	return w, nil
}

func (s *WorkflowService) ValidateDefinitionBytes(definition []byte, requireRunnable bool) []WorkflowValidationIssue {
	def, err := parseWorkflowDefinition(definition)
	if err != nil {
		return []WorkflowValidationIssue{{Field: "definition", Message: "definition must be valid JSON"}}
	}
	return ValidateWorkflowDefinition(def, requireRunnable)
}

func (s *WorkflowService) StartRun(ctx context.Context, workflow Workflow, input []byte, actorType string, actorID pgtype.UUID) (WorkflowRun, error) {
	issues := s.ValidateDefinitionBytes(workflow.Definition, true)
	if len(issues) > 0 {
		return WorkflowRun{}, fmt.Errorf("workflow is not runnable: %s", issues[0].Message)
	}
	if len(input) == 0 {
		input = []byte(`{}`)
	}
	var run WorkflowRun
	err := scanWorkflowRun(s.DB.QueryRow(ctx, `
INSERT INTO workflow_run (
    workflow_id, workspace_id, status, input, created_by_type, created_by_id, started_at
) VALUES ($1, $2, 'running', $3, $4, $5, now())
RETURNING id, workflow_id, workspace_id, status, input, output, failure_reason,
          created_by_type, created_by_id, started_at, completed_at, created_at`,
		workflow.ID, workflow.WorkspaceID, input, actorType, actorID), &run)
	if err != nil {
		return run, err
	}
	def, _ := parseWorkflowDefinition(workflow.Definition)
	for _, node := range def.Nodes {
		if _, err := s.createRunStep(ctx, run.ID, node); err != nil {
			_ = s.failRun(ctx, run.ID, "failed to create run steps")
			return run, err
		}
	}
	s.publishRun(run)
	if err := s.AdvanceRun(ctx, workflow, run.ID); err != nil {
		_ = s.failRun(ctx, run.ID, err.Error())
		return run, err
	}
	return s.GetWorkflowRun(ctx, run.ID)
}

func (s *WorkflowService) GetWorkflowRun(ctx context.Context, id pgtype.UUID) (WorkflowRun, error) {
	var run WorkflowRun
	err := scanWorkflowRun(s.DB.QueryRow(ctx, `
SELECT id, workflow_id, workspace_id, status, input, output, failure_reason,
       created_by_type, created_by_id, started_at, completed_at, created_at
FROM workflow_run
WHERE id = $1`, id), &run)
	return run, err
}

func (s *WorkflowService) GetWorkflowRunInWorkspace(ctx context.Context, id, workflowID, workspaceID pgtype.UUID) (WorkflowRun, error) {
	var run WorkflowRun
	err := scanWorkflowRun(s.DB.QueryRow(ctx, `
SELECT id, workflow_id, workspace_id, status, input, output, failure_reason,
       created_by_type, created_by_id, started_at, completed_at, created_at
FROM workflow_run
WHERE id = $1 AND workflow_id = $2 AND workspace_id = $3`, id, workflowID, workspaceID), &run)
	return run, err
}

func (s *WorkflowService) ListWorkflowRuns(ctx context.Context, workflowID, workspaceID pgtype.UUID, limit, offset int32) ([]WorkflowRun, error) {
	rows, err := s.DB.Query(ctx, `
SELECT id, workflow_id, workspace_id, status, input, output, failure_reason,
       created_by_type, created_by_id, started_at, completed_at, created_at
FROM workflow_run
WHERE workflow_id = $1 AND workspace_id = $2
ORDER BY created_at DESC
LIMIT $3 OFFSET $4`, workflowID, workspaceID, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var runs []WorkflowRun
	for rows.Next() {
		var run WorkflowRun
		if err := scanWorkflowRun(rows, &run); err != nil {
			return nil, err
		}
		runs = append(runs, run)
	}
	return runs, rows.Err()
}

func (s *WorkflowService) ListWorkflowRunSteps(ctx context.Context, runID pgtype.UUID) ([]WorkflowRunStep, error) {
	rows, err := s.DB.Query(ctx, `
SELECT id, workflow_run_id, node_id, node_type, agent_id, task_id, status,
       input, output, error, started_at, completed_at, created_at
FROM workflow_run_step
WHERE workflow_run_id = $1
ORDER BY created_at ASC`, runID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var steps []WorkflowRunStep
	for rows.Next() {
		var step WorkflowRunStep
		if err := scanWorkflowRunStep(rows, &step); err != nil {
			return nil, err
		}
		steps = append(steps, step)
	}
	return steps, rows.Err()
}

func (s *WorkflowService) ResumeRun(ctx context.Context, workflow Workflow, runID pgtype.UUID, output []byte, actorType, actorID string) (WorkflowRun, error) {
	if len(output) == 0 {
		output = []byte(`{"approved":true}`)
	}
	step, err := s.firstWaitingHumanStep(ctx, runID)
	if err != nil {
		return WorkflowRun{}, err
	}
	if _, err := s.completeStep(ctx, step.ID, output); err != nil {
		return WorkflowRun{}, err
	}
	run, err := s.updateRunStatus(ctx, runID, "running", "")
	if err != nil {
		return run, err
	}
	s.publishRun(run)
	if err := s.AdvanceRun(ctx, workflow, runID); err != nil {
		_ = s.failRun(ctx, runID, err.Error())
		return run, err
	}
	return s.GetWorkflowRun(ctx, runID)
}

func (s *WorkflowService) CancelRun(ctx context.Context, runID pgtype.UUID, actorType, actorID string) (WorkflowRun, error) {
	run, err := s.updateRunStatus(ctx, runID, "cancelled", "")
	if err != nil {
		return run, err
	}
	cancelled, err := s.cancelWorkflowTasks(ctx, runID)
	if err != nil {
		return run, err
	}
	if s.TaskSvc != nil {
		s.TaskSvc.BroadcastCancelledTasks(ctx, cancelled)
	}
	s.publishRun(run)
	return run, nil
}

func (s *WorkflowService) SyncFromTask(ctx context.Context, task db.AgentTaskQueue) {
	step, err := s.stepByTask(ctx, task.ID)
	if err != nil {
		return
	}
	run, err := s.GetWorkflowRun(ctx, step.WorkflowRunID)
	if err != nil {
		return
	}
	workflow, err := s.GetWorkflowInWorkspace(ctx, run.WorkflowID, run.WorkspaceID)
	if err != nil {
		return
	}
	switch task.Status {
	case "completed":
		output := task.Result
		if len(output) == 0 {
			output = []byte(`{}`)
		}
		updated, err := s.completeStep(ctx, step.ID, output)
		if err != nil {
			slog.Warn("workflow step complete failed", "step_id", util.UUIDToString(step.ID), "error", err)
			return
		}
		s.publishStep(run.WorkspaceID, updated)
		if err := s.AdvanceRun(ctx, workflow, run.ID); err != nil {
			_ = s.failRun(ctx, run.ID, err.Error())
		}
	case "failed", "cancelled":
		reason := task.Status
		if task.FailureReason.Valid && task.FailureReason.String != "" {
			reason = task.FailureReason.String
		}
		updated, err := s.failStep(ctx, step.ID, reason)
		if err != nil {
			return
		}
		s.publishStep(run.WorkspaceID, updated)
		_ = s.failRun(ctx, run.ID, reason)
	}
}

func (s *WorkflowService) AdvanceRun(ctx context.Context, workflow Workflow, runID pgtype.UUID) error {
	def, err := parseWorkflowDefinition(workflow.Definition)
	if err != nil {
		return err
	}
	for i := 0; i < len(def.Nodes)+5; i++ {
		run, err := s.GetWorkflowRun(ctx, runID)
		if err != nil {
			return err
		}
		if run.Status != "running" && run.Status != "queued" {
			return nil
		}
		steps, err := s.ListWorkflowRunSteps(ctx, runID)
		if err != nil {
			return err
		}
		state := stepState(steps)
		if hasStepStatus(steps, "failed") {
			_, err := s.failRun(ctx, runID, "workflow step failed")
			return err
		}
		if allStepsTerminal(steps) {
			output := workflowRunOutput(def, steps)
			completed, err := s.completeRun(ctx, runID, output)
			if err == nil {
				s.publishRun(completed)
			}
			return err
		}
		progressed := false
		for _, step := range steps {
			if step.Status != "pending" {
				continue
			}
			node, ok := findWorkflowNode(def, step.NodeID)
			if !ok || !predecessorsComplete(def, step.NodeID, state) {
				continue
			}
			input := buildStepInput(run, def, node, steps)
			switch node.Type {
			case "input", "prompt", "parallel", "join", "output":
				updated, err := s.completeStep(ctx, step.ID, autoStepOutput(node, input))
				if err != nil {
					return err
				}
				s.publishStep(run.WorkspaceID, updated)
				progressed = true
			case "human_approval":
				updated, err := s.waitHumanStep(ctx, step.ID, input)
				if err != nil {
					return err
				}
				paused, err := s.updateRunStatus(ctx, runID, "paused", "")
				if err == nil {
					s.publishRun(paused)
				}
				s.publishStep(run.WorkspaceID, updated)
				return err
			case "agent":
				updated, err := s.startAgentStep(ctx, workflow, run, step, node, input)
				if err != nil {
					failed, failErr := s.failStep(ctx, step.ID, err.Error())
					if failErr == nil {
						s.publishStep(run.WorkspaceID, failed)
					}
					_, _ = s.failRun(ctx, runID, err.Error())
					return err
				}
				s.publishStep(run.WorkspaceID, updated)
				progressed = true
			default:
				return fmt.Errorf("unsupported node type %q", node.Type)
			}
		}
		if !progressed {
			if hasStepStatus(steps, "running") || hasStepStatus(steps, "waiting_human") {
				return nil
			}
			return fmt.Errorf("workflow has no runnable pending nodes")
		}
	}
	return fmt.Errorf("workflow advancement exceeded step limit")
}

func ValidateWorkflowDefinition(def WorkflowDefinition, requireRunnable bool) []WorkflowValidationIssue {
	var issues []WorkflowValidationIssue
	if def.Version == 0 {
		def.Version = 1
	}
	if len(def.Nodes) == 0 {
		issues = append(issues, WorkflowValidationIssue{Field: "nodes", Message: "workflow must contain at least one node"})
	}
	nodeIDs := map[string]WorkflowNode{}
	for _, node := range def.Nodes {
		if strings.TrimSpace(node.ID) == "" {
			issues = append(issues, WorkflowValidationIssue{Field: "nodes", Message: "node id is required"})
			continue
		}
		if _, exists := nodeIDs[node.ID]; exists {
			issues = append(issues, WorkflowValidationIssue{Field: "nodes", Message: "node ids must be unique"})
		}
		if !validWorkflowNodeType(node.Type) {
			issues = append(issues, WorkflowValidationIssue{Field: "nodes", Message: fmt.Sprintf("unsupported node type %q", node.Type)})
		}
		if requireRunnable && node.Type == "agent" {
			if agentIDFromNode(node) == "" {
				issues = append(issues, WorkflowValidationIssue{Field: "nodes", Message: fmt.Sprintf("agent node %q must bind an agent", node.Label)})
			}
		}
		nodeIDs[node.ID] = node
	}
	graph := map[string][]string{}
	for _, edge := range def.Edges {
		if _, ok := nodeIDs[edge.Source]; !ok {
			issues = append(issues, WorkflowValidationIssue{Field: "edges", Message: "edge source must reference an existing node"})
		}
		if _, ok := nodeIDs[edge.Target]; !ok {
			issues = append(issues, WorkflowValidationIssue{Field: "edges", Message: "edge target must reference an existing node"})
		}
		graph[edge.Source] = append(graph[edge.Source], edge.Target)
	}
	if hasWorkflowCycle(graph) {
		issues = append(issues, WorkflowValidationIssue{Field: "edges", Message: "workflow must be a DAG"})
	}
	return issues
}

func (s *WorkflowService) createRunStep(ctx context.Context, runID pgtype.UUID, node WorkflowNode) (WorkflowRunStep, error) {
	var step WorkflowRunStep
	err := scanWorkflowRunStep(s.DB.QueryRow(ctx, `
INSERT INTO workflow_run_step (workflow_run_id, node_id, node_type, status)
VALUES ($1, $2, $3, 'pending')
RETURNING id, workflow_run_id, node_id, node_type, agent_id, task_id, status,
          input, output, error, started_at, completed_at, created_at`, runID, node.ID, node.Type), &step)
	return step, err
}

func (s *WorkflowService) startAgentStep(ctx context.Context, workflow Workflow, run WorkflowRun, step WorkflowRunStep, node WorkflowNode, input []byte) (WorkflowRunStep, error) {
	agentID := agentIDFromNode(node)
	if agentID == "" {
		return WorkflowRunStep{}, fmt.Errorf("agent node %q is not bound", node.Label)
	}
	agentUUID, err := util.ParseUUID(agentID)
	if err != nil {
		return WorkflowRunStep{}, fmt.Errorf("invalid agent_id")
	}
	agent, err := s.Queries.GetAgentInWorkspace(ctx, db.GetAgentInWorkspaceParams{
		ID:          agentUUID,
		WorkspaceID: workflow.WorkspaceID,
	})
	if err != nil {
		return WorkflowRunStep{}, fmt.Errorf("agent not found")
	}
	if agent.ArchivedAt.Valid {
		return WorkflowRunStep{}, fmt.Errorf("agent is archived")
	}
	contextPayload, _ := json.Marshal(map[string]any{
		"type":                 "workflow",
		"workflow_id":          util.UUIDToString(workflow.ID),
		"workflow_run_id":      util.UUIDToString(run.ID),
		"workflow_run_step_id": util.UUIDToString(step.ID),
		"workflow_title":       workflow.Title,
		"node_id":              node.ID,
		"node_label":           node.Label,
		"node_config":          node.Config,
		"input":                json.RawMessage(input),
	})
	summary := workflow.Title
	if node.Label != "" {
		summary += ": " + node.Label
	}
	task, err := s.createWorkflowAgentTask(ctx, agent.ID, agent.RuntimeID, run.ID, step.ID, contextPayload, summary)
	if err != nil {
		return WorkflowRunStep{}, err
	}
	if s.TaskSvc != nil {
		s.TaskSvc.NotifyTaskEnqueued(ctx, task)
	}
	var updated WorkflowRunStep
	err = scanWorkflowRunStep(s.DB.QueryRow(ctx, `
UPDATE workflow_run_step
SET status = 'running',
    agent_id = $2,
    task_id = $3,
    input = $4,
    started_at = COALESCE(started_at, now())
WHERE id = $1
RETURNING id, workflow_run_id, node_id, node_type, agent_id, task_id, status,
          input, output, error, started_at, completed_at, created_at`,
		step.ID, agent.ID, task.ID, input), &updated)
	return updated, err
}

func (s *WorkflowService) createWorkflowAgentTask(ctx context.Context, agentID, runtimeID, runID, stepID pgtype.UUID, taskContext []byte, summary string) (db.AgentTaskQueue, error) {
	var task db.AgentTaskQueue
	err := s.DB.QueryRow(ctx, `
INSERT INTO agent_task_queue (
    agent_id, runtime_id, issue_id, status, priority, context, trigger_summary,
    workflow_run_id, workflow_run_step_id
) VALUES ($1, $2, NULL, 'queued', 0, $3, $4, $5, $6)
RETURNING id, agent_id, issue_id, status, priority, dispatched_at, started_at,
          completed_at, result, error, created_at, context, runtime_id, session_id,
          work_dir, trigger_comment_id, chat_session_id, autopilot_run_id, attempt,
          max_attempts, parent_task_id, failure_reason, trigger_summary,
          force_fresh_session, is_leader_task, wait_reason, initiator_user_id`,
		agentID, runtimeID, taskContext, pgtype.Text{String: truncateForSummary(summary, triggerSummaryMaxLen), Valid: summary != ""}, runID, stepID).Scan(
		&task.ID,
		&task.AgentID,
		&task.IssueID,
		&task.Status,
		&task.Priority,
		&task.DispatchedAt,
		&task.StartedAt,
		&task.CompletedAt,
		&task.Result,
		&task.Error,
		&task.CreatedAt,
		&task.Context,
		&task.RuntimeID,
		&task.SessionID,
		&task.WorkDir,
		&task.TriggerCommentID,
		&task.ChatSessionID,
		&task.AutopilotRunID,
		&task.Attempt,
		&task.MaxAttempts,
		&task.ParentTaskID,
		&task.FailureReason,
		&task.TriggerSummary,
		&task.ForceFreshSession,
		&task.IsLeaderTask,
		&task.WaitReason,
		&task.InitiatorUserID,
	)
	return task, err
}

func (s *WorkflowService) waitHumanStep(ctx context.Context, stepID pgtype.UUID, input []byte) (WorkflowRunStep, error) {
	var step WorkflowRunStep
	err := scanWorkflowRunStep(s.DB.QueryRow(ctx, `
UPDATE workflow_run_step
SET status = 'waiting_human',
    input = $2,
    started_at = COALESCE(started_at, now())
WHERE id = $1
RETURNING id, workflow_run_id, node_id, node_type, agent_id, task_id, status,
          input, output, error, started_at, completed_at, created_at`, stepID, input), &step)
	return step, err
}

func (s *WorkflowService) completeStep(ctx context.Context, stepID pgtype.UUID, output []byte) (WorkflowRunStep, error) {
	var step WorkflowRunStep
	err := scanWorkflowRunStep(s.DB.QueryRow(ctx, `
UPDATE workflow_run_step
SET status = 'completed',
    output = $2,
    completed_at = now()
WHERE id = $1
RETURNING id, workflow_run_id, node_id, node_type, agent_id, task_id, status,
          input, output, error, started_at, completed_at, created_at`, stepID, output), &step)
	return step, err
}

func (s *WorkflowService) failStep(ctx context.Context, stepID pgtype.UUID, reason string) (WorkflowRunStep, error) {
	var step WorkflowRunStep
	err := scanWorkflowRunStep(s.DB.QueryRow(ctx, `
UPDATE workflow_run_step
SET status = 'failed',
    error = $2,
    completed_at = now()
WHERE id = $1
RETURNING id, workflow_run_id, node_id, node_type, agent_id, task_id, status,
          input, output, error, started_at, completed_at, created_at`, stepID, pgtype.Text{String: reason, Valid: reason != ""}), &step)
	return step, err
}

func (s *WorkflowService) completeRun(ctx context.Context, runID pgtype.UUID, output []byte) (WorkflowRun, error) {
	var run WorkflowRun
	err := scanWorkflowRun(s.DB.QueryRow(ctx, `
UPDATE workflow_run
SET status = 'completed',
    output = $2,
    completed_at = now()
WHERE id = $1
RETURNING id, workflow_id, workspace_id, status, input, output, failure_reason,
          created_by_type, created_by_id, started_at, completed_at, created_at`, runID, output), &run)
	return run, err
}

func (s *WorkflowService) failRun(ctx context.Context, runID pgtype.UUID, reason string) (WorkflowRun, error) {
	return s.updateRunStatus(ctx, runID, "failed", reason)
}

func (s *WorkflowService) updateRunStatus(ctx context.Context, runID pgtype.UUID, status, reason string) (WorkflowRun, error) {
	var run WorkflowRun
	err := scanWorkflowRun(s.DB.QueryRow(ctx, `
UPDATE workflow_run
SET status = $2,
    failure_reason = $3,
    completed_at = CASE WHEN $2 IN ('completed', 'failed', 'cancelled') THEN now() ELSE completed_at END
WHERE id = $1
RETURNING id, workflow_id, workspace_id, status, input, output, failure_reason,
          created_by_type, created_by_id, started_at, completed_at, created_at`,
		runID, status, pgtype.Text{String: reason, Valid: reason != ""}), &run)
	if err == nil {
		s.publishRun(run)
	}
	return run, err
}

func (s *WorkflowService) firstWaitingHumanStep(ctx context.Context, runID pgtype.UUID) (WorkflowRunStep, error) {
	var step WorkflowRunStep
	err := scanWorkflowRunStep(s.DB.QueryRow(ctx, `
SELECT id, workflow_run_id, node_id, node_type, agent_id, task_id, status,
       input, output, error, started_at, completed_at, created_at
FROM workflow_run_step
WHERE workflow_run_id = $1 AND status = 'waiting_human'
ORDER BY created_at ASC
LIMIT 1`, runID), &step)
	return step, err
}

func (s *WorkflowService) stepByTask(ctx context.Context, taskID pgtype.UUID) (WorkflowRunStep, error) {
	var step WorkflowRunStep
	err := scanWorkflowRunStep(s.DB.QueryRow(ctx, `
SELECT id, workflow_run_id, node_id, node_type, agent_id, task_id, status,
       input, output, error, started_at, completed_at, created_at
FROM workflow_run_step
WHERE task_id = $1`, taskID), &step)
	return step, err
}

func (s *WorkflowService) cancelWorkflowTasks(ctx context.Context, runID pgtype.UUID) ([]db.AgentTaskQueue, error) {
	rows, err := s.DB.Query(ctx, `
UPDATE agent_task_queue
SET status = 'cancelled', completed_at = now()
WHERE workflow_run_id = $1
  AND status IN ('queued', 'dispatched', 'running', 'waiting_local_directory')
RETURNING id, agent_id, issue_id, status, priority, dispatched_at, started_at,
          completed_at, result, error, created_at, context, runtime_id, session_id,
          work_dir, trigger_comment_id, chat_session_id, autopilot_run_id, attempt,
          max_attempts, parent_task_id, failure_reason, trigger_summary,
          force_fresh_session, is_leader_task, wait_reason, initiator_user_id`, runID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var tasks []db.AgentTaskQueue
	for rows.Next() {
		var task db.AgentTaskQueue
		if err := rows.Scan(
			&task.ID, &task.AgentID, &task.IssueID, &task.Status, &task.Priority,
			&task.DispatchedAt, &task.StartedAt, &task.CompletedAt, &task.Result,
			&task.Error, &task.CreatedAt, &task.Context, &task.RuntimeID,
			&task.SessionID, &task.WorkDir, &task.TriggerCommentID,
			&task.ChatSessionID, &task.AutopilotRunID, &task.Attempt,
			&task.MaxAttempts, &task.ParentTaskID, &task.FailureReason,
			&task.TriggerSummary, &task.ForceFreshSession, &task.IsLeaderTask,
			&task.WaitReason, &task.InitiatorUserID,
		); err != nil {
			return nil, err
		}
		tasks = append(tasks, task)
	}
	return tasks, rows.Err()
}

func scanWorkflow(row interface{ Scan(dest ...any) error }, w *Workflow) error {
	return row.Scan(&w.ID, &w.WorkspaceID, &w.Title, &w.Description, &w.Status, &w.Definition, &w.CanvasState, &w.CreatedByType, &w.CreatedByID, &w.CreatedAt, &w.UpdatedAt)
}

func scanWorkflowRun(row interface{ Scan(dest ...any) error }, run *WorkflowRun) error {
	return row.Scan(&run.ID, &run.WorkflowID, &run.WorkspaceID, &run.Status, &run.Input, &run.Output, &run.FailureReason, &run.CreatedByType, &run.CreatedByID, &run.StartedAt, &run.CompletedAt, &run.CreatedAt)
}

func scanWorkflowRunStep(row interface{ Scan(dest ...any) error }, step *WorkflowRunStep) error {
	return row.Scan(&step.ID, &step.WorkflowRunID, &step.NodeID, &step.NodeType, &step.AgentID, &step.TaskID, &step.Status, &step.Input, &step.Output, &step.Error, &step.StartedAt, &step.CompletedAt, &step.CreatedAt)
}

func parseWorkflowDefinition(raw []byte) (WorkflowDefinition, error) {
	var def WorkflowDefinition
	if len(raw) == 0 {
		return WorkflowDefinition{Version: 1}, nil
	}
	if err := json.Unmarshal(raw, &def); err != nil {
		return def, err
	}
	if def.Version == 0 {
		def.Version = 1
	}
	return def, nil
}

func validWorkflowNodeType(t string) bool {
	switch t {
	case "input", "agent", "prompt", "parallel", "join", "human_approval", "output":
		return true
	default:
		return false
	}
}

func hasWorkflowCycle(graph map[string][]string) bool {
	visiting := map[string]bool{}
	visited := map[string]bool{}
	var visit func(string) bool
	visit = func(id string) bool {
		if visiting[id] {
			return true
		}
		if visited[id] {
			return false
		}
		visiting[id] = true
		for _, next := range graph[id] {
			if visit(next) {
				return true
			}
		}
		visiting[id] = false
		visited[id] = true
		return false
	}
	for id := range graph {
		if visit(id) {
			return true
		}
	}
	return false
}

func agentIDFromNode(node WorkflowNode) string {
	if node.Config == nil {
		return ""
	}
	if v, ok := node.Config["agent_id"].(string); ok {
		return strings.TrimSpace(v)
	}
	return ""
}

func findWorkflowNode(def WorkflowDefinition, nodeID string) (WorkflowNode, bool) {
	for _, node := range def.Nodes {
		if node.ID == nodeID {
			return node, true
		}
	}
	return WorkflowNode{}, false
}

func stepState(steps []WorkflowRunStep) map[string]WorkflowRunStep {
	out := make(map[string]WorkflowRunStep, len(steps))
	for _, step := range steps {
		out[step.NodeID] = step
	}
	return out
}

func predecessorsComplete(def WorkflowDefinition, nodeID string, steps map[string]WorkflowRunStep) bool {
	for _, edge := range def.Edges {
		if edge.Target != nodeID {
			continue
		}
		step, ok := steps[edge.Source]
		if !ok || (step.Status != "completed" && step.Status != "skipped") {
			return false
		}
	}
	return true
}

func hasStepStatus(steps []WorkflowRunStep, status string) bool {
	for _, step := range steps {
		if step.Status == status {
			return true
		}
	}
	return false
}

func allStepsTerminal(steps []WorkflowRunStep) bool {
	if len(steps) == 0 {
		return false
	}
	for _, step := range steps {
		if step.Status != "completed" && step.Status != "skipped" {
			return false
		}
	}
	return true
}

func buildStepInput(run WorkflowRun, def WorkflowDefinition, node WorkflowNode, steps []WorkflowRunStep) []byte {
	inputs := map[string]json.RawMessage{}
	for _, edge := range def.Edges {
		if edge.Target != node.ID {
			continue
		}
		for _, step := range steps {
			if step.NodeID == edge.Source && len(step.Output) > 0 {
				inputs[edge.Source] = json.RawMessage(step.Output)
			}
		}
	}
	if len(inputs) == 0 && node.Type == "input" {
		return run.Input
	}
	payload, _ := json.Marshal(map[string]any{
		"run_input": json.RawMessage(run.Input),
		"inputs":    inputs,
		"config":    node.Config,
	})
	return payload
}

func autoStepOutput(node WorkflowNode, input []byte) []byte {
	payload, _ := json.Marshal(map[string]any{
		"node_id":    node.ID,
		"node_type":  node.Type,
		"node_label": node.Label,
		"input":      json.RawMessage(input),
		"completed":  time.Now().UTC().Format(time.RFC3339),
	})
	return payload
}

func workflowRunOutput(def WorkflowDefinition, steps []WorkflowRunStep) []byte {
	outputs := map[string]json.RawMessage{}
	for _, step := range steps {
		if len(step.Output) > 0 {
			outputs[step.NodeID] = json.RawMessage(step.Output)
		}
	}
	terminal := []string{}
	hasOutgoing := map[string]bool{}
	for _, edge := range def.Edges {
		hasOutgoing[edge.Source] = true
	}
	for _, node := range def.Nodes {
		if node.Type == "output" || !hasOutgoing[node.ID] {
			terminal = append(terminal, node.ID)
		}
	}
	payload, _ := json.Marshal(map[string]any{
		"outputs":        outputs,
		"terminal_nodes": terminal,
	})
	return payload
}

func (s *WorkflowService) publish(eventType, workspaceID, actorType, actorID string, payload any) {
	if s.Bus == nil {
		return
	}
	s.Bus.Publish(events.Event{Type: eventType, WorkspaceID: workspaceID, ActorType: actorType, ActorID: actorID, Payload: payload})
}

func (s *WorkflowService) publishRun(run WorkflowRun) {
	s.publish(workflowRunEventUpdated, util.UUIDToString(run.WorkspaceID), "system", "", map[string]any{
		"workflow_id":     util.UUIDToString(run.WorkflowID),
		"workflow_run_id": util.UUIDToString(run.ID),
		"status":          run.Status,
	})
}

func (s *WorkflowService) publishStep(workspaceID pgtype.UUID, step WorkflowRunStep) {
	s.publish(workflowStepEventUpdated, util.UUIDToString(workspaceID), "system", "", map[string]any{
		"workflow_run_id":      util.UUIDToString(step.WorkflowRunID),
		"workflow_run_step_id": util.UUIDToString(step.ID),
		"node_id":              step.NodeID,
		"status":               step.Status,
		"task_id":              util.UUIDToPtr(step.TaskID),
	})
}

var ErrWorkflowNotConfigured = errors.New("workflow service is not configured")
