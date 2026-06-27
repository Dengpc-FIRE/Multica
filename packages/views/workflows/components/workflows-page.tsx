"use client";

import { useMemo, useState } from "react";
import {
  Bot,
  CheckCircle2,
  Circle,
  GitBranch,
  Hand,
  Loader2,
  PauseCircle,
  Play,
  Plus,
  Save,
  Trash2,
} from "lucide-react";
import { useQuery } from "@tanstack/react-query";
import {
  WORKFLOW_TEMPLATES,
  workflowListOptions,
  workflowRunsOptions,
  useArchiveWorkflow,
  useCreateWorkflow,
  useResumeWorkflowRun,
  useStartWorkflowRun,
  useUpdateWorkflow,
} from "@multica/core/workflows";
import { useWorkflowCanvasStore } from "@multica/core/workflows/stores";
import { useWorkspaceId } from "@multica/core/hooks";
import { agentListOptions } from "@multica/core/workspace/queries";
import type {
  Agent,
  Workflow,
  WorkflowDefinition,
  WorkflowNode,
  WorkflowRun,
} from "@multica/core/types";
import { Button } from "@multica/ui/components/ui/button";
import { Input } from "@multica/ui/components/ui/input";
import { Textarea } from "@multica/ui/components/ui/textarea";
import {
  NativeSelect,
  NativeSelectOption,
} from "@multica/ui/components/ui/native-select";
import { Badge } from "@multica/ui/components/ui/badge";
import { PageHeader } from "../../layout/page-header";

const EMPTY_DEFINITION: WorkflowDefinition = { version: 1, nodes: [], edges: [] };

