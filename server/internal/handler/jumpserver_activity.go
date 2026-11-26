package handler

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/multica-ai/multica/server/internal/jumpserver"
	"github.com/multica-ai/multica/server/internal/util"
	db "github.com/multica-ai/multica/server/pkg/db/generated"
	"github.com/multica-ai/multica/server/pkg/dbid"
)

func (h *Handler) saveJumpserverOperation(r *http.Request, project db.Project, binding db.JumpserverBinding, connection db.JumpserverConnection, input jumpserver.Request, command, auditStatus, originator, reviewer string) (db.JumpserverOperation, bool, error) {
	ctx := r.Context()
	var empty db.JumpserverOperation
	var activityID pgtype.UUID
	if input.ActivityID != "" {
		var err error
		activityID, err = util.ParseUUID(input.ActivityID)
		if err != nil {
			return empty, false, fmt.Errorf("invalid activity_id")
		}
	}
	if len(input.RequestKey) > 128 {
		return empty, false, fmt.Errorf("request_key exceeds 128 bytes")
	}
	tx, err := h.TxStarter.Begin(ctx)
	if err != nil {
		return empty, false, err
	}
	defer tx.Rollback(ctx)
	q := h.Queries.WithTx(tx)
	if input.RequestKey != "" {
		previous, lookupErr := q.GetJumpserverOperationByKey(ctx, db.GetJumpserverOperationByKeyParams{WorkspaceID: project.WorkspaceID, ProjectID: project.ID, RequestKey: pgtype.Text{String: input.RequestKey, Valid: true}})
		if lookupErr == nil {
			var request jumpserver.Request
			if json.Unmarshal(previous.Request, &request) == nil && request == input && previous.RequesterID == parseUUID(originator) {
				return previous, true, nil
			}
			return empty, false, fmt.Errorf("request_key already belongs to a different request")
		}
		if !errors.Is(lookupErr, pgx.ErrNoRows) {
			return empty, false, lookupErr
		}
	}
	if activityID.Valid {
		activity, err := q.GetJumpserverActivity(ctx, db.GetJumpserverActivityParams{WorkspaceID: project.WorkspaceID, ProjectID: project.ID, ID: activityID})
		if err != nil {
			return empty, false, fmt.Errorf("activity not found in project")
		}
		if activity.CompletedAt.Valid {
			return empty, false, fmt.Errorf("reopen the activity before submitting another operation")
		}
	}
	raw, _ := json.Marshal(input)
	op, err := q.CreateJumpserverOperation(ctx, db.CreateJumpserverOperationParams{ID: dbid.NewV7(), WorkspaceID: project.WorkspaceID, ProjectID: project.ID, ConnectionID: connection.ID, ConnectionRevision: connection.Revision, BindingRevision: binding.Revision, ReviewerID: parseUUID(reviewer), RequesterID: parseUUID(originator), Request: raw, Command: command, AuditStatus: auditStatus, ActivityID: activityID, RequestKey: pgtype.Text{String: input.RequestKey, Valid: input.RequestKey != ""}})
	if errors.Is(err, pgx.ErrNoRows) && input.RequestKey != "" {
		op, err = q.GetJumpserverOperationByKey(ctx, db.GetJumpserverOperationByKeyParams{WorkspaceID: project.WorkspaceID, ProjectID: project.ID, RequestKey: pgtype.Text{String: input.RequestKey, Valid: true}})
		var previous jumpserver.Request
		if err == nil && json.Unmarshal(op.Request, &previous) == nil && previous == input && op.RequesterID == parseUUID(originator) {
			return op, true, nil
		}
		return empty, false, fmt.Errorf("request_key already belongs to a different request")
	}
	if err != nil {
		return empty, false, err
	}
	var task db.AgentTaskQueue
	if auditStatus == "pending" {
		task, err = h.TaskService.CreateJumpserverReviewTask(ctx, q, op, jumpserverReviewPrompt(op, project))
		if err != nil {
			return empty, false, err
		}
		err = q.SetJumpserverReviewTask(ctx, db.SetJumpserverReviewTaskParams{WorkspaceID: project.WorkspaceID, ID: op.ID, ReviewTaskID: task.ID})
		if err != nil {
			return empty, false, err
		}
		op.ReviewTaskID = task.ID
	}
	if err = tx.Commit(ctx); err != nil {
		return empty, false, err
	}
	if task.ID.Valid {
		h.TaskService.NotifyTaskEnqueued(ctx, task)
	}
	return op, false, nil
}

