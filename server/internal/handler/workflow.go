package handler

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/multica-ai/multica/server/internal/service"
)

type WorkflowResponse struct {
	ID            string `json:"id"`
	WorkspaceID   string `json:"workspace_id"`
	Title         string `json:"title"`
	Description   *string `json:"description"`
	Status        string `json:"status"`
	Definition    any    `json:"definition"`
	CanvasState   any    `json:"canvas_state"`
	CreatedByType string `json:"created_by_type"`
	CreatedByID   string `json:"created_by_id"`
	CreatedAt     string `json:"created_at"`
	UpdatedAt     string `json:"updated_at"`
}

type WorkflowRunResponse struct {
	ID            string  `json:"id"`
	WorkflowID    string  `json:"workflow_id"`
	WorkspaceID   string  `json:"workspace_id"`
	Status        string  `json:"status"`
	Input         any     `json:"input"`
	Output        any     `json:"output"`
	FailureReason *string `json:"failure_reason"`
	CreatedByType string  `json:"created_by_type"`
	CreatedByID   string  `json:"created_by_id"`
	StartedAt     *string `json:"started_at"`
	CompletedAt   *string `json:"completed_at"`
	CreatedAt     string  `json:"created_at"`
	Steps         []WorkflowRunStepResponse `json:"steps,omitempty"`
}

type WorkflowRunStepResponse struct {
	ID            string  `json:"id"`
	WorkflowRunID string  `json:"workflow_run_id"`
	NodeID        string  `json:"node_id"`
	NodeType      string  `json:"node_type"`
	AgentID       *string `json:"agent_id"`
	TaskID        *string `json:"task_id"`
	Status        string  `json:"status"`
	Input         any     `json:"input"`
	Output        any     `json:"output"`
	Error         *string `json:"error"`
	StartedAt     *string `json:"started_at"`
	CompletedAt   *string `json:"completed_at"`
	CreatedAt     string  `json:"created_at"`
}

type CreateWorkflowRequest struct {
	Title       string          `json:"title"`
	Description *string         `json:"description"`
	Definition  json.RawMessage `json:"definition"`
	CanvasState json.RawMessage `json:"canvas_state"`
}

type UpdateWorkflowRequest struct {
	Title       *string         `json:"title"`
	Description *string         `json:"description"`
	Status      *string         `json:"status"`
	Definition  json.RawMessage `json:"definition"`
	CanvasState json.RawMessage `json:"canvas_state"`
}

type StartWorkflowRunRequest struct {
	Input json.RawMessage `json:"input"`
}

type ResumeWorkflowRunRequest struct {
	Output json.RawMessage `json:"output"`
}

func (h *Handler) ListWorkflows(w http.ResponseWriter, r *http.Request) {
	if h.WorkflowService == nil {
		writeError(w, http.StatusServiceUnavailable, "workflow service unavailable")
		return
	}
	wsID := parseUUID(h.resolveWorkspaceID(r))
	includeArchived := r.URL.Query().Get("include_archived") == "true"
	rows, err := h.WorkflowService.ListWorkflows(r.Context(), wsID, includeArchived)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list workflows")
		return
	}
	resp := make([]WorkflowResponse, len(rows))
	for i, row := range rows {
		resp[i] = workflowToResponse(row)
	}
	writeJSON(w, http.StatusOK, map[string]any{"workflows": resp, "total": len(resp)})
}