export function WorkflowsPage() {
  const wsId = useWorkspaceId();
  const { data: workflows = [], isLoading } = useQuery(workflowListOptions(wsId));
  const { data: agents = [] } = useQuery(agentListOptions(wsId));
  const createWorkflow = useCreateWorkflow();
  const updateWorkflow = useUpdateWorkflow();
  const archiveWorkflow = useArchiveWorkflow();
  const startRun = useStartWorkflowRun();
  const resumeRun = useResumeWorkflowRun();
  const [selectedWorkflowId, setSelectedWorkflowId] = useState<string | null>(null);
  const selectedWorkflow =
    workflows.find((workflow) => workflow.id === selectedWorkflowId) ??
    (createWorkflow.data?.id === selectedWorkflowId ? createWorkflow.data : null) ??
    workflows[0] ??
    null;
  const [draftDefinition, setDraftDefinition] = useState<WorkflowDefinition | null>(null);
  const [runInput, setRunInput] = useState("Paste the draft, prompt, or source material here.");
  const definition = draftDefinition ?? selectedWorkflow?.definition ?? EMPTY_DEFINITION;

  const { data: runs = [] } = useQuery({
    ...workflowRunsOptions(wsId, selectedWorkflow?.id ?? ""),
    enabled: !!selectedWorkflow?.id,
  });
  const mutationRun =
    startRun.data?.workflow_id === selectedWorkflow?.id
      ? startRun.data
      : resumeRun.data?.workflow_id === selectedWorkflow?.id
        ? resumeRun.data
        : null;
  const latestRun = mutationRun ?? runs[0] ?? null;

  function selectWorkflow(workflow: Workflow) {
    setSelectedWorkflowId(workflow.id);
    setDraftDefinition(null);
  }

  function createFromTemplate(slug: string) {
    const template = WORKFLOW_TEMPLATES.find((item) => item.slug === slug);
    if (!template) return;
    createWorkflow.mutate(
      {
        title: template.title,
        description: template.description,
        definition: template.definition,
        canvas_state: {},
      },
      {
        onSuccess: (workflow) => {
          setSelectedWorkflowId(workflow.id);
          setDraftDefinition(null);
        },
      },
    );
  }

  function updateNode(nextNode: WorkflowNode) {
    setDraftDefinition((current) => {
      const base = current ?? definition;
      return {
        ...base,
        nodes: base.nodes.map((node) => (node.id === nextNode.id ? nextNode : node)),
      };
    });
    if (selectedWorkflow) {
      useWorkflowCanvasStore.getState().setWorkflowDirty(selectedWorkflow.id, true);
    }
  }

  function moveNode(nodeId: string, x: number, y: number) {
    const node = definition.nodes.find((item) => item.id === nodeId);
    if (!node) return;
    updateNode({ ...node, position: { x, y } });
  }

  function saveWorkflow() {
    if (!selectedWorkflow) return;
    updateWorkflow.mutate(
      {
        id: selectedWorkflow.id,
        definition,
      },
      {
        onSuccess: () => {
          setDraftDefinition(null);
          useWorkflowCanvasStore.getState().resetWorkflowDraft(selectedWorkflow.id);
        },
      },
    );
  }

  function runWorkflow() {
    if (!selectedWorkflow) return;
    startRun.mutate({
      id: selectedWorkflow.id,
      input: { content: runInput },
    });
  }

  const draftByWorkflowId = useWorkflowCanvasStore((state) => state.draftByWorkflowId);
  const dirty = selectedWorkflow ? draftByWorkflowId[selectedWorkflow.id] === true : false;

  return (
    <div className="flex h-full min-h-0 flex-col">
      <PageHeader className="justify-between px-5">
        <div>
          <div className="text-sm font-semibold">Workflows</div>
          <div className="text-xs text-muted-foreground">Compose multiple agents into reusable, runnable DAGs.</div>
        </div>
        <div className="flex items-center gap-2">
          <Button
            variant="outline"
            size="sm"
            disabled={!selectedWorkflow || !dirty || updateWorkflow.isPending}
            onClick={saveWorkflow}
          >
            <Save className="size-4" />
            Save
          </Button>
          <Button
            size="sm"
            disabled={!selectedWorkflow || startRun.isPending}
            onClick={runWorkflow}
          >
            {startRun.isPending ? <Loader2 className="size-4 animate-spin" /> : <Play className="size-4" />}
            Run
          </Button>
        </div>
      </PageHeader>

      <div className="grid min-h-0 flex-1 grid-cols-[280px_minmax(0,1fr)_320px] border-t">
        <aside className="min-h-0 overflow-y-auto border-r p-4">
          <div className="mb-4 flex items-center justify-between">
            <h2 className="text-sm font-medium">Saved workflows</h2>
            {isLoading ? <Loader2 className="size-4 animate-spin text-muted-foreground" /> : null}
          </div>
          <div className="space-y-2">
            {workflows.map((workflow) => (
              <button
                key={workflow.id}
                type="button"
                className={`w-full rounded-md border px-3 py-2 text-left text-sm transition-colors ${
                  workflow.id === selectedWorkflow?.id
                    ? "border-primary bg-primary/10"
                    : "border-border hover:bg-muted"
                }`}
                onClick={() => selectWorkflow(workflow)}
              >
                <div className="font-medium">{workflow.title}</div>
                <div className="mt-1 line-clamp-2 text-xs text-muted-foreground">
                  {workflow.description ?? "No description"}
                </div>
              </button>
            ))}
          </div>

          <h2 className="mb-2 mt-6 text-sm font-medium">Templates</h2>
          <div className="space-y-2">
            {WORKFLOW_TEMPLATES.map((template) => (
              <button
                key={template.slug}
                type="button"
                className="w-full rounded-md border border-dashed px-3 py-2 text-left text-sm hover:bg-muted"
                onClick={() => createFromTemplate(template.slug)}
              >
                <div className="flex items-center gap-2 font-medium">
                  <Plus className="size-3.5" />
                  {template.title}
                </div>
                <div className="mt-1 line-clamp-2 text-xs text-muted-foreground">
                  {template.description}
                </div>
              </button>
            ))}
          </div>
        </aside>

        <main className="min-h-0 overflow-hidden">
          {selectedWorkflow ? (
            <WorkflowCanvas
              definition={definition}
              latestRun={latestRun}
              onMoveNode={moveNode}
            />
          ) : (
            <div className="flex h-full items-center justify-center text-sm text-muted-foreground">
              Pick a template to create your first workflow.
            </div>
          )}
        </main>

        <aside className="min-h-0 overflow-y-auto border-l p-4">
          {selectedWorkflow ? (
            <WorkflowInspector
              workflow={selectedWorkflow}
              definition={definition}
              agents={agents}
              runInput={runInput}
              latestRun={latestRun}
              onRunInputChange={setRunInput}
              onNodeChange={updateNode}
              onArchive={() => archiveWorkflow.mutate(selectedWorkflow.id)}
              onResume={(run) =>
                resumeRun.mutate({
                  id: selectedWorkflow.id,
                  runId: run.id,
                  output: { approved: true },
                })
              }
            />
          ) : null}
        </aside>
      </div>
    </div>
  );
}

