package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/gorilla/websocket"
	"github.com/multica-ai/multica/server/internal/jumpserver"
	"github.com/multica-ai/multica/server/internal/testutil"
	"github.com/multica-ai/multica/server/internal/util/secretbox"
	db "github.com/multica-ai/multica/server/pkg/db/generated"
)

type jumpserverFixture struct {
	handler      *Handler
	connection   db.ListJumpserverConnectionsRow
	project      string
	reviewer     string
	config       jumpserver.Config
	jobs         atomic.Int32
	auditReads   atomic.Int32
	auditOutputs atomic.Int32
}

func newJumpserverFixture(t *testing.T) *jumpserverFixture {
	t.Helper()
	if testHandler == nil {
		t.Skip("database unavailable")
	}
	h := *testHandler
	h.WorkbenchSecretBox, _ = secretbox.New(bytes.Repeat([]byte{7}, 32))
	f := &jumpserverFixture{handler: &h, project: dbfx.Project(t, "JumpServer project")}
	f.reviewer = dbfx.Agent(t, "JumpServer reviewer", handlerTestRuntimeID(t))
	f.config = jumpserver.Config{ReviewerID: f.reviewer, Targets: []jumpserver.Target{{AssetID: "00000000-0000-0000-0000-000000000005", Account: "app"}}, Operations: []string{"logs", "deploy"}, DeployScript: "/opt/app/deploy.sh", HealthScript: "/opt/app/check.sh", LogFiles: []string{"/var/log/app.log"}, MaxLines: 100, MaxBytes: 1024}
	const executionID = "00000000-0000-0000-0000-000000000009"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		audit := strings.Contains(r.Header.Get("Authorization"), `keyId="00000000-0000-0000-0000-000000000002"`)
		switch r.URL.Path {
		case "/api/v1/perms/users/self/assets/":
			if audit {
				t.Error("audit key used for asset lookup")
			}
			_ = json.NewEncoder(w).Encode(jumpserver.AssetPage{Count: 1, Results: []jumpserver.Asset{{ID: f.config.Targets[0].AssetID, Name: "App", Address: "10.0.0.1"}}})
		case "/api/v1/perms/users/self/assets/00000000-0000-0000-0000-000000000005/":
			if audit {
				t.Error("audit key used for account lookup")
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"id": f.config.Targets[0].AssetID, "name": "App", "address": "10.0.0.1", "permed_accounts": []jumpserver.AssetAccount{{Name: "App", Username: "app"}}})
		case "/api/v1/users/profile/permissions/":
			id := "ops-user"
			perms := []string{"ops.add_job", "ops.view_jobexecution"}
			if audit {
				id = "audit-user"
				perms = []string{"audits.view_joblog", "ops.add_job", "ops.change_job", "ops.delete_job", "terminal.connect_terminal", "authentication.add_accesskey"}
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"id": id, "perms": perms})
		case "/api/v1/ops/jobs/":
			if audit {
				t.Error("audit key was used to execute")
			}
			f.jobs.Add(1)
			var payload map[string]any
			_ = json.NewDecoder(r.Body).Decode(&payload)
			if payload["runas"] != "app" || payload["runas_policy"] != "skip" {
				t.Error("unexpected target account")
			}
			_ = json.NewEncoder(w).Encode(map[string]string{"task_id": executionID})
		case "/api/v1/ops/job-executions/" + executionID + "/":
			if audit {
				t.Error("audit account used for execution status")
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"id": executionID, "is_finished": true, "is_success": true})
		case "/api/v1/audits/job-logs/" + executionID + "/":
			if !audit {
				t.Error("operations key used for audit")
			}
			f.auditReads.Add(1)
			_ = json.NewEncoder(w).Encode(map[string]any{"id": executionID, "is_finished": true, "is_success": true, "material": "approved material"})
		case "/ws/ops/tasks/log/":
			if audit {
				f.auditOutputs.Add(1)
			}
			upgrader := websocket.Upgrader{}
			connection, err := upgrader.Upgrade(w, r, nil)
			if err != nil {
				return
			}
			defer connection.Close()
			var request map[string]string
			_ = connection.ReadJSON(&request)
			_ = connection.WriteJSON(map[string]string{"task": executionID, "message": "application output\n\x00\x00\x00\x00\x00"})
		default:
			t.Errorf("unexpected upstream path %s", r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	input := map[string]any{"name": "Test instance", "base_url": server.URL, "org_id": "00000000-0000-0000-0000-000000000002", "credentials": jumpserver.Credentials{Ops: jumpserver.Key{ID: "00000000-0000-0000-0000-000000000001", Secret: "operations-secret"}, Audit: jumpserver.Key{ID: "00000000-0000-0000-0000-000000000002", Secret: "audit-secret"}}}
	recorder := httptest.NewRecorder()
	h.SaveJumpserverConnection(recorder, newRequest("POST", "/api/jumpserver/connections", input))
	if recorder.Code != 200 {
		t.Fatalf("save connection %d %s", recorder.Code, recorder.Body)
	}
	if strings.Contains(recorder.Body.String(), "operations-secret") || strings.Contains(recorder.Body.String(), "audit-secret") || strings.Contains(recorder.Body.String(), "secret_enc") {
		t.Fatal("credentials were exposed")
	}
	var list struct {
		Connections []db.ListJumpserverConnectionsRow `json:"connections"`
	}
	if json.Unmarshal(recorder.Body.Bytes(), &list) != nil {
		t.Fatal("invalid connection response")
	}
	for _, row := range list.Connections {
		if row.BaseUrl == server.URL {
			f.connection = row
		}
	}
	if !f.connection.ID.Valid {
		t.Fatal("connection not saved")
	}
	t.Cleanup(func() {
		_, _ = testPool.Exec(context.Background(), "DELETE FROM jumpserver_operation WHERE project_id=$1", f.project)
		_, _ = testPool.Exec(context.Background(), "DELETE FROM jumpserver_activity WHERE project_id=$1", f.project)
		_, _ = testPool.Exec(context.Background(), "DELETE FROM jumpserver_binding WHERE project_id=$1", f.project)
		_, _ = testPool.Exec(context.Background(), "DELETE FROM jumpserver_connection WHERE id=$1", f.connection.ID)
	})
	testutil.Call(t, h.SaveJumpserverBinding, testutil.WithURLParams(newRequest("PUT", "/", map[string]any{"connection_id": uuidToString(f.connection.ID), "config": f.config, "expected_revision": 0}), "id", f.project)).Want(200)
	return f
}