func (h *Handler) ListJumpserverActivities(w http.ResponseWriter, r *http.Request) {
	project, ok := h.jumpserverProject(w, r)
	if !ok {
		return
	}
	rows, err := h.Queries.ListJumpserverActivities(r.Context(), db.ListJumpserverActivitiesParams{WorkspaceID: project.WorkspaceID, ProjectID: project.ID})
	if err != nil {
		writeError(w, 500, "failed to load activities")
		return
	}
	writeJSON(w, 200, map[string]any{"activities": rows})
}

func (h *Handler) SaveJumpserverActivity(w http.ResponseWriter, r *http.Request) {
	project, ok := h.jumpserverProject(w, r)
	if !ok {
		return
	}
	var input struct {
		Title        string   `json:"title"`
		Summary      string   `json:"summary"`
		Complete     bool     `json:"complete"`
		OperationIDs []string `json:"operation_ids"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 16384)).Decode(&input) != nil || strings.TrimSpace(input.Title) == "" || len(input.Title) > 240 || len(input.Summary) > 8000 {
		writeError(w, 400, "title and a bounded summary are required")
		return
	}
	actorType, actorID := h.resolveActor(r, r.Header.Get("X-User-ID"), uuidToString(project.WorkspaceID))
	originator := h.invokeOriginatorFromRequest(r, actorType, actorID)
	if originator == "" {
		writeError(w, 403, "originating user required")
		return
	}
	id := chi.URLParam(r, "activityId")
	if id == "" {
		var sessionID pgtype.UUID
		if r.Header.Get("X-Actor-Source") == "task_token" {
			if task, ok := h.taskFromRequestHeader(r); ok {
				sessionID = task.ChatSessionID
			}
		}
		activity, err := h.Queries.CreateJumpserverActivity(r.Context(), db.CreateJumpserverActivityParams{ID: dbid.NewV7(), WorkspaceID: project.WorkspaceID, ProjectID: project.ID, RequesterID: parseUUID(originator), ChatSessionID: sessionID, Title: strings.TrimSpace(input.Title)})
		if err != nil {
			writeError(w, 500, "failed to create activity")
			return
		}
		writeJSON(w, 201, activity)
		return
	}
	activityID, ok := parseUUIDOrBadRequest(w, id, "activity id")
	if !ok {
		return
	}
	tx, err := h.TxStarter.Begin(r.Context())
	if err != nil {
		writeError(w, 500, "failed to update activity")
		return
	}
	defer tx.Rollback(r.Context())
	q := h.Queries.WithTx(tx)
	_, err = q.GetJumpserverActivity(r.Context(), db.GetJumpserverActivityParams{WorkspaceID: project.WorkspaceID, ProjectID: project.ID, ID: activityID})
	if err != nil {
		writeError(w, 404, "activity not found")
		return
	}
	if len(input.OperationIDs) > 0 {
		if len(input.OperationIDs) > 100 {
			writeError(w, 400, "at most 100 historical operations per update")
			return
		}
		ids := make([]pgtype.UUID, 0, len(input.OperationIDs))
		for _, id := range input.OperationIDs {
			parsed, ok := parseUUIDOrBadRequest(w, id, "operation id")
			if !ok {
				return
			}
			ids = append(ids, parsed)
		}
		assigned, err := q.AssignJumpserverActivityOperations(r.Context(), db.AssignJumpserverActivityOperationsParams{WorkspaceID: project.WorkspaceID, ProjectID: project.ID, ActivityID: activityID, OperationIds: ids})
		if err != nil || len(assigned) != len(ids) {
			writeError(w, 409, "some operations are missing or already belong to another activity")
			return
		}
	}
	var completed pgtype.Timestamptz
	if input.Complete {
		operations, err := q.ListJumpserverActivityOperations(r.Context(), db.ListJumpserverActivityOperationsParams{WorkspaceID: project.WorkspaceID, ActivityID: activityID})
		if err != nil {
			writeError(w, 500, "failed to check executions")
			return
		}
		if len(operations) == 0 {
			writeError(w, 409, "activity has no execution evidence")
			return
		}
		for _, op := range operations {
			if op.Status != "succeeded" || (op.AuditStatus != "compliant" && op.AuditStatus != "not_required") {
				writeError(w, 409, "activity has unresolved executions or audits")
				return
			}
		}
		completed = pgtype.Timestamptz{Time: time.Now(), Valid: true}
	}
	activity, err := q.UpdateJumpserverActivity(r.Context(), db.UpdateJumpserverActivityParams{WorkspaceID: project.WorkspaceID, ProjectID: project.ID, ID: activityID, Title: strings.TrimSpace(input.Title), Summary: input.Summary, CompletedAt: completed})
	if err == nil {
		err = tx.Commit(r.Context())
	}
	if err != nil {
		writeError(w, 500, "failed to update activity")
		return
	}
	writeJSON(w, 200, activity)
}

func (h *Handler) GetJumpserverHistory(w http.ResponseWriter, r *http.Request) {
	project, ok := h.jumpserverProject(w, r)
	if !ok {
		return
	}
	zone := time.FixedZone("Asia/Shanghai", 8*60*60)
	day := r.URL.Query().Get("day")
	if day == "" {
		day = time.Now().In(zone).Format("2006-01-02")
	}
	start, err := time.ParseInLocation("2006-01-02", day, zone)
	if err != nil {
		writeError(w, 400, "invalid day")
		return
	}
	operations, err := h.Queries.ListJumpserverDayOperations(r.Context(), db.ListJumpserverDayOperationsParams{WorkspaceID: project.WorkspaceID, ProjectID: project.ID, DayStart: pgtype.Timestamptz{Time: start, Valid: true}, DayEnd: pgtype.Timestamptz{Time: start.AddDate(0, 0, 1), Valid: true}})
	if err != nil {
		writeError(w, 500, "failed to load daily operations")
		return
	}
	activities, err := h.Queries.ListJumpserverActivities(r.Context(), db.ListJumpserverActivitiesParams{WorkspaceID: project.WorkspaceID, ProjectID: project.ID})
	if err != nil {
		writeError(w, 500, "failed to load activities")
		return
	}
	for i := range operations {
		operations[i] = h.settleJumpserverReview(r.Context(), operations[i])
	}
	writeJSON(w, 200, map[string]any{"day": day, "timezone": "Asia/Shanghai", "activities": activities, "operations": operations})
}

func (h *Handler) settleJumpserverReview(ctx context.Context, operation db.JumpserverOperation) db.JumpserverOperation {
	if operation.Status != "pending_review" {
		return operation
	}
	reason := ""
	if time.Since(operation.CreatedAt.Time) > 15*time.Minute {
		reason = "Review expired; inspect the original operation and submit a new request only if still needed"
	}
	if operation.ReviewTaskID.Valid {
		task, err := h.Queries.GetAgentTask(ctx, operation.ReviewTaskID)
		if err == nil && slices.Contains([]string{"completed", "failed", "cancelled"}, task.Status) {
			reason = "Review agent finished without a decision; inspect the review runtime and its execution record"
		}
	}
	if reason == "" {
		return operation
	}
	updated, err := h.Queries.ClaimJumpserverOperation(ctx, db.ClaimJumpserverOperationParams{WorkspaceID: operation.WorkspaceID, ID: operation.ID, Status: "blocked", ReviewReason: reason})
	if err == nil {
		return updated
	}
	return operation
}
