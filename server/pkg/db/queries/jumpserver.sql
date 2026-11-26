-- name: ListJumpserverConnections :many
SELECT id, workspace_id, name, base_url, org_id, ops_user_id, audit_user_id, revision, created_at
FROM jumpserver_connection WHERE workspace_id = $1 ORDER BY created_at;

-- name: GetJumpserverConnection :one
SELECT * FROM jumpserver_connection WHERE workspace_id = $1 AND id = $2;

-- name: CreateJumpserverConnection :one
INSERT INTO jumpserver_connection (id, workspace_id, name, base_url, org_id, ops_user_id, audit_user_id, secret_enc, wrapped_key)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9) RETURNING id;

-- name: UpdateJumpserverConnection :one
UPDATE jumpserver_connection SET name=$3, base_url=$4, org_id=$5, ops_user_id=$6, audit_user_id=$7,
secret_enc=$8, wrapped_key=$9, revision=revision+1
WHERE workspace_id=$1 AND id=$2 AND revision=sqlc.arg(expected_revision) RETURNING id;

-- name: GetJumpserverBinding :one
SELECT * FROM jumpserver_binding WHERE workspace_id=$1 AND project_id=$2;

-- name: SaveJumpserverBinding :one
INSERT INTO jumpserver_binding (workspace_id, project_id, connection_id, config)
SELECT $1,$2,$3,$4 WHERE sqlc.arg(expected_revision)::bigint=0
ON CONFLICT (project_id) DO NOTHING RETURNING *;

-- name: UpdateJumpserverBinding :one
UPDATE jumpserver_binding SET connection_id=$3, config=$4, revision=revision+1
WHERE workspace_id=$1 AND project_id=$2 AND revision=sqlc.arg(expected_revision) RETURNING *;

-- name: CreateJumpserverOperation :one
INSERT INTO jumpserver_operation (id, workspace_id, project_id, connection_id, connection_revision, binding_revision, reviewer_id, requester_id, request, command, audit_status, activity_id, request_key)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)
ON CONFLICT (workspace_id, project_id, request_key) WHERE request_key IS NOT NULL DO NOTHING RETURNING *;

-- name: SetJumpserverReviewIssue :exec
UPDATE jumpserver_operation SET review_issue_id=$3 WHERE workspace_id=$1 AND id=$2;

-- name: ListJumpserverOperations :many
SELECT * FROM jumpserver_operation WHERE workspace_id=$1 AND project_id=$2 ORDER BY created_at DESC LIMIT 100;

-- name: GetJumpserverOperation :one
SELECT * FROM jumpserver_operation WHERE workspace_id=$1 AND id=$2;

-- name: ClaimJumpserverOperation :one
UPDATE jumpserver_operation SET status=$3, review_reason=$4, updated_at=now()
WHERE workspace_id=$1 AND id=$2 AND status='pending_review' RETURNING *;

-- name: UpdateJumpserverExecution :one
UPDATE jumpserver_operation SET status=$3, execution_id=$4, output=$5, truncated=$6, error=$7, updated_at=now()
WHERE workspace_id=$1 AND id=$2 AND status=sqlc.arg(expected_status) RETURNING *;

-- name: SetJumpserverAuditRecord :one
UPDATE jumpserver_operation SET audit_record=$3, updated_at=now()
WHERE workspace_id=$1 AND id=$2 AND audit_record IS NULL AND audit_status IN ('pending', 'not_required') RETURNING *;

-- name: SetJumpserverAuditDecision :one
UPDATE jumpserver_operation SET audit_status=$3, audit_reason=$4, updated_at=now()
WHERE workspace_id=$1 AND id=$2 AND audit_record IS NOT NULL AND audit_status='pending' RETURNING *;

-- name: DeleteProjectJumpserver :exec
WITH activities AS (DELETE FROM jumpserver_activity WHERE workspace_id=$1 AND project_id=$2),
operations AS (DELETE FROM jumpserver_operation WHERE jumpserver_operation.workspace_id=$1 AND jumpserver_operation.project_id=$2)
DELETE FROM jumpserver_binding WHERE jumpserver_binding.workspace_id=$1 AND jumpserver_binding.project_id=$2;

-- name: DeleteWorkspaceJumpserver :exec
WITH activities AS (DELETE FROM jumpserver_activity WHERE workspace_id=$1),
operations AS (DELETE FROM jumpserver_operation WHERE jumpserver_operation.workspace_id=$1),
bindings AS (DELETE FROM jumpserver_binding WHERE jumpserver_binding.workspace_id=$1)
DELETE FROM jumpserver_connection WHERE jumpserver_connection.workspace_id=$1;

-- name: CreateJumpserverActivity :one
INSERT INTO jumpserver_activity (id, workspace_id, project_id, requester_id, chat_session_id, title)
VALUES ($1,$2,$3,$4,$5,$6) RETURNING *;

-- name: GetJumpserverActivity :one
SELECT * FROM jumpserver_activity WHERE workspace_id=$1 AND project_id=$2 AND id=$3 FOR UPDATE;

-- name: ListJumpserverActivities :many
SELECT * FROM jumpserver_activity WHERE workspace_id=$1 AND project_id=$2 ORDER BY updated_at DESC;

-- name: UpdateJumpserverActivity :one
UPDATE jumpserver_activity SET title=$4, summary=$5, completed_at=$6, updated_at=now()
WHERE workspace_id=$1 AND project_id=$2 AND id=$3 RETURNING *;

-- name: ListJumpserverActivityOperations :many
SELECT * FROM jumpserver_operation WHERE workspace_id=$1 AND activity_id=$2 ORDER BY created_at;

-- name: ListJumpserverDayOperations :many
SELECT * FROM jumpserver_operation WHERE workspace_id=$1 AND project_id=$2
AND created_at >= sqlc.arg(day_start) AND created_at < sqlc.arg(day_end) ORDER BY created_at;

-- name: GetJumpserverOperationByKey :one
SELECT * FROM jumpserver_operation WHERE workspace_id=$1 AND project_id=$2 AND request_key=$3;

-- name: SetJumpserverReviewTask :exec
UPDATE jumpserver_operation SET review_task_id=$3 WHERE workspace_id=$1 AND id=$2;

-- name: AssignJumpserverActivityOperations :many
UPDATE jumpserver_operation SET activity_id=$3
WHERE workspace_id=$1 AND project_id=$2 AND id=ANY(sqlc.arg(operation_ids)::uuid[])
AND (activity_id IS NULL OR activity_id=$3) RETURNING id;