func (f *jumpserverFixture) operation(t *testing.T) string {
	t.Helper()
	request := jumpserver.Request{AssetID: f.config.Targets[0].AssetID, Account: "app", Type: "deploy", Version: "v1"}
	command, err := f.config.Command(request)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(request)
	return dbfx.Insert(t, "jumpserver_operation", testutil.Cols{"id": testutil.Raw("gen_random_uuid()"), "workspace_id": testWorkspaceID, "project_id": f.project, "connection_id": f.connection.ID, "connection_revision": int64(1), "binding_revision": int64(1), "reviewer_id": f.reviewer, "requester_id": testUserID, "request": raw, "command": command})
}

func (f *jumpserverFixture) reviewRequest(id string, allow bool) *http.Request {
	request := testutil.WithURLParams(newRequest("POST", "/", map[string]any{"allow": allow, "reason": "scope checked"}), "operationId", id)
	request.Header.Set("X-Actor-Source", "task_token")
	request.Header.Set("X-Agent-ID", f.reviewer)
	return request
}

func TestJumpserverSubmitRejectsSelfReview(t *testing.T) {
	f := newJumpserverFixture(t)
	taskID := dbfx.Task(t, f.reviewer, testutil.Cols{"status": "running", "runtime_id": handlerTestRuntimeID(t), "originator_user_id": testUserID, "accountable_user_id": testUserID})
	request := testutil.WithURLParams(newRequest("POST", "/", jumpserver.Request{AssetID: f.config.Targets[0].AssetID, Account: "app", Type: "deploy", Command: "reboot"}), "id", f.project)
	request.Header.Set("X-Actor-Source", "task_token")
	request.Header.Set("X-Agent-ID", f.reviewer)
	request.Header.Set("X-Task-ID", taskID)
	var response map[string]string
	testutil.Call(t, f.handler.CreateJumpserverOperation, request).Want(403).JSON(&response)
	if response["code"] != "jumpserver_self_review" || f.jobs.Load() != 0 {
		t.Fatalf("expected self-review refusal before execution, got %v", response)
	}
}