function WorkflowCanvas({
  definition,
  latestRun,
  onMoveNode,
}: {
  definition: WorkflowDefinition;
  latestRun: WorkflowRun | null;
  onMoveNode: (nodeId: string, x: number, y: number) => void;
}) {
  const selectedNodeId = useWorkflowCanvasStore((state) => state.selectedNodeId);
  const setSelectedNodeId = useWorkflowCanvasStore((state) => state.setSelectedNodeId);
  const stepByNode = useMemo(() => {
    const map = new Map<string, string>();
    for (const step of latestRun?.steps ?? []) map.set(step.node_id, step.status);
    return map;
  }, [latestRun?.steps]);

  return (
    <div className="relative h-full overflow-auto bg-muted/20">
      <div className="relative h-[760px] min-w-[2600px]">
        <svg className="pointer-events-none absolute inset-0 h-full w-full">
          {definition.edges.map((edge) => {
            const source = definition.nodes.find((node) => node.id === edge.source);
            const target = definition.nodes.find((node) => node.id === edge.target);
            if (!source || !target) return null;
            const sx = source.position.x + 180;
            const sy = source.position.y + 36;
            const tx = target.position.x;
            const ty = target.position.y + 36;
            const mid = (sx + tx) / 2;
            return (
              <path
                key={edge.id ?? `${edge.source}-${edge.target}`}
                d={`M ${sx} ${sy} C ${mid} ${sy}, ${mid} ${ty}, ${tx} ${ty}`}
                stroke="hsl(var(--border))"
                strokeWidth="2"
                fill="none"
              />
            );
          })}
        </svg>
        {definition.nodes.map((node) => (
          <CanvasNode
            key={node.id}
            node={node}
            selected={selectedNodeId === node.id}
            status={stepByNode.get(node.id)}
            onSelect={() => setSelectedNodeId(node.id)}
            onMove={onMoveNode}
          />
        ))}
      </div>
    </div>
  );
}

function CanvasNode({
  node,
  selected,
  status,
  onSelect,
  onMove,
}: {
  node: WorkflowNode;
  selected: boolean;
  status?: string;
  onSelect: () => void;
  onMove: (nodeId: string, x: number, y: number) => void;
}) {
  const icon = node.type === "agent" ? Bot : node.type === "human_approval" ? Hand : GitBranch;
  const Icon = icon;
  return (
    <button
      type="button"
      draggable
      onDragEnd={(event) => {
        const parent = event.currentTarget.offsetParent?.getBoundingClientRect();
        if (!parent) return;
        onMove(node.id, Math.max(0, event.clientX - parent.left - 90), Math.max(0, event.clientY - parent.top - 36));
      }}
      onClick={onSelect}
      className={`absolute w-[180px] rounded-md border bg-background px-3 py-2 text-left shadow-sm transition ${
        selected ? "border-primary ring-2 ring-primary/20" : "border-border"
      }`}
      style={{ left: node.position.x, top: node.position.y }}
    >
      <div className="flex items-center gap-2">
        <Icon className="size-4 text-muted-foreground" />
        <span className="truncate text-sm font-medium">{node.label}</span>
      </div>
      <div className="mt-2 flex items-center justify-between text-xs text-muted-foreground">
        <span>{node.type}</span>
        <NodeStatus status={status} />
      </div>
    </button>
  );
}

