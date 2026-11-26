package handler

import (
	"context"
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/multica-ai/multica/server/internal/testutil"
)

func TestOneSpecRetirementNewWorkspaceDoesNotSeedRoles(t *testing.T) {
	var ws WorkspaceResponse
	testutil.Call(t, testHandler.CreateWorkspace, newRequest("POST", "/", map[string]any{"name": "Skill workspace", "slug": "skills-" + uuid.NewString()})).Want(201).JSON(&ws)
	t.Cleanup(func() { _, _ = testPool.Exec(context.Background(), `DELETE FROM workspace WHERE id=$1`, ws.ID) })
	var count int
	dbfx.QueryRow(t, `SELECT count(*) FROM onespec_workspace_role WHERE workspace_id=$1`, ws.ID).Scan(&count)
	if count != 0 {
		t.Fatalf("new workspace created %d legacy roles", count)
	}
}

func TestOneSpecRetirementRejectsSetupAndDoesNotCreateFlows(t *testing.T) {
	project := dbfx.Project(t, "Retired workflow")
	seedLegacyOneSpecProject(t, project)
	request := func(method, id string, body any) *http.Request {
		return testutil.WithURLParams(newRequest(method, "/", body), "id", id)
	}
	for _, endpoint := range []func(http.ResponseWriter, *http.Request){testHandler.SaveOneSpecProject, testHandler.ProvisionOneSpecTeam} {
		testutil.Call(t, endpoint, request("POST", project, map[string]any{"enabled": true, "expected_revision": 0})).Want(410)
	}
	for _, endpoint := range []func(http.ResponseWriter, *http.Request){testHandler.SaveOneSpecWorkspace, testHandler.ProvisionOneSpecWorkspace} {
		testutil.Call(t, endpoint, request("POST", testWorkspaceID, map[string]any{"expected_revision": 0})).Want(410)
	}
	var settings oneSpecConfiguration
	testutil.Call(t, testHandler.GetOneSpecProject, request("GET", project, nil)).Want(200).JSON(&settings)
	if settings.Enabled {
		t.Fatal("retired workflow was advertised as enabled")
	}
	var projectRoles, agentsBefore int
	dbfx.QueryRow(t, `SELECT count(*) FROM agent WHERE workspace_id=$1 AND system_key LIKE 'onespec:%'`, testWorkspaceID).Scan(&agentsBefore)
	for range 2 {
		testutil.Call(t, testHandler.GetOneSpecProject, request("GET", project, nil)).Want(200)
	}
	dbfx.QueryRow(t, `SELECT count(*) FROM project_resource WHERE project_id=$1 AND resource_type='workbench_roles'`, project).Scan(&projectRoles)
	if projectRoles != 0 {
		t.Fatal("reading project settings created role bindings")
	}
	var agentsAfter int
	dbfx.QueryRow(t, `SELECT count(*) FROM agent WHERE workspace_id=$1 AND system_key LIKE 'onespec:%'`, testWorkspaceID).Scan(&agentsAfter)
	if agentsAfter != agentsBefore {
		t.Fatal("reading settings recreated legacy agents")
	}
	issue := createIssueWithPropertyBody(t, map[string]any{"title": "Ordinary task", "project_id": project})
	var state oneSpecResponse
	testutil.Call(t, testHandler.GetOneSpecFlow, request("GET", issue.ID, nil)).Want(200).JSON(&state)
	if state.Flow != nil {
		t.Fatal("new task entered a legacy workflow")
	}
	testutil.Call(t, testHandler.UpdateOneSpecFlow, testutil.WithURLParams(newRequest("POST", "/", map[string]any{"expected_revision": 0, "kind": "feature"}), "id", issue.ID, "action", "start")).Want(410)
	testutil.Call(t, testHandler.CreateProject, newRequest("POST", "/", map[string]any{"title": "Reject old client", "description": "Legacy opt in", "onespec_enabled": true})).Want(410)
	var count int
	dbfx.QueryRow(t, `SELECT count(*) FROM project WHERE workspace_id=$1 AND title='Reject old client'`, testWorkspaceID).Scan(&count)
	if count != 0 {
		t.Fatal("rejected legacy creation left a project behind")
	}
}

func TestOneSpecRetirementArchivesRolesAndPreservesHistory(t *testing.T) {
	agent := createHandlerTestAgent(t, "Retired OneSpec", []byte("[]"))
	dbfx.Exec(t, `UPDATE agent SET system_key='onespec:dev' WHERE id=$1`, agent)
	project := dbfx.Project(t, "Legacy history")
	seedLegacyOneSpecProject(t, project)
	issue := createIssueWithPropertyBody(t, map[string]any{"title": "Historical task", "project_id": project, "assignee_type": "agent", "assignee_id": agent, "status": "backlog"})
	seedLegacyOneSpecFlow(t, issue.ID)
	var before, after oneSpecResponse
	get := func() *http.Request { return testutil.WithURLParams(newRequest("GET", "/", nil), "id", issue.ID) }
	testutil.Call(t, testHandler.GetOneSpecFlow, get()).Want(200).JSON(&before)
	testutil.Call(t, testHandler.ArchiveAgent, testutil.WithURLParams(newRequest("POST", "/", nil), "id", agent)).Want(200)
	archived, err := testHandler.Queries.GetAgent(t.Context(), parseUUID(agent))
	if err != nil || !archived.ArchivedAt.Valid {
		t.Fatalf("agent not archived: %v", err)
	}
	testutil.Call(t, testHandler.GetOneSpecFlow, get()).Want(200).JSON(&after)
	if after.Flow == nil || after.Revision != before.Revision {
		t.Fatal("archive changed historical flow")
	}
	var count int
	dbfx.QueryRow(t, `SELECT count(*) FROM issue WHERE id=$1 AND assignee_id=$2`, issue.ID, agent).Scan(&count)
	if count != 1 {
		t.Fatal("archive removed historical task attribution")
	}
}