func TestJumpserverExecutionAndAudit(t *testing.T) {
	f := newJumpserverFixture(t)
	id := f.operation(t)
	var operation db.JumpserverOperation
	testutil.Call(t, f.handler.ReviewJumpserverOperation, f.reviewRequest(id, true)).Want(200).JSON(&operation)
	if operation.Status != "running" || operation.ExecutionID == "" || f.jobs.Load() != 1 {
		t.Fatalf("operation was not executed: %+v", operation)
	}
	testutil.Call(t, f.handler.ReviewJumpserverOperation, f.reviewRequest(id, true)).Want(409)
	if f.jobs.Load() != 1 {
		t.Fatal("review replay executed twice")
	}
	testutil.Call(t, f.handler.RefreshJumpserverOperation, testutil.WithURLParams(newRequest("POST", "/", nil), "operationId", id)).Want(200).JSON(&operation)
	if operation.Status != "succeeded" || operation.Output != "application output\n" {
		t.Fatalf("result not returned: %+v", operation)
	}
	testutil.Call(t, f.handler.AuditJumpserverOperation, testutil.WithURLParams(newRequest("POST", "/", nil), "operationId", id)).Want(200).JSON(&operation)
	if len(operation.AuditRecord) == 0 || f.auditReads.Load() != 1 || f.auditOutputs.Load() != 1 {
		t.Fatal("audit key did not read audit records and output")
	}
	attest := testutil.WithURLParams(newRequest("POST", "/", map[string]string{"status": "compliant", "reason": "verified execution and output"}), "operationId", id)
	testutil.Call(t, f.handler.AttestJumpserverOperation, attest).Want(403)
	attest = testutil.WithURLParams(newRequest("POST", "/", map[string]string{"status": "compliant", "reason": "verified execution and output"}), "operationId", id)
	attest.Header.Set("X-Actor-Source", "task_token")
	attest.Header.Set("X-Agent-ID", f.reviewer)
	testutil.Call(t, f.handler.AttestJumpserverOperation, attest).Want(200).JSON(&operation)
	if operation.AuditStatus != "compliant" {
		t.Fatal("audit decision missing")
	}
	testutil.Call(t, f.handler.AuditJumpserverOperation, testutil.WithURLParams(newRequest("POST", "/", nil), "operationId", id)).Want(200).JSON(&operation)
	if operation.AuditStatus != "compliant" || f.auditReads.Load() != 1 || f.auditOutputs.Load() != 1 {
		t.Fatal("repeated audit must preserve the attested materials")
	}
}

func TestJumpserverConversationalLogsWithoutConfiguredPaths(t *testing.T) {
	f := newJumpserverFixture(t)
	f.config.LogFiles = nil
	f.config.DeployScript = ""
	f.config.HealthScript = ""
	testutil.Call(t, f.handler.SaveJumpserverBinding, testutil.WithURLParams(newRequest("PUT", "/", map[string]any{"connection_id": uuidToString(f.connection.ID), "config": f.config, "expected_revision": 1}), "id", f.project)).Want(200)
	opsAgent := dbfx.Agent(t, "Operations chat", handlerTestRuntimeID(t))
	opsTask := dbfx.Task(t, opsAgent, testutil.Cols{"status": "running", "runtime_id": handlerTestRuntimeID(t), "originator_user_id": testUserID, "accountable_user_id": testUserID})
	request := testutil.WithURLParams(newRequest("POST", "/", jumpserver.Request{AssetID: f.config.Targets[0].AssetID, Account: "app", Type: "logs", Command: "find /srv/app -maxdepth 3 -name '*.log' -type f"}), "id", f.project)
	request.Header.Set("X-Actor-Source", "task_token")
	request.Header.Set("X-Agent-ID", opsAgent)
	request.Header.Set("X-Task-ID", opsTask)
	var operation db.JumpserverOperation
	testutil.Call(t, f.handler.CreateJumpserverOperation, request).Want(201).JSON(&operation)
	if operation.Status != "running" || operation.ReviewIssueID.Valid || operation.AuditStatus != "not_required" || f.jobs.Load() != 1 {
		t.Fatalf("read-only diagnostic did not execute directly: %+v", operation)
	}
	if !strings.Contains(operation.Command, "find /srv/app") {
		t.Fatal("agent command missing from review")
	}
	id := uuidToString(operation.ID)
	testutil.Call(t, f.handler.ReviewJumpserverOperation, f.reviewRequest(id, true)).Want(409)
	testutil.Call(t, f.handler.RefreshJumpserverOperation, testutil.WithURLParams(newRequest("POST", "/", nil), "operationId", id)).Want(200).JSON(&operation)
	if operation.Status != "succeeded" || operation.Output != "application output\n" {
		t.Fatal("conversation could not retrieve execution output")
	}
}

