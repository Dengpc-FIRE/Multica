import { queryOptions } from "@tanstack/react-query";
import { api } from "../api";

export const workflowKeys = {
  all: (wsId: string) => ["workflows", wsId] as const,
  list: (wsId: string) => [...workflowKeys.all(wsId), "list"] as const,
  detail: (wsId: string, id: string) =>
    [...workflowKeys.all(wsId), "detail", id] as const,
  runs: (wsId: string, id: string) =>
    [...workflowKeys.all(wsId), "runs", id] as const,
  run: (wsId: string, id: string, runId: string) =>
    [...workflowKeys.runs(wsId, id), runId] as const,
};

export function workflowListOptions(wsId: string) {
  return queryOptions({
    queryKey: workflowKeys.list(wsId),
    queryFn: () => api.listWorkflows(),
    select: (data) => data.workflows,
  });
}

export function workflowDetailOptions(wsId: string, id: string) {
  return queryOptions({
    queryKey: workflowKeys.detail(wsId, id),
    queryFn: () => api.getWorkflow(id),
  });
}

export function workflowRunsOptions(wsId: string, id: string) {
  return queryOptions({
    queryKey: workflowKeys.runs(wsId, id),
    queryFn: () => api.listWorkflowRuns(id),
    select: (data) => data.runs,
  });
}

export function workflowRunOptions(wsId: string, id: string, runId: string) {
  return queryOptions({
    queryKey: workflowKeys.run(wsId, id, runId),
    queryFn: () => api.getWorkflowRun(id, runId),
  });
}
