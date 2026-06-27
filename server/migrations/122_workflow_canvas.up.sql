-- Workflow Canvas: workspace-scoped DAG definitions and execution records.

CREATE TABLE IF NOT EXISTS workflow (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id UUID NOT NULL REFERENCES workspace(id) ON DELETE CASCADE,
    title TEXT NOT NULL,
    description TEXT,
    status TEXT NOT NULL DEFAULT 'draft'
        CHECK (status IN ('draft', 'active', 'archived')),
    definition JSONB NOT NULL DEFAULT '{"version":1,"nodes":[],"edges":[]}',
    canvas_state JSONB NOT NULL DEFAULT '{}',
    created_by_type TEXT NOT NULL CHECK (created_by_type IN ('member', 'agent')),
    created_by_id UUID NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_workflow_workspace ON workflow(workspace_id, updated_at DESC);
CREATE INDEX IF NOT EXISTS idx_workflow_workspace_status ON workflow(workspace_id, status);

CREATE TABLE IF NOT EXISTS workflow_run (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    workflow_id UUID NOT NULL REFERENCES workflow(id) ON DELETE CASCADE,
    workspace_id UUID NOT NULL REFERENCES workspace(id) ON DELETE CASCADE,
    status TEXT NOT NULL DEFAULT 'queued'
        CHECK (status IN ('queued', 'running', 'paused', 'completed', 'failed', 'cancelled')),
    input JSONB NOT NULL DEFAULT '{}',
    output JSONB,
    failure_reason TEXT,
    created_by_type TEXT NOT NULL CHECK (created_by_type IN ('member', 'agent')),
    created_by_id UUID NOT NULL,
    started_at TIMESTAMPTZ,
    completed_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_workflow_run_workflow ON workflow_run(workflow_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_workflow_run_workspace ON workflow_run(workspace_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_workflow_run_active ON workflow_run(workflow_id, status)
    WHERE status IN ('queued', 'running', 'paused');

CREATE TABLE IF NOT EXISTS workflow_run_step (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    workflow_run_id UUID NOT NULL REFERENCES workflow_run(id) ON DELETE CASCADE,
    node_id TEXT NOT NULL,
    node_type TEXT NOT NULL
        CHECK (node_type IN ('input', 'agent', 'prompt', 'parallel', 'join', 'human_approval', 'output')),
    agent_id UUID REFERENCES agent(id) ON DELETE SET NULL,
    task_id UUID REFERENCES agent_task_queue(id) ON DELETE SET NULL,
    status TEXT NOT NULL DEFAULT 'pending'
        CHECK (status IN ('pending', 'running', 'waiting_human', 'completed', 'failed', 'skipped')),
    input JSONB,
    output JSONB,
    error TEXT,
    started_at TIMESTAMPTZ,
    completed_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (workflow_run_id, node_id)
);

CREATE INDEX IF NOT EXISTS idx_workflow_run_step_run ON workflow_run_step(workflow_run_id, status);
CREATE INDEX IF NOT EXISTS idx_workflow_run_step_task ON workflow_run_step(task_id)
    WHERE task_id IS NOT NULL;

ALTER TABLE agent_task_queue
    ADD COLUMN IF NOT EXISTS workflow_run_id UUID REFERENCES workflow_run(id) ON DELETE SET NULL,
    ADD COLUMN IF NOT EXISTS workflow_run_step_id UUID REFERENCES workflow_run_step(id) ON DELETE SET NULL;

CREATE INDEX IF NOT EXISTS idx_agent_task_queue_workflow_run ON agent_task_queue(workflow_run_id)
    WHERE workflow_run_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_agent_task_queue_workflow_step ON agent_task_queue(workflow_run_step_id)
    WHERE workflow_run_step_id IS NOT NULL;