func TestJumpserverDatabaseProbeWithLogsPermissionAndUnavailableReviewer(t *testing.T) {
	f := newJumpserverFixture(t)
	f.config.Operations = []string{"logs"}
	testutil.Call(t, f.handler.SaveJumpserverBinding, testutil.WithURLParams(newRequest("PUT", "/", map[string]any{"connection_id": uuidToString(f.connection.ID), "config": f.config, "expected_revision": 1}), "id", f.project)).Want(200)
	dbfx.Exec(t, "UPDATE agent SET archived_at=now() WHERE id=$1", f.reviewer)
	request := testutil.WithURLParams(newRequest("POST", "/", jumpserver.Request{AssetID: f.config.Targets[0].AssetID, Account: "app", Type: "logs", Command: "docker exec -u postgres starai-postgres-1 psql -U starai -d starai -tAc 'select 1'"}), "id", f.project)
	var operation db.JumpserverOperation
	testutil.Call(t, f.handler.CreateJumpserverOperation, request).Want(201).JSON(&operation)
	if operation.Status != "running" || operation.ReviewIssueID.Valid || operation.AuditStatus != "not_required" || f.jobs.Load() != 1 {
		t.Fatalf("database probe was blocked by reviewer or logs scope: %+v", operation)
	}
	id := uuidToString(operation.ID)
	testutil.Call(t, f.handler.RefreshJumpserverOperation, testutil.WithURLParams(newRequest("POST", "/", nil), "operationId", id)).Want(200)
	testutil.Call(t, f.handler.AuditJumpserverOperation, testutil.WithURLParams(newRequest("POST", "/", nil), "operationId", id)).Want(200).JSON(&operation)
	if len(operation.AuditRecord) == 0 || operation.AuditStatus != "not_required" || f.jobs.Load() != 1 {
		t.Fatal("diagnostic evidence must remain retrievable without an agent decision or re-execution")
	}
}

func TestJumpserverRejectionAndStaleApprovalNeverSend(t *testing.T) {
	f := newJumpserverFixture(t)
	testutil.Call(t, f.handler.ReviewJumpserverOperation, f.reviewRequest(f.operation(t), false)).Want(200)
	stale := f.operation(t)
	dbfx.Exec(t, "UPDATE jumpserver_binding SET revision=revision+1 WHERE project_id=$1", f.project)
	var operation db.JumpserverOperation
	testutil.Call(t, f.handler.ReviewJumpserverOperation, f.reviewRequest(stale, true)).Want(200).JSON(&operation)
	if operation.Status != "blocked" || f.jobs.Load() != 0 {
		t.Fatal("stale approval was sent")
	}
	request := testutil.WithURLParams(newRequest("POST", "/", map[string]any{"asset_id": f.config.Targets[0].AssetID, "account": "root", "type": "deploy", "version": "v1"}), "id", f.project)
	testutil.Call(t, f.handler.CreateJumpserverOperation, request).Want(403)
	if f.jobs.Load() != 0 {
		t.Fatal("unauthorized account reached JumpServer")
	}
}

