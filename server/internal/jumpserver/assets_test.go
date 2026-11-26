package jumpserver

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestJumpserverAssetLookup(t *testing.T) {
	const id = "00000000-0000-0000-0000-000000000005"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.Header.Get("X-JMS-ORG") != "org" || !strings.Contains(r.Header.Get("Authorization"), `keyId="ops"`) {
			t.Error("incorrect lookup credentials or method")
		}
		switch r.URL.Path {
		case "/api/v1/perms/users/self/assets/":
			q := r.URL.Query()
			if q.Get("search") != "app & 数据" || q.Get("offset") != "50" || q.Get("limit") != "50" {
				t.Error("incorrect search or pagination")
			}
			_, _ = w.Write([]byte(`{"count":51,"results":[{"id":"` + id + `","name":"app","address":"10.0.0.1","secret":"hidden"}]}`))
		case "/api/v1/perms/users/self/assets/" + id + "/":
			_, _ = w.Write([]byte(`{"id":"` + id + `","name":"app","address":"10.0.0.1","permed_accounts":[{"name":"App","username":"app","secret":"hidden"},{"name":"Duplicate","username":"app"},{"name":"Dynamic","username":"@INPUT"}]}`))
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
		}
	}))
	defer server.Close()
	client := Client{BaseURL: server.URL, OrgID: "org", Key: Key{ID: "ops"}, ReadOnly: true}
	page, err := client.Assets(context.Background(), "app & 数据", 50)
	if err != nil || page.Count != 51 || len(page.Results) != 1 {
		t.Fatalf("asset search failed: %+v %v", page, err)
	}
	detail, err := client.Asset(context.Background(), id)
	if err != nil || len(detail.Accounts) != 1 || detail.Accounts[0].Username != "app" {
		t.Fatalf("account selection failed: %+v %v", detail, err)
	}
	raw, _ := json.Marshal(detail)
	if strings.Contains(string(raw), "secret") {
		t.Fatal("account secret exposed")
	}
}

func TestJumpserverAssetLookupRejectsMalformedResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte(`{}`)) }))
	defer server.Close()
	client := Client{BaseURL: server.URL}
	if _, err := client.Assets(context.Background(), "", 0); err == nil {
		t.Fatal("accepted missing results")
	}
	if _, err := client.Asset(context.Background(), "00000000-0000-0000-0000-000000000005"); err == nil {
		t.Fatal("accepted missing account list")
	}
}
