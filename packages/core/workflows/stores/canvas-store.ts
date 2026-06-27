import { create } from "zustand";

interface WorkflowCanvasState {
  selectedNodeId: string | null;
  draftByWorkflowId: Record<string, boolean>;
  setSelectedNodeId: (nodeId: string | null) => void;
  setWorkflowDirty: (workflowId: string, dirty: boolean) => void;
  resetWorkflowDraft: (workflowId: string) => void;
}

export const useWorkflowCanvasStore = create<WorkflowCanvasState>((set) => ({
  selectedNodeId: null,
  draftByWorkflowId: {},
  setSelectedNodeId: (selectedNodeId) => set({ selectedNodeId }),
  setWorkflowDirty: (workflowId, dirty) =>
    set((state) => ({
      draftByWorkflowId: { ...state.draftByWorkflowId, [workflowId]: dirty },
    })),
  resetWorkflowDraft: (workflowId) =>
    set((state) => {
      const next = { ...state.draftByWorkflowId };
      delete next[workflowId];
      return { draftByWorkflowId: next };
    }),
}));