func (h *Handler) CreateWorkflow(w http.ResponseWriter, r *http.Request) {
	if h.WorkflowService == nil {
		writeError(w, http.StatusServiceUnavailable, "workflow service unavailable")
		return
	}
	var req CreateWorkflowRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	req.Title = strings.TrimSpace(req.Title)
	if req.Title == "" {
		writeError(w, http.StatusBadRequest, "title is required")
		return
	}
	if len(req.Definition) > 0 {
		if issues := h.WorkflowService.ValidateDefinitionBytes(req.Definition, false); len(issues) > 0 {
			writeJSON(w, http.StatusBadRequest, map[string]any{"issues": issues})
			return
		}
	}
	wsID := parseUUID(h.resolveWorkspaceID(r))
	userID := parseUUID(requestUserID(r))
	actorType, actorID := h.resolveActor(r, requestUserID(r), h.resolveWorkspaceID(r))
	created, err := h.WorkflowService.CreateWorkflow(r.Context(), wsID, req.Title, ptrToText(req.Description), req.Definition, req.CanvasState, actorType, userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create workflow")
		return
	}
	_ = actorID
	writeJSON(w, http.StatusCreated, workflowToResponse(created))
}

func (h *Handler) GetWorkflow(w http.ResponseWriter, r *http.Request) {
	workflow, ok := h.loadWorkflow(w, r)
	if !ok {
		return
	}
	resp := workflowToResponse(workflow)
	runs, _ := h.WorkflowService.ListWorkflowRuns(r.Context(), workflow.ID, workflow.WorkspaceID, 20, 0)
	runResp := make([]WorkflowRunResponse, len(runs))
	for i, run := range runs {
		runResp[i] = workflowRunToResponse(run, nil)
	}
	writeJSON(w, http.StatusOK, map[string]any{"workflow": resp, "runs": runResp})
}

func (h *Handler) UpdateWorkflow(w http.ResponseWriter, r *http.Request) {
	workflow, ok := h.loadWorkflow(w, r)
	if !ok {
		return
	}
	var req UpdateWorkflowRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.Title != nil {
		title := strings.TrimSpace(*req.Title)
		if title == "" {
			writeError(w, http.StatusBadRequest, "title is required")
			return
		}
		req.Title = &title
	}
	if req.Status != nil && *req.Status != "draft" && *req.Status != "active" && *req.Status != "archived" {
		writeError(w, http.StatusBadRequest, "invalid status")
		return
	}
	if len(req.Definition) > 0 {
		if issues := h.WorkflowService.ValidateDefinitionBytes(req.Definition, false); len(issues) > 0 {
			writeJSON(w, http.StatusBadRequest, map[string]any{"issues": issues})
			return
		}
	}
	actorType, actorID := h.resolveActor(r, requestUserID(r), h.resolveWorkspaceID(r))
	updated, err := h.WorkflowService.UpdateWorkflow(r.Context(), workflow.ID, workflow.WorkspaceID, req.Title, ptrToText(req.Description), req.Status, req.Definition, req.CanvasState, actorType, actorID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to update workflow")
		return
	}
	writeJSON(w, http.StatusOK, workflowToResponse(updated))
}

func (h *Handler) ArchiveWorkflow(w http.ResponseWriter, r *http.Request) {
	workflow, ok := h.loadWorkflow(w, r)
	if !ok {
		return
	}
	actorType, actorID := h.resolveActor(r, requestUserID(r), h.resolveWorkspaceID(r))
	archived, err := h.WorkflowService.ArchiveWorkflow(r.Context(), workflow.ID, workflow.WorkspaceID, actorType, actorID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to archive workflow")
		return
	}
	writeJSON(w, http.StatusOK, workflowToResponse(archived))
}

func (h *Handler) ValidateWorkflow(w http.ResponseWriter, r *http.Request) {
	workflow, ok := h.loadWorkflow(w, r)
	if !ok {
		return
	}
	issues := h.WorkflowService.ValidateDefinitionBytes(workflow.Definition, true)
	writeJSON(w, http.StatusOK, map[string]any{"valid": len(issues) == 0, "issues": issues})
}

