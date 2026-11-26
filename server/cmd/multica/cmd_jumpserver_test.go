package main

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/multica-ai/multica/server/internal/cli"
)

func TestJumpserverSubmitReportsSelfReview(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.Path != "/api/projects/project/jumpserver/operations" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		w.WriteHeader(http.StatusForbidden)
		fmt.Fprint(w, `{"error":"the reviewer cannot submit its own operation","code":"jumpserver_self_review"}`)
	}))
	defer upstream.Close()
	t.Setenv("MULTICA_SERVER_URL", upstream.URL)
	t.Setenv("MULTICA_WORKSPACE_ID", "workspace")
	t.Setenv("MULTICA_TOKEN", "test-token")
	file := filepath.Join(t.TempDir(), "request.json")
	if err := os.WriteFile(file, []byte(`{"type":"logs","command":"hostname"}`), 0600); err != nil {
		t.Fatal(err)
	}
	cmd, _, err := rootCmd.Find([]string{"jumpserver", "submit"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Flags().Set("file", "") })
	if err := cmd.ParseFlags([]string{"--file", file, "--output", "json"}); err != nil {
		t.Fatal(err)
	}
	err = cmd.RunE(cmd, []string{"project"})
	if err == nil || !strings.Contains(cli.FormatError(err, false), "Select a different review agent") {
		t.Fatalf("expected actionable self-review error, got %v", err)
	}
}

func TestJumpserverWaitFollowsReviewAndReadsOutput(t *testing.T) {
	reads, refreshes := 0, 0
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == "GET" && r.URL.Path == "/api/jumpserver/operations/op":
			reads++
			status := "pending_review"
			if reads > 1 {
				status = "running"
			}
			fmt.Fprintf(w, `{"id":"op","status":%q}`, status)
		case r.Method == "POST" && r.URL.Path == "/api/jumpserver/operations/op/refresh":
			refreshes++
			fmt.Fprint(w, `{"id":"op","status":"succeeded","output":"database connection refused","audit_status":"pending"}`)
		default:
			t.Errorf("unexpected operation %s %s", r.Method, r.URL.Path)
			w.WriteHeader(400)
		}
	}))
	defer upstream.Close()
	result, err := waitJumpserver(context.Background(), cli.NewAPIClient(upstream.URL, "", ""), "op", time.Millisecond, time.Second)
	if err != nil || result["output"] != "database connection refused" || result["status"] != "succeeded" || reads != 2 || refreshes != 1 {
		t.Fatalf("result=%v err=%v reads=%d refreshes=%d", result, err, reads, refreshes)
	}
}

func TestJumpserverWaitReturnsPendingOrRejected(t *testing.T) {
	for _, status := range []string{"pending_review", "rejected"} {
		t.Run(status, func(t *testing.T) {
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != "GET" {
					t.Error("waiting must not resubmit")
				}
				fmt.Fprintf(w, `{"id":"op","status":%q,"review_reason":"review decision"}`, status)
			}))
			defer upstream.Close()
			result, err := waitJumpserver(context.Background(), cli.NewAPIClient(upstream.URL, "", ""), "op", time.Millisecond, 5*time.Millisecond)
			if err != nil || result["status"] != status {
				t.Fatalf("result=%v err=%v", result, err)
			}
		})
	}
}
