package jumpserver

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestJumpserverLogCommandExecution(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("generated commands target Linux assets")
	}
	config := testConfig()
	file := filepath.Join(t.TempDir(), "application.log")
	config.LogFiles = []string{file}
	for _, tc := range []struct {
		name, content, keyword, want string
	}{
		{"tail", "first\nsecond\nthird\n", "", "second\nthird\n"},
		{"keyword", "ok\nerror one\nok\nerror two\nerror three\n", "error", "error one\nerror two\n"},
		{"no matches", "ok\n", "error", ""},
		{"truncated", strings.Repeat("x", 1200), "", strings.Repeat("x", 1024) + "\n" + LogTruncationMarker + "\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := os.WriteFile(file, []byte(tc.content), 0600); err != nil {
				t.Fatal(err)
			}
			command, err := config.Command(Request{AssetID: config.Targets[0].AssetID, Account: "app", Type: "logs", LogFile: file, Lines: 2, Keyword: tc.keyword})
			if err != nil {
				t.Fatal(err)
			}
			output, err := exec.Command("sh", "-c", command).CombinedOutput()
			if err != nil || string(output) != tc.want {
				t.Fatalf("unexpected output %q, error %v", output, err)
			}
		})
	}
}

func testConfig() Config {
	return Config{ReviewerID: "00000000-0000-0000-0000-000000000001", Targets: []Target{{"00000000-0000-0000-0000-000000000002", "app"}}, Operations: []string{"logs", "deploy"}, DeployScript: "/opt/app/deploy.sh", HealthScript: "/opt/app/health.sh", LogFiles: []string{"/var/log/app.log"}, MaxLines: 100, MaxBytes: 1024}
}

func TestJumpserverConversationalCommands(t *testing.T) {
	config := testConfig()
	config.LogFiles = nil
	config.DeployScript = ""
	config.HealthScript = ""
	for _, operation := range []string{"logs", "deploy"} {
		command, err := config.Command(Request{AssetID: config.Targets[0].AssetID, Account: "app", Type: operation, Command: "printf 'discovered log output'"})
		if err != nil || !strings.Contains(command, "discovered log output") {
			t.Fatalf("conversation command rejected: %s %v", command, err)
		}
	}
	for _, command := range []string{" ", "echo\x00oops", "{{ lookup('pipe', 'id') }}", strings.Repeat("x", 16385)} {
		if _, err := config.Command(Request{AssetID: config.Targets[0].AssetID, Account: "app", Type: "logs", Command: command}); err == nil {
			t.Fatal("invalid command accepted")
		}
	}
	if _, err := config.Command(Request{AssetID: config.Targets[0].AssetID, Account: "root", Type: "logs", Command: "id"}); err == nil {
		t.Fatal("unbound account accepted")
	}
}

func TestJumpserverConversationalCommandExecution(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("generated commands target Linux assets")
	}
	config := testConfig()
	config.LogFiles = nil
	for _, tc := range []struct {
		name, command, want string
		failed, truncated   bool
	}{
		{"log discovery", "printf '/srv/service/logs/service.log'", "/srv/service/logs/service.log", false, false},
		{"stderr and exit", "printf 'permission denied' >&2; exit 7", "permission denied", true, false},
		{"bounded output", "head -c 5000 /dev/zero | tr '\\0' x; printf 'completed'", strings.Repeat("x", 1024), false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			command, err := config.Command(Request{AssetID: config.Targets[0].AssetID, Account: "app", Type: "logs", Command: tc.command})
			if err != nil {
				t.Fatal(err)
			}
			output, err := exec.Command("sh", "-c", command).CombinedOutput()
			if (err != nil) != tc.failed || !strings.HasPrefix(string(output), tc.want) || strings.Contains(string(output), LogTruncationMarker) != tc.truncated {
				t.Fatalf("output=%q err=%v", output, err)
			}
			if tc.failed && err.(*exec.ExitError).ExitCode() != 7 {
				t.Fatal("exit status lost")
			}
		})
	}
}