func (h *Handler) StartWorkflowRun(w http.ResponseWriter, r *http.Request) {
	workflow, ok := h.loadWorkflow(w, r)
	if !ok {
		return
	}
	var req StartWorkflowRunRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	actorType, _ := h.resolveActor(r, requestUserID(r), h.resolveWorkspaceID(r))
	run, err := h.WorkflowService.StartRun(r.Context(), workflow, req.Input, actorType, parseUUID(requestUserID(r)))
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	steps, _ := h.WorkflowService.ListWorkflowRunSteps(r.Context(), run.ID)
	writeJSON(w, http.StatusCreated, workflowRunToResponse(run, steps))
}

func (h *Handler) ListWorkflowRuns(w http.ResponseWriter, r *http.Request) {
	workflow, ok := h.loadWorkflow(w, r)
	if !ok {
		return
	}
	limit, offset := paginationParams(r, 50)
	runs, err := h.WorkflowService.ListWorkflowRuns(r.Context(), workflow.ID, workflow.WorkspaceID, int32(limit), int32(offset))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list workflow runs")
		return
	}
	resp := make([]WorkflowRunResponse, len(runs))
	for i, run := range runs {
		resp[i] = workflowRunToResponse(run, nil)
	}
	writeJSON(w, http.StatusOK, map[string]any{"runs": resp})
}

