import type { WorkflowDefinition, WorkflowNodeType } from "../types/workflow";

export interface WorkflowTemplate {
  slug: string;
  title: string;
  description: string;
  definition: WorkflowDefinition;
}

interface TemplateNode {
  id: string;
  type: WorkflowNodeType;
  label: string;
  x: number;
  y: number;
  config?: Record<string, unknown>;
}

function buildTemplate(
  slug: string,
  title: string,
  description: string,
  nodes: TemplateNode[],
  edges: Array<[string, string]>,
): WorkflowTemplate {
  return {
    slug,
    title,
    description,
    definition: {
      version: 1,
      template_slug: slug,
      nodes: nodes.map((node) => ({
        id: node.id,
        type: node.type,
        label: node.label,
        position: { x: node.x, y: node.y },
        config: node.config ?? {},
      })),
      edges: edges.map(([source, target]) => ({
        id: `${source}-${target}`,
        source,
        target,
      })),
    },
  };
}

export const WORKFLOW_TEMPLATES: WorkflowTemplate[] = [
  buildTemplate(
    "planner-executor",
    "Planner -> Executor",
    "A planner agent breaks the request down before an executor agent completes the work.",
    [
      { id: "input", type: "input", label: "Input", x: 0, y: 120 },
      { id: "planner", type: "agent", label: "PlannerAgent", x: 260, y: 120 },
      { id: "executor", type: "agent", label: "ExecutorAgent", x: 520, y: 120 },
      { id: "output", type: "output", label: "Output", x: 780, y: 120 },
    ],
    [["input", "planner"], ["planner", "executor"], ["executor", "output"]],
  ),
  buildTemplate(
    "supervisor-workers",
    "Supervisor -> Workers",
    "A supervisor fans work out to multiple workers and joins their results.",
    [
      { id: "input", type: "input", label: "Input", x: 0, y: 160 },
      { id: "supervisor", type: "agent", label: "SupervisorAgent", x: 240, y: 160 },
      { id: "worker-a", type: "agent", label: "WorkerAgent A", x: 500, y: 60 },
      { id: "worker-b", type: "agent", label: "WorkerAgent B", x: 500, y: 260 },
      { id: "join", type: "join", label: "Join", x: 760, y: 160 },
      { id: "output", type: "output", label: "Output", x: 1000, y: 160 },
    ],
    [["input", "supervisor"], ["supervisor", "worker-a"], ["supervisor", "worker-b"], ["worker-a", "join"], ["worker-b", "join"], ["join", "output"]],
  ),
  buildTemplate(
    "debate-review",
    "Debate / Review",
    "Multiple reviewers critique the work, then a judge aggregates the decision.",
    [
      { id: "input", type: "input", label: "Input", x: 0, y: 160 },
      { id: "reviewer-a", type: "agent", label: "ReviewerAgent A", x: 260, y: 60 },
      { id: "reviewer-b", type: "agent", label: "ReviewerAgent B", x: 260, y: 260 },
      { id: "judge", type: "agent", label: "JudgeAgent", x: 560, y: 160 },
      { id: "output", type: "output", label: "Output", x: 820, y: 160 },
    ],
    [["input", "reviewer-a"], ["input", "reviewer-b"], ["reviewer-a", "judge"], ["reviewer-b", "judge"], ["judge", "output"]],
  ),
  buildTemplate(
    "research-write-verify",
    "Research -> Write -> Verify",
    "Research source material, write a draft, then verify facts and citations.",
    [
      { id: "input", type: "input", label: "Input", x: 0, y: 120 },
      { id: "research", type: "agent", label: "ResearchAgent", x: 260, y: 120 },
      { id: "write", type: "agent", label: "WriterAgent", x: 520, y: 120 },
      { id: "verify", type: "agent", label: "VerifyAgent", x: 780, y: 120 },
      { id: "output", type: "output", label: "Output", x: 1040, y: 120 },
    ],
    [["input", "research"], ["research", "write"], ["write", "verify"], ["verify", "output"]],
  ),
  buildTemplate(
    "code-test-fix",
    "Code -> Test -> Fix",
    "Generate a code change, run tests, and loop the result through a fixer step.",
    [
      { id: "input", type: "input", label: "Input", x: 0, y: 120 },
      { id: "code", type: "agent", label: "CodeAgent", x: 260, y: 120 },
      { id: "test", type: "agent", label: "TestAgent", x: 520, y: 120 },
      { id: "fix", type: "agent", label: "FixAgent", x: 780, y: 120 },
      { id: "output", type: "output", label: "Output", x: 1040, y: 120 },
    ],
    [["input", "code"], ["code", "test"], ["test", "fix"], ["fix", "output"]],
  ),
  buildTemplate(
    "human-in-the-loop",
    "Human-in-the-loop",
    "Pause before a critical step so a human can inspect and approve the run.",
    [
      { id: "input", type: "input", label: "Input", x: 0, y: 120 },
      { id: "draft", type: "agent", label: "DraftAgent", x: 260, y: 120 },
      { id: "approval", type: "human_approval", label: "Human Approval", x: 520, y: 120 },
      { id: "final", type: "agent", label: "FinalAgent", x: 780, y: 120 },
      { id: "output", type: "output", label: "Output", x: 1040, y: 120 },
    ],
    [["input", "draft"], ["draft", "approval"], ["approval", "final"], ["final", "output"]],
  ),
  buildTemplate(
    "paper-review-pipeline",
    "Paper Review Pipeline",
    "Read a paper draft, inspect experiments, review weaknesses, rewrite sections, produce LaTeX, and judge the final result.",
    [
      { id: "input-draft", type: "input", label: "InputDraft", x: 0, y: 120 },
      { id: "paper-reader", type: "agent", label: "PaperReaderAgent", x: 260, y: 120 },
      { id: "experiment-checker", type: "agent", label: "ExperimentCheckerAgent", x: 560, y: 120 },
      { id: "reviewer", type: "agent", label: "ReviewerAgent", x: 900, y: 120 },
      { id: "writer", type: "agent", label: "WriterAgent", x: 1180, y: 120 },
      { id: "latex", type: "agent", label: "LatexAgent", x: 1440, y: 120 },
      { id: "final-judge", type: "agent", label: "FinalJudgeAgent", x: 1700, y: 120 },
      { id: "approval", type: "human_approval", label: "HumanApproval", x: 1980, y: 120 },
      { id: "final-output", type: "output", label: "FinalOutput", x: 2260, y: 120 },
    ],
    [["input-draft", "paper-reader"], ["paper-reader", "experiment-checker"], ["experiment-checker", "reviewer"], ["reviewer", "writer"], ["writer", "latex"], ["latex", "final-judge"], ["final-judge", "approval"], ["approval", "final-output"]],
  ),
];

export function workflowTemplateBySlug(slug: string): WorkflowTemplate | undefined {
  return WORKFLOW_TEMPLATES.find((template) => template.slug === slug);
}