func TestJumpserverCommandScope(t *testing.T) {
	config := testConfig()
	request := Request{AssetID: config.Targets[0].AssetID, Account: "app", Type: "deploy", Version: "v1.2.3"}
	command, err := config.Command(request)
	if err != nil || command != "set -e\n'/opt/app/deploy.sh' 'v1.2.3'\n'/opt/app/health.sh'" {
		t.Fatalf("unexpected deployment: %q %v", command, err)
	}
	cases := []struct {
		name   string
		change func(*Request)
	}{
		{"other asset", func(r *Request) { r.AssetID = "00000000-0000-0000-0000-000000000003" }},
		{"other account", func(r *Request) { r.Account = "root" }},
		{"shell injection", func(r *Request) { r.Version = "v1; reboot" }},
		{"template injection", func(r *Request) { r.Version = "{{ lookup('pipe', 'id') }}" }},
		{"unknown operation", func(r *Request) { r.Type = "shell" }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			invalid := request
			tc.change(&invalid)
			if _, err := config.Command(invalid); err == nil {
				t.Fatal("unauthorized request was accepted")
			}
		})
	}
}

func TestJumpserverLogsBoundedAndQuoted(t *testing.T) {
	config := testConfig()
	request := Request{AssetID: config.Targets[0].AssetID, Account: "app", Type: "logs", LogFile: "/var/log/app.log", Lines: 10, Keyword: "'; touch /tmp/injected; '"}
	command, err := config.Command(request)
	if err != nil || !strings.Contains(command, "grep -F -m 10 -- ''\"'\"'; touch /tmp/injected; '\"'\"''") || !strings.Contains(command, "head -c 1024") || !strings.Contains(command, LogTruncationMarker) {
		t.Fatalf("keyword was not quoted or bounded: %s %v", command, err)
	}
	request.LogFile = "/etc/passwd"
	if _, err = config.Command(request); err == nil {
		t.Fatal("unlisted file accepted")
	}
	request.LogFile = config.LogFiles[0]
	request.Lines = 101
	if _, err = config.Command(request); err == nil {
		t.Fatal("excessive line limit accepted")
	}
	request.Lines = 10
	request.Keyword = "{{ lookup('pipe','id') }}"
	if _, err = config.Command(request); err == nil {
		t.Fatal("Ansible template accepted")
	}
}

func TestJumpserverAuditPermissions(t *testing.T) {
	for _, perms := range [][]string{
		{"audits.view_joblog", "users.view_user"},
		{"audits.view_joblog", "ops.add_job", "ops.change_job", "ops.delete_job", "terminal.connect_terminal", "authentication.add_accesskey"},
	} {
		if err := ValidateAuditPermissions(perms); err != nil {
			t.Fatalf("auditor permissions rejected: %v", err)
		}
	}
	for _, perms := range [][]string{nil, {"ops.add_job"}, {"audits.view_joblog", "*"}, {"audits.view_joblog", "users.add_user"}, {"audits.view_joblog", "rbac.add_systemrolebinding"}, {"audits.view_joblog", "rbac.add_orgrolebinding"}, {"audits.view_joblog", "rbac.add_rolebinding"}} {
		if ValidateAuditPermissions(perms) == nil {
			t.Fatalf("unsafe permissions accepted: %v", perms)
		}
	}
}

func TestJumpserverOrigin(t *testing.T) {
	for _, raw := range []string{"file:///etc/passwd", "https://user:pass@example.com", "https://example.com/api", "https://example.com?token=secret", "ftp://example.com"} {
		if _, err := ValidateURL(raw); err == nil {
			t.Fatalf("accepted %s", raw)
		}
	}
	if url, err := ValidateURL("http://10.129.35.33/"); err != nil || url != "http://10.129.35.33" {
		t.Fatalf("private instance origin rejected: %s %v", url, err)
	}
}