func (h *Handler) GetWorkflowRun(w http.ResponseWriter, r *http.Request) {
	workflow, ok := h.loadWorkflow(w, r)
	if !ok {
		return
	}
	runID, ok := parseUUIDOrBadRequest(w, chi.URLParam(r, "runId"), "run id")
	if !ok {
		return
	}
	run, err := h.WorkflowService.GetWorkflowRunInWorkspace(r.Context(), runID, workflow.ID, workflow.WorkspaceID)
	if err != nil {
		if isNotFound(err) {
			writeError(w, http.StatusNotFound, "run not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to load workflow run")
		return
	}
	steps, _ := h.WorkflowService.ListWorkflowRunSteps(r.Context(), run.ID)
	writeJSON(w, http.StatusOK, workflowRunToResponse(run, steps))
}

func (h *Handler) ResumeWorkflowRun(w http.ResponseWriter, r *http.Request) {
	workflow, ok := h.loadWorkflow(w, r)
	if !ok {
		return
	}
	runID, ok := parseUUIDOrBadRequest(w, chi.URLParam(r, "runId"), "run id")
	if !ok {
		return
	}
	if _, err := h.WorkflowService.GetWorkflowRunInWorkspace(r.Context(), runID, workflow.ID, workflow.WorkspaceID); err != nil {
		writeError(w, http.StatusNotFound, "run not found")
		return
	}
	var req ResumeWorkflowRunRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	actorType, actorID := h.resolveActor(r, requestUserID(r), h.resolveWorkspaceID(r))
	run, err := h.WorkflowService.ResumeRun(r.Context(), workflow, runID, req.Output, actorType, actorID)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	steps, _ := h.WorkflowService.ListWorkflowRunSteps(r.Context(), run.ID)
	writeJSON(w, http.StatusOK, workflowRunToResponse(run, steps))
}

func (h *Handler) CancelWorkflowRun(w http.ResponseWriter, r *http.Request) {
	workflow, ok := h.loadWorkflow(w, r)
	if !ok {
		return
	}
	runID, ok := parseUUIDOrBadRequest(w, chi.URLParam(r, "runId"), "run id")
	if !ok {
		return
	}
	if _, err := h.WorkflowService.GetWorkflowRunInWorkspace(r.Context(), runID, workflow.ID, workflow.WorkspaceID); err != nil {
		writeError(w, http.StatusNotFound, "run not found")
		return
	}
	actorType, actorID := h.resolveActor(r, requestUserID(r), h.resolveWorkspaceID(r))
	run, err := h.WorkflowService.CancelRun(r.Context(), runID, actorType, actorID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to cancel workflow run")
		return
	}
	steps, _ := h.WorkflowService.ListWorkflowRunSteps(r.Context(), run.ID)
	writeJSON(w, http.StatusOK, workflowRunToResponse(run, steps))
}

func (h *Handler) loadWorkflow(w http.ResponseWriter, r *http.Request) (service.Workflow, bool) {
	if h.WorkflowService == nil {
		writeError(w, http.StatusServiceUnavailable, "workflow service unavailable")
		return service.Workflow{}, false
	}
	id, ok := parseUUIDOrBadRequest(w, chi.URLParam(r, "id"), "workflow id")
	if !ok {
		return service.Workflow{}, false
	}
	wsID := parseUUID(h.resolveWorkspaceID(r))
	workflow, err := h.WorkflowService.GetWorkflowInWorkspace(r.Context(), id, wsID)
	if err != nil {
		if isNotFound(err) {
			writeError(w, http.StatusNotFound, "workflow not found")
			return service.Workflow{}, false
		}
		writeError(w, http.StatusInternalServerError, "failed to load workflow")
		return service.Workflow{}, false
	}
	return workflow, true
}

func workflowToResponse(w service.Workflow) WorkflowResponse {
	return WorkflowResponse{
		ID:            uuidToString(w.ID),
		WorkspaceID:   uuidToString(w.WorkspaceID),
		Title:         w.Title,
		Description:   textToPtr(w.Description),
		Status:        w.Status,
		Definition:    jsonValue(w.Definition),
		CanvasState:   jsonValue(w.CanvasState),
		CreatedByType: w.CreatedByType,
		CreatedByID:   uuidToString(w.CreatedByID),
		CreatedAt:     timestampToString(w.CreatedAt),
		UpdatedAt:     timestampToString(w.UpdatedAt),
	}
}

func workflowRunToResponse(run service.WorkflowRun, steps []service.WorkflowRunStep) WorkflowRunResponse {
	resp := WorkflowRunResponse{
		ID:            uuidToString(run.ID),
		WorkflowID:    uuidToString(run.WorkflowID),
		WorkspaceID:   uuidToString(run.WorkspaceID),
		Status:        run.Status,
		Input:         jsonValue(run.Input),
		Output:        jsonValue(run.Output),
		FailureReason: textToPtr(run.FailureReason),
		CreatedByType: run.CreatedByType,
		CreatedByID:   uuidToString(run.CreatedByID),
		StartedAt:     timestampToPtr(run.StartedAt),
		CompletedAt:   timestampToPtr(run.CompletedAt),
		CreatedAt:     timestampToString(run.CreatedAt),
	}
	if steps != nil {
		resp.Steps = make([]WorkflowRunStepResponse, len(steps))
		for i, step := range steps {
			resp.Steps[i] = workflowRunStepToResponse(step)
		}
	}
	return resp
}

func workflowRunStepToResponse(step service.WorkflowRunStep) WorkflowRunStepResponse {
	return WorkflowRunStepResponse{
		ID:            uuidToString(step.ID),
		WorkflowRunID: uuidToString(step.WorkflowRunID),
		NodeID:        step.NodeID,
		NodeType:      step.NodeType,
		AgentID:       uuidToPtr(step.AgentID),
		TaskID:        uuidToPtr(step.TaskID),
		Status:        step.Status,
		Input:         jsonValue(step.Input),
		Output:        jsonValue(step.Output),
		Error:         textToPtr(step.Error),
		StartedAt:     timestampToPtr(step.StartedAt),
		CompletedAt:   timestampToPtr(step.CompletedAt),
		CreatedAt:     timestampToString(step.CreatedAt),
	}
}

func jsonValue(raw []byte) any {
	if len(raw) == 0 {
		return nil
	}
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return nil
	}
	return v
}

func paginationParams(r *http.Request, defaultLimit int) (int, int) {
	limit := defaultLimit
	if raw := r.URL.Query().Get("limit"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 && n <= 200 {
			limit = n
		}
	}
	offset := 0
	if raw := r.URL.Query().Get("offset"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n >= 0 {
			offset = n
		}
	}
	return limit, offset
}