function WorkflowInspector({
  workflow,
  definition,
  agents,
  runInput,
  latestRun,
  onRunInputChange,
  onNodeChange,
  onArchive,
  onResume,
}: {
  workflow: Workflow;
  definition: WorkflowDefinition;
  agents: Agent[];
  runInput: string;
  latestRun: WorkflowRun | null;
  onRunInputChange: (value: string) => void;
  onNodeChange: (node: WorkflowNode) => void;
  onArchive: () => void;
  onResume: (run: WorkflowRun) => void;
}) {
  const selectedNodeId = useWorkflowCanvasStore((state) => state.selectedNodeId);
  const node = definition.nodes.find((item) => item.id === selectedNodeId) ?? definition.nodes[0] ?? null;
  const waitingHuman = latestRun?.status === "paused";

  return (
    <div className="space-y-5">
      <section>
        <div className="mb-2 flex items-center justify-between">
          <h2 className="text-sm font-medium">{workflow.title}</h2>
          <Badge variant="outline">{workflow.status}</Badge>
        </div>
        <p className="text-xs text-muted-foreground">{workflow.description}</p>
      </section>

      <section className="space-y-2">
        <h3 className="text-sm font-medium">Run input</h3>
        <Textarea value={runInput} onChange={(event) => onRunInputChange(event.target.value)} rows={6} />
      </section>

      {node ? (
        <section className="space-y-3">
          <h3 className="text-sm font-medium">Selected node</h3>
          <Input
            value={node.label}
            onChange={(event) => onNodeChange({ ...node, label: event.target.value })}
          />
          {node.type === "agent" ? (
            <NativeSelect
              value={(node.config.agent_id as string | undefined) ?? ""}
              onChange={(event) =>
                onNodeChange({
                  ...node,
                  config: { ...node.config, agent_id: event.target.value || undefined },
                })
              }
            >
              <NativeSelectOption value="">Bind an Agent</NativeSelectOption>
              {agents.map((agent) => (
                <NativeSelectOption key={agent.id} value={agent.id}>
                  {agent.name}
                </NativeSelectOption>
              ))}
            </NativeSelect>
          ) : null}
        </section>
      ) : null}

      <section className="space-y-3">
        <div className="flex items-center justify-between">
          <h3 className="text-sm font-medium">Latest run</h3>
          {latestRun ? <Badge variant="secondary">{latestRun.status}</Badge> : null}
        </div>
        {latestRun ? (
          <div className="space-y-2">
            {waitingHuman ? (
              <Button size="sm" className="w-full" onClick={() => onResume(latestRun)}>
                <CheckCircle2 className="size-4" />
                Approve and continue
              </Button>
            ) : null}
            {(latestRun.steps ?? []).map((step) => (
              <div key={step.id} className="flex items-center justify-between rounded-md border px-3 py-2 text-xs">
                <span className="truncate">{step.node_id}</span>
                <NodeStatus status={step.status} />
              </div>
            ))}
          </div>
        ) : (
          <p className="text-xs text-muted-foreground">No runs yet.</p>
        )}
      </section>

      <Button variant="outline" size="sm" className="w-full text-destructive" onClick={onArchive}>
        <Trash2 className="size-4" />
        Archive workflow
      </Button>
    </div>
  );
}

function NodeStatus({ status }: { status?: string }) {
  if (!status) return <Circle className="size-3 text-muted-foreground" />;
  if (status === "running") return <Loader2 className="size-3 animate-spin text-blue-500" />;
  if (status === "waiting_human") return <PauseCircle className="size-3 text-amber-500" />;
  if (status === "completed") return <CheckCircle2 className="size-3 text-emerald-500" />;
  return <span className="text-[11px] text-muted-foreground">{status}</span>;
}
