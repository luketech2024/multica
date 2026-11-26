package jumpserver

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gorilla/websocket"
)

func TestJumpserverSignedSubmitAndAuditOutput(t *testing.T) {
	const executionID = "00000000-0000-0000-0000-000000000007"
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mac := hmac.New(sha256.New, []byte("secret"))
		mac.Write([]byte("(request-target): " + strings.ToLower(r.Method) + " " + r.URL.RequestURI() + "\naccept: application/json\ndate: " + r.Header.Get("Date")))
		expected := base64.StdEncoding.EncodeToString(mac.Sum(nil))
		if !strings.Contains(r.Header.Get("Authorization"), `signature="`+expected+`"`) {
			t.Error("invalid request signature")
		}
		if r.URL.Path == "/ws/ops/tasks/log/" {
			if r.Header.Get("Cookie") != "X-JMS-ORG=org" {
				t.Error("missing websocket organization")
			}
			upgrader := websocket.Upgrader{}
			conn, err := upgrader.Upgrade(w, r, nil)
			if err != nil {
				return
			}
			defer conn.Close()
			var request map[string]string
			if conn.ReadJSON(&request) != nil || request["task"] != executionID || request["type"] != "ansible" {
				t.Error("incorrect output request")
			}
			_ = conn.WriteJSON(map[string]string{"task": executionID, "message": "hello\n\x00\x00\x00\x00\x00"})
			return
		}
		if r.Method == "POST" {
			calls++
			var input map[string]any
			defer r.Body.Close()
			if json.NewDecoder(r.Body).Decode(&input) != nil || input["runas_policy"] != "skip" || input["args"] != "approved command" || input["instant"] != true {
				t.Error("incorrect job payload")
			}
			if input["is_periodic"] != false {
				w.WriteHeader(http.StatusBadRequest)
				_, _ = w.Write([]byte(`{"is_periodic":["Periodic or recurring settings required"]}`))
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]string{"task_id": executionID})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"id": executionID, "is_finished": true, "is_success": true, "summary": map[string]any{"ok": 1}})
	}))
	defer server.Close()
	client := Client{BaseURL: server.URL, OrgID: "org", Key: Key{ID: "key", Secret: "secret"}}
	id, err := client.Submit(context.Background(), "task", Request{AssetID: "asset", Account: "app"}, "approved command")
	if err != nil || id != executionID || calls != 1 {
		t.Fatalf("submit failed: %s %v", id, err)
	}
	client.ReadOnly = true
	record, err := client.Execution(context.Background(), id, true)
	if err != nil || !record.Finished || !record.Success {
		t.Fatalf("audit record missing: %+v %v", record, err)
	}
	if !strings.Contains(string(record.Raw), `"summary":{"ok":1}`) {
		t.Fatal("audit details were discarded")
	}
	output, truncated, err := client.Output(context.Background(), id, 1024)
	if err != nil || output != "hello\n" || truncated {
		t.Fatalf("unexpected output: %q %v %v", output, truncated, err)
	}
	output, truncated, err = client.Output(context.Background(), id, 3)
	if err != nil || output != "hel" || !truncated {
		t.Fatalf("output bound ignored: %q %v %v", output, truncated, err)
	}
}

func TestJumpserverValidationErrorDetails(t *testing.T) {
	for _, tc := range []struct{ name, body, want string }{
		{"validation", `{"is_periodic":["Periodic or recurring settings required"]}`, `is_periodic`},
		{"credentials", `{"detail":"key-123 secret-456","password":"hidden"}`, `{"detail":"[redacted] [redacted]"}`},
		{"html", `<html>proxy diagnostic</html>`, "JumpServer returned HTTP 400"},
		{"oversized", strings.Repeat("x", 4097), "JumpServer returned HTTP 400"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(http.StatusBadRequest)
				_, _ = w.Write([]byte(tc.body))
			}))
			defer server.Close()
			client := Client{BaseURL: server.URL, Key: Key{ID: "key-123", Secret: "secret-456"}}
			_, err := client.Submit(context.Background(), "task", Request{}, "hostname")
			if err == nil || !strings.Contains(err.Error(), tc.want) || strings.Contains(err.Error(), "secret-456") || strings.Contains(err.Error(), "hidden") || strings.Contains(err.Error(), "proxy diagnostic") {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}

func TestJumpserverNoRedirectOrRetry(t *testing.T) {
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		http.Redirect(w, r, "/elsewhere", http.StatusTemporaryRedirect)
	}))
	defer server.Close()
	client := Client{BaseURL: server.URL, Key: Key{ID: "key", Secret: "secret"}}
	if _, err := client.Submit(context.Background(), "task", Request{}, "command"); err == nil {
		t.Fatal("redirect accepted")
	}
	if calls != 1 {
		t.Fatalf("operation repeated %d times", calls)
	}
}

func TestJumpserverReadOnlyClientBlocksMutations(t *testing.T) {
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		_ = json.NewEncoder(w).Encode(map[string]any{"id": "audit-user", "perms": []string{"audits.view_joblog", "ops.add_job"}})
	}))
	defer server.Close()
	client := Client{BaseURL: server.URL, Key: Key{ID: "audit", Secret: "secret"}, ReadOnly: true}
	if _, err := client.Identity(context.Background()); err != nil {
		t.Fatal(err)
	}
	for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete} {
		var result map[string]any
		if err := client.Request(context.Background(), method, "/api/v1/ops/jobs/", nil, &result); err == nil {
			t.Fatalf("audit client accepted %s", method)
		}
	}
	if _, err := client.Submit(context.Background(), "task", Request{}, "command"); err == nil {
		t.Fatal("audit client submitted an operation")
	}
	if calls != 1 {
		t.Fatalf("audit client sent a mutation: %d upstream requests", calls)
	}
}
