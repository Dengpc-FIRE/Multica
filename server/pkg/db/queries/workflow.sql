-- name: ListWorkflows :many
SELECT * FROM workflow
WHERE workspace_id = $1
  AND (sqlc.arg('include_archived')::boolean OR status <> 'archived')
ORDER BY updated_at DESC;

-- name: GetWorkflow :one
SELECT * FROM workflow
WHERE id = $1;

-- name: GetWorkflowInWorkspace :one
SELECT * FROM workflow
WHERE id = $1 AND workspace_id = $2;

-- name: CreateWorkflow :one
INSERT INTO workflow (
    workspace_id, title, description, status, definition, canvas_state,
    created_by_type, created_by_id
) VALUES (
    $1, $2, sqlc.narg('description'), $3, $4, $5, $6, $7
) RETURNING *;

-- name: UpdateWorkflow :one
UPDATE workflow SET
    title = COALESCE(sqlc.narg('title'), title),
    description = sqlc.narg('description'),
    status = COALESCE(sqlc.narg('status'), status),
    definition = COALESCE(sqlc.narg('definition'), definition),
    canvas_state = COALESCE(sqlc.narg('canvas_state'), canvas_state),
    updated_at = now()
WHERE id = $1 AND workspace_id = $2
RETURNING *;

-- name: ArchiveWorkflow :one
UPDATE workflow
SET status = 'archived', updated_at = now()
WHERE id = $1 AND workspace_id = $2
RETURNING *;

-- name: CreateWorkflowRun :one
INSERT INTO workflow_run (
    workflow_id, workspace_id, status, input, created_by_type, created_by_id,
    started_at
) VALUES (
    $1, $2, $3, $4, $5, $6, now()
) RETURNING *;

-- name: GetWorkflowRun :one
SELECT * FROM workflow_run
WHERE id = $1;

-- name: GetWorkflowRunInWorkspace :one
SELECT * FROM workflow_run
WHERE id = $1 AND workflow_id = $2 AND workspace_id = $3;

-- name: ListWorkflowRuns :many
SELECT * FROM workflow_run
WHERE workflow_id = $1 AND workspace_id = $2
ORDER BY created_at DESC
LIMIT $3 OFFSET $4;

-- name: UpdateWorkflowRunStatus :one
UPDATE workflow_run SET
    status = $2,
    failure_reason = sqlc.narg('failure_reason'),
    completed_at = CASE
        WHEN $2 IN ('completed', 'failed', 'cancelled') THEN now()
        ELSE completed_at
    END
WHERE id = $1
RETURNING *;

-- name: CompleteWorkflowRun :one
UPDATE workflow_run SET
    status = 'completed',
    output = sqlc.narg('output'),
    completed_at = now()
WHERE id = $1
RETURNING *;

-- name: CreateWorkflowRunStep :one
INSERT INTO workflow_run_step (
    workflow_run_id, node_id, node_type, status
) VALUES (
    $1, $2, $3, 'pending'
) RETURNING *;

-- name: ListWorkflowRunSteps :many
SELECT * FROM workflow_run_step
WHERE workflow_run_id = $1
ORDER BY created_at ASC;

-- name: GetWorkflowRunStep :one
SELECT * FROM workflow_run_step
WHERE id = $1;

-- name: GetWorkflowRunStepByTask :one
SELECT * FROM workflow_run_step
WHERE task_id = $1;

-- name: UpdateWorkflowRunStepRunning :one
UPDATE workflow_run_step SET
    status = 'running',
    agent_id = sqlc.narg('agent_id'),
    task_id = sqlc.narg('task_id'),
    input = sqlc.narg('input'),
    started_at = COALESCE(started_at, now())
WHERE id = $1
RETURNING *;

-- name: UpdateWorkflowRunStepWaitingHuman :one
UPDATE workflow_run_step SET
    status = 'waiting_human',
    input = sqlc.narg('input'),
    started_at = COALESCE(started_at, now())
WHERE id = $1
RETURNING *;

-- name: CompleteWorkflowRunStep :one
UPDATE workflow_run_step SET
    status = 'completed',
    output = sqlc.narg('output'),
    completed_at = now()
WHERE id = $1
RETURNING *;

-- name: FailWorkflowRunStep :one
UPDATE workflow_run_step SET
    status = 'failed',
    error = $2,
    completed_at = now()
WHERE id = $1
RETURNING *;

-- name: CreateWorkflowAgentTask :one
INSERT INTO agent_task_queue (
    agent_id, runtime_id, issue_id, status, priority, context, trigger_summary,
    workflow_run_id, workflow_run_step_id
) VALUES (
    $1, $2, NULL, 'queued', $3, $4, sqlc.narg('trigger_summary'),
    $5, $6
) RETURNING *;

-- name: CancelWorkflowTasks :many
UPDATE agent_task_queue
SET status = 'cancelled', completed_at = now()
WHERE workflow_run_id = $1
  AND status IN ('queued', 'dispatched', 'running', 'waiting_local_directory')
RETURNING *;