func TestJumpserverReviewerIdentityAndExpiry(t *testing.T) {
	f := newJumpserverFixture(t)
	id := f.operation(t)
	request := f.reviewRequest(id, true)
	request.Header.Del("X-Agent-ID")
	request.Header.Del("X-Actor-Source")
	testutil.Call(t, f.handler.ReviewJumpserverOperation, request).Want(403)
	request = f.reviewRequest(id, true)
	request.Header.Del("X-Actor-Source")
	request.Header.Set("X-Task-ID", dbfx.Task(t, f.reviewer, testutil.Cols{"runtime_id": handlerTestRuntimeID(t)}))
	testutil.Call(t, f.handler.ReviewJumpserverOperation, request).Want(403)
	request = f.reviewRequest(id, true)
	request.Header.Set("X-Agent-ID", "00000000-0000-0000-0000-000000000099")
	testutil.Call(t, f.handler.ReviewJumpserverOperation, request).Want(403)
	dbfx.Exec(t, "UPDATE jumpserver_operation SET created_at=now()-interval '20 minutes' WHERE id=$1", id)
	var operation db.JumpserverOperation
	testutil.Call(t, f.handler.ReviewJumpserverOperation, f.reviewRequest(id, true)).Want(200).JSON(&operation)
	if operation.Status != "blocked" || f.jobs.Load() != 0 {
		t.Fatal("expired approval executed")
	}
}

func TestJumpserverHighRiskRequestCreatesReviewTask(t *testing.T) {
	f := newJumpserverFixture(t)
	var operation db.JumpserverOperation
	request := testutil.WithURLParams(newRequest("POST", "/", jumpserver.Request{AssetID: f.config.Targets[0].AssetID, Account: "app", Type: "deploy", Command: "docker restart postgres"}), "id", f.project)
	testutil.Call(t, f.handler.CreateJumpserverOperation, request).Want(201).JSON(&operation)
	if operation.Status != "pending_review" || operation.ReviewIssueID.Valid || !operation.ReviewTaskID.Valid || f.jobs.Load() != 0 {
		t.Fatalf("review was not scheduled before execution: %+v", operation)
	}
	var assigned string
	dbfx.QueryRow(t, "SELECT agent_id FROM agent_task_queue WHERE id=$1 AND issue_id IS NULL", operation.ReviewTaskID).Scan(&assigned)
	if assigned != f.reviewer {
		t.Fatalf("review assigned to %s", assigned)
	}
	task, err := f.handler.Queries.GetAgentTask(context.Background(), operation.ReviewTaskID)
	if err != nil {
		t.Fatal(err)
	}
	if got := f.handler.TaskService.ResolveTaskWorkspaceID(context.Background(), task); got != testWorkspaceID {
		t.Fatalf("review workspace=%s", got)
	}
	runtime, err := f.handler.Queries.GetAgentRuntime(context.Background(), task.RuntimeID)
	if err != nil {
		t.Fatal(err)
	}
	claim := newRequest("POST", "/", nil)
	claim.Header.Set("X-Client-Capabilities", "jumpserver_review_v1")
	response, _, _, _, _, failure := f.handler.buildClaimedTaskResponse(claim, &task, runtime, uuidToString(runtime.ID), testWorkspaceID)
	if failure != nil {
		t.Fatalf("review claim failed: %+v", failure)
	}
	if response.OperationReviewPrompt == "" || response.IssueID != "" {
		t.Fatal("review dispatch lost standalone prompt")
	}

	t.Cleanup(func() {
		_, _ = testPool.Exec(context.Background(), "DELETE FROM agent_task_queue WHERE id=$1", operation.ReviewTaskID)
	})
}

