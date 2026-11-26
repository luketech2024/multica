package service

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/multica-ai/multica/server/internal/attribution"
	"github.com/multica-ai/multica/server/internal/util"
	db "github.com/multica-ai/multica/server/pkg/db/generated"
	"github.com/multica-ai/multica/server/pkg/dbid"
)

const JumpserverReviewContextType = "jumpserver_review"

type JumpserverReviewContext struct {
	Type        string `json:"type"`
	WorkspaceID string `json:"workspace_id"`
	ProjectID   string `json:"project_id"`
	OperationID string `json:"operation_id"`
	Prompt      string `json:"prompt"`
}

// CreateJumpserverReviewTask participates in the caller's transaction. Notify after commit.
func (s *TaskService) CreateJumpserverReviewTask(ctx context.Context, q *db.Queries, operation db.JumpserverOperation, prompt string) (db.AgentTaskQueue, error) {
	agent, err := q.GetAgent(ctx, operation.ReviewerID)
	if err != nil || agent.ArchivedAt.Valid || !agent.RuntimeID.Valid || agent.WorkspaceID != operation.WorkspaceID {
		return db.AgentTaskQueue{}, fmt.Errorf("reviewer is unavailable")
	}
	payload, err := json.Marshal(JumpserverReviewContext{Type: JumpserverReviewContextType, WorkspaceID: util.UUIDToString(operation.WorkspaceID), ProjectID: util.UUIDToString(operation.ProjectID), OperationID: util.UUIDToString(operation.ID), Prompt: prompt})
	if err != nil {
		return db.AgentTaskQueue{}, err
	}
	attr := attribution.DirectHumanRun(operation.RequesterID, "", pgtype.UUID{})
	source, _, kind, ref := attributionCreateParams(attr)
	return q.CreateQuickCreateTask(ctx, db.CreateQuickCreateTaskParams{
		ID: dbid.NewV7(), AgentID: agent.ID, RuntimeID: agent.RuntimeID, Priority: priorityToInt("high"), Context: payload,
		OriginatorUserID: operation.RequesterID, AccountableUserID: operation.RequesterID,
		OriginatorSource: source, TriggerEvidenceKind: kind, TriggerEvidenceRefID: ref,
	})
}
