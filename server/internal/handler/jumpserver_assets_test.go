package handler

import (
	"testing"

	"github.com/multica-ai/multica/server/internal/jumpserver"
	"github.com/multica-ai/multica/server/internal/testutil"
)

func TestJumpserverAssetLookupScope(t *testing.T) {
	f := newJumpserverFixture(t)
	id := uuidToString(f.connection.ID)
	request := testutil.WithURLParams(newRequest("GET", "/?search=App", nil), "connectionId", id)
	var page jumpserver.AssetPage
	testutil.Call(t, f.handler.GetJumpserverAssets, request).Want(200).JSON(&page)
	if len(page.Results) != 1 || page.Results[0].Name != "App" {
		t.Fatal("missing asset")
	}
	var detail jumpserver.AssetDetail
	request = testutil.WithURLParams(newRequest("GET", "/", nil), "connectionId", id, "assetId", f.config.Targets[0].AssetID)
	testutil.Call(t, f.handler.GetJumpserverAssets, request).Want(200).JSON(&detail)
	if len(detail.Accounts) != 1 || detail.Accounts[0].Username != "app" {
		t.Fatal("missing permitted account")
	}
	request = testutil.WithURLParams(newRequest("GET", "/?offset=-1", nil), "connectionId", id)
	testutil.Call(t, f.handler.GetJumpserverAssets, request).Want(400)
	request = testutil.WithURLParams(newRequest("GET", "/", nil), "connectionId", id, "assetId", "invalid")
	testutil.Call(t, f.handler.GetJumpserverAssets, request).Want(400)
	member := dbfx.User(t, "Asset lookup member", "asset-lookup@example.test")
	dbfx.Member(t, testWorkspaceID, member, "member")
	request = testutil.WithURLParams(newRequest("GET", "/", nil), "connectionId", id)
	request.Header.Set("X-User-ID", member)
	testutil.Call(t, f.handler.GetJumpserverAssets, request).Want(403)
	workspace := dbfx.Workspace(t, "Asset lookup other", "asset-lookup-other")
	dbfx.Member(t, workspace, testUserID, "owner")
	request = testutil.WithURLParams(newRequest("GET", "/", nil), "connectionId", id)
	request.Header.Set("X-Workspace-ID", workspace)
	testutil.Call(t, f.handler.GetJumpserverAssets, request).Want(404)
}