func TestJumpserverConnectionIdentityAndWorkspaceIsolation(t *testing.T) {
	f := newJumpserverFixture(t)
	input := map[string]any{"name": "Invalid shared identity", "base_url": f.connection.BaseUrl, "org_id": f.connection.OrgID, "credentials": jumpserver.Credentials{Ops: jumpserver.Key{ID: "00000000-0000-0000-0000-000000000001", Secret: "secret"}, Audit: jumpserver.Key{ID: "00000000-0000-0000-0000-000000000001", Secret: "secret"}}}
	testutil.Call(t, f.handler.SaveJumpserverConnection, newRequest("POST", "/", input)).Want(400)
	member := dbfx.User(t, "JumpServer member", "jumpserver-member@example.test")
	dbfx.Member(t, testWorkspaceID, member, "member")
	request := newRequest("POST", "/", input)
	request.Header.Set("X-User-ID", member)
	testutil.Call(t, f.handler.SaveJumpserverConnection, request).Want(403)
	workspace := dbfx.Workspace(t, "Other JumpServer workspace", "jumpserver-other-workspace")
	dbfx.Member(t, workspace, testUserID, "owner")
	request = testutil.WithURLParams(newRequest("GET", "/", nil), "operationId", f.operation(t))
	request.Header.Set("X-Workspace-ID", workspace)
	testutil.Call(t, f.handler.GetJumpserverOperation, request).Want(404)
}

func TestJumpserverResponsesExposeJSONObjects(t *testing.T) {
	f := newJumpserverFixture(t)
	recorder := httptest.NewRecorder()
	f.handler.GetJumpserverBinding(recorder, testutil.WithURLParams(newRequest("GET", "/", nil), "id", f.project))
	var response struct {
		Binding struct {
			Config map[string]any `json:"config"`
		} `json:"binding"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil || response.Binding.Config["reviewer_id"] != f.reviewer {
		t.Fatalf("binding config must be an object: %s", recorder.Body)
	}
	recorder = httptest.NewRecorder()
	f.handler.GetJumpserverOperation(recorder, testutil.WithURLParams(newRequest("GET", "/", nil), "operationId", f.operation(t)))
	var operation struct {
		Request map[string]any `json:"request"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &operation); err != nil || operation.Request["type"] != "deploy" {
		t.Fatalf("operation request must be an object: %s", recorder.Body)
	}
}

func TestJumpserverActivityGroupsExecutionsAndPreservesRetries(t *testing.T) {
	f := newJumpserverFixture(t)
	var activity db.JumpserverActivity
	testutil.Call(t, f.handler.SaveJumpserverActivity, testutil.WithURLParams(newRequest("POST", "/", map[string]any{"title": "Database diagnosis"}), "id", f.project)).Want(201).JSON(&activity)
	request := jumpserver.Request{AssetID: f.config.Targets[0].AssetID, Account: "app", Type: "logs", Command: "hostname", ActivityID: uuidToString(activity.ID), RequestKey: "diagnosis-hostname"}
	var op db.JumpserverOperation
	submit := func(input jumpserver.Request) *http.Request {
		return testutil.WithURLParams(newRequest("POST", "/", input), "id", f.project)
	}
	testutil.Call(t, f.handler.CreateJumpserverOperation, submit(request)).Want(201).JSON(&op)
	var repeated db.JumpserverOperation
	testutil.Call(t, f.handler.CreateJumpserverOperation, submit(request)).Want(200).JSON(&repeated)
	if repeated.ID != op.ID || f.jobs.Load() != 1 || op.ActivityID != activity.ID {
		t.Fatal("retry did not preserve the operation")
	}
	changed := request
	changed.Command = "uptime"
	testutil.Call(t, f.handler.CreateJumpserverOperation, submit(changed)).Want(409)
	update := func(complete bool) *http.Request {
		return testutil.WithURLParams(newRequest("POST", "/", map[string]any{"title": "Database diagnosis", "summary": "Host identified", "complete": complete}), "id", f.project, "activityId", uuidToString(activity.ID))
	}
	testutil.Call(t, f.handler.SaveJumpserverActivity, update(true)).Want(409)
	testutil.Call(t, f.handler.RefreshJumpserverOperation, testutil.WithURLParams(newRequest("POST", "/", nil), "operationId", uuidToString(op.ID))).Want(200)
	testutil.Call(t, f.handler.SaveJumpserverActivity, update(true)).Want(200)
	testutil.Call(t, f.handler.CreateJumpserverOperation, submit(request)).Want(200)
	changed.RequestKey = "next-command"
	testutil.Call(t, f.handler.CreateJumpserverOperation, submit(changed)).Want(409)
	testutil.Call(t, f.handler.SaveJumpserverActivity, update(false)).Want(200)
	testutil.Call(t, f.handler.CreateJumpserverOperation, submit(changed)).Want(201)
	var history struct {
		Activities []db.JumpserverActivity  `json:"activities"`
		Operations []db.JumpserverOperation `json:"operations"`
	}
	testutil.Call(t, f.handler.GetJumpserverHistory, testutil.WithURLParams(newRequest("GET", "/", nil), "id", f.project)).Want(200).JSON(&history)
	if len(history.Activities) != 1 || len(history.Operations) != 2 {
		t.Fatalf("unexpected history: %+v", history)
	}
	dbfx.Exec(t, "UPDATE jumpserver_operation SET created_at='2026-11-25 15:59:59+00' WHERE id=$1", op.ID)
	dbfx.Exec(t, "UPDATE jumpserver_operation SET created_at='2026-11-25 16:00:00+00' WHERE activity_id=$1 AND id<>$2", activity.ID, op.ID)
	for _, day := range []string{"2026-11-25", "2026-11-26"} {
		testutil.Call(t, f.handler.GetJumpserverHistory, testutil.WithURLParams(newRequest("GET", "/?day="+day, nil), "id", f.project)).Want(200).JSON(&history)
		if len(history.Operations) != 1 || history.Operations[0].ActivityID != activity.ID {
			t.Fatalf("cross-day grouping failed: %+v", history)
		}
	}
	other := dbfx.Project(t, "Other project")
	testutil.Call(t, f.handler.SaveJumpserverActivity, testutil.WithURLParams(newRequest("POST", "/", map[string]any{"title": "wrong project"}), "id", other, "activityId", uuidToString(activity.ID))).Want(404)
	testutil.Call(t, f.handler.GetJumpserverHistory, testutil.WithURLParams(newRequest("GET", "/?day=invalid", nil), "id", f.project)).Want(400)
}

