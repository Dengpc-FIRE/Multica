import { useMutation, useQueryClient } from "@tanstack/react-query";
import { api } from "../api";
import { useWorkspaceId } from "../hooks";
import type { CreateWorkflowRequest, UpdateWorkflowRequest } from "../types";
import { workflowKeys } from "./queries";

export function useCreateWorkflow() {
  const qc = useQueryClient();
  const wsId = useWorkspaceId();
  return useMutation({
    mutationFn: (data: CreateWorkflowRequest) => api.createWorkflow(data),
    onSettled: () => {
      qc.invalidateQueries({ queryKey: workflowKeys.list(wsId) });
    },
  });
}

export function useUpdateWorkflow() {
  const qc = useQueryClient();
  const wsId = useWorkspaceId();
  return useMutation({
    mutationFn: ({ id, ...data }: { id: string } & UpdateWorkflowRequest) =>
      api.updateWorkflow(id, data),
    onSettled: (_data, _err, vars) => {
      qc.invalidateQueries({ queryKey: workflowKeys.detail(wsId, vars.id) });
      qc.invalidateQueries({ queryKey: workflowKeys.list(wsId) });
    },
  });
}

export function useArchiveWorkflow() {
  const qc = useQueryClient();
  const wsId = useWorkspaceId();
  return useMutation({
    mutationFn: (id: string) => api.archiveWorkflow(id),
    onSettled: () => {
      qc.invalidateQueries({ queryKey: workflowKeys.list(wsId) });
    },
  });
}

export function useStartWorkflowRun() {
  const qc = useQueryClient();
  const wsId = useWorkspaceId();
  return useMutation({
    mutationFn: ({ id, input }: { id: string; input?: unknown }) =>
      api.startWorkflowRun(id, input),
    onSettled: (_data, _err, vars) => {
      qc.invalidateQueries({ queryKey: workflowKeys.detail(wsId, vars.id) });
      qc.invalidateQueries({ queryKey: workflowKeys.runs(wsId, vars.id) });
    },
  });
}

export function useResumeWorkflowRun() {
  const qc = useQueryClient();
  const wsId = useWorkspaceId();
  return useMutation({
    mutationFn: ({
      id,
      runId,
      output,
    }: {
      id: string;
      runId: string;
      output?: unknown;
    }) => api.resumeWorkflowRun(id, runId, output),
    onSettled: (_data, _err, vars) => {
      qc.invalidateQueries({ queryKey: workflowKeys.detail(wsId, vars.id) });
      qc.invalidateQueries({ queryKey: workflowKeys.runs(wsId, vars.id) });
      qc.invalidateQueries({ queryKey: workflowKeys.run(wsId, vars.id, vars.runId) });
    },
  });
}

export function useCancelWorkflowRun() {
  const qc = useQueryClient();
  const wsId = useWorkspaceId();
  return useMutation({
    mutationFn: ({ id, runId }: { id: string; runId: string }) =>
      api.cancelWorkflowRun(id, runId),
    onSettled: (_data, _err, vars) => {
      qc.invalidateQueries({ queryKey: workflowKeys.detail(wsId, vars.id) });
      qc.invalidateQueries({ queryKey: workflowKeys.runs(wsId, vars.id) });
      qc.invalidateQueries({ queryKey: workflowKeys.run(wsId, vars.id, vars.runId) });
    },
  });
}
