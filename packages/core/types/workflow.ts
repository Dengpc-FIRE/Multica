export type WorkflowStatus = "draft" | "active" | "archived";
export type WorkflowNodeType =
  | "input"
  | "agent"
  | "prompt"
  | "parallel"
  | "join"
  | "human_approval"
  | "output";
export type WorkflowRunStatus =
  | "queued"
  | "running"
  | "paused"
  | "completed"
  | "failed"
  | "cancelled";
export type WorkflowRunStepStatus =
  | "pending"
  | "running"
  | "waiting_human"
  | "completed"
  | "failed"
  | "skipped";

export interface WorkflowPosition {
  x: number;
  y: number;
}

export interface WorkflowNode {
  id: string;
  type: WorkflowNodeType;
  label: string;
  position: WorkflowPosition;
  config: Record<string, unknown>;
}

export interface WorkflowEdge {
  id?: string;
  source: string;
  target: string;
}

export interface WorkflowDefinition {
  version: number;
  template_slug?: string;
  nodes: WorkflowNode[];
  edges: WorkflowEdge[];
}

export interface Workflow {
  id: string;
  workspace_id: string;
  title: string;
  description: string | null;
  status: WorkflowStatus;
  definition: WorkflowDefinition;
  canvas_state: Record<string, unknown>;
  created_by_type: "member" | "agent";
  created_by_id: string;
  created_at: string;
  updated_at: string;
}

export interface WorkflowRunStep {
  id: string;
  workflow_run_id: string;
  node_id: string;
  node_type: WorkflowNodeType;
  agent_id: string | null;
  task_id: string | null;
  status: WorkflowRunStepStatus;
  input: unknown;
  output: unknown;
  error: string | null;
  started_at: string | null;
  completed_at: string | null;
  created_at: string;
}

export interface WorkflowRun {
  id: string;
  workflow_id: string;
  workspace_id: string;
  status: WorkflowRunStatus;
  input: unknown;
  output: unknown;
  failure_reason: string | null;
  created_by_type: "member" | "agent";
  created_by_id: string;
  started_at: string | null;
  completed_at: string | null;
  created_at: string;
  steps?: WorkflowRunStep[];
}

export interface WorkflowValidationIssue {
  field: string;
  message: string;
}

export interface ListWorkflowsResponse {
  workflows: Workflow[];
  total: number;
}

export interface GetWorkflowResponse {
  workflow: Workflow;
  runs: WorkflowRun[];
}

export interface ListWorkflowRunsResponse {
  runs: WorkflowRun[];
}

export interface WorkflowValidationResponse {
  valid: boolean;
  issues: WorkflowValidationIssue[];
}

export interface CreateWorkflowRequest {
  title: string;
  description?: string | null;
  definition?: WorkflowDefinition;
  canvas_state?: Record<string, unknown>;
}

export interface UpdateWorkflowRequest {
  title?: string;
  description?: string | null;
  status?: WorkflowStatus;
  definition?: WorkflowDefinition;
  canvas_state?: Record<string, unknown>;
}