func TestJumpserverHistoricalReviewIsRetainedOutsideProjectBoard(t *testing.T) {
	f := newJumpserverFixture(t)
	legacy := dbfx.Issue(t, "JumpServer historical review")
	ordinary := dbfx.Issue(t, "Release application")
	dbfx.Exec(t, "UPDATE issue SET project_id=$1 WHERE id IN ($2,$3)", f.project, legacy, ordinary)
	dbfx.Exec(t, `UPDATE issue SET metadata='{"jumpserver_internal_review":true}'::jsonb WHERE id=$1`, legacy)
	for _, suffix := range []string{"", "&open_only=true"} {
		var response struct {
			Issues []IssueResponse `json:"issues"`
			Total  int             `json:"total"`
		}
		testutil.Call(t, f.handler.ListIssues, newRequest("GET", "/api/issues?project_id="+f.project+suffix, nil)).Want(200).JSON(&response)
		if response.Total != 1 || len(response.Issues) != 1 || response.Issues[0].ID != ordinary {
			t.Fatalf("internal review leaked into board: %+v", response)
		}
	}
	query := map[string]any{"scope": map[string]any{"kind": "project", "project_id": f.project}, "filters": map[string]any{}, "sort": map[string]any{"field": "updated_at", "direction": "desc"}}
	var facets issueTableFacetsResponse
	testutil.Call(t, f.handler.ListIssueTableFacets, newRequest("POST", "/", map[string]any{"query": query, "facets": []map[string]string{{"kind": "status"}}, "include_total": true})).Want(200).JSON(&facets)
	if facets.Total != 1 {
		t.Fatalf("metrics include internal review: %+v", facets)
	}
	var rows issueTableRowsResponse
	testutil.Call(t, f.handler.ListIssueTableRows, newRequest("POST", "/", map[string]any{"query": query, "group": map[string]string{"kind": "none"}})).Want(200).JSON(&rows)
	if rows.Total != 1 || len(rows.Rows) != 1 || rows.Rows[0].Issue.ID != ordinary {
		t.Fatalf("table includes internal review: %+v", rows)
	}
	testutil.Call(t, f.handler.GetIssue, testutil.WithURLParams(newRequest("GET", "/", nil), "id", legacy)).Want(200)
}
