package jumpserver

import (
	"errors"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/multica-ai/multica/server/internal/util"
)

type Target struct {
	AssetID string `json:"asset_id"`
	Account string `json:"account"`
}
type Config struct {
	ReviewerID   string   `json:"reviewer_id"`
	Targets      []Target `json:"targets"`
	Operations   []string `json:"operations"`
	DeployScript string   `json:"deploy_script"`
	HealthScript string   `json:"health_script"`
	LogFiles     []string `json:"log_files"`
	MaxLines     int      `json:"max_lines"`
	MaxBytes     int      `json:"max_bytes"`
}
type Request struct {
	ActivityID string `json:"activity_id,omitempty"`
	RequestKey string `json:"request_key,omitempty"`
	Command    string `json:"command,omitempty"`
	AssetID    string `json:"asset_id"`
	Account    string `json:"account"`
	Type       string `json:"type"`
	Version    string `json:"version"`
	LogFile    string `json:"log_file"`
	Keyword    string `json:"keyword"`
	Lines      int    `json:"lines"`
}

func validID(id string) bool { _, err := util.ParseUUID(id); return err == nil }
func safePath(value string) bool {
	return strings.HasPrefix(value, "/") && path.Clean(value) == value && !strings.ContainsAny(value, "\x00\r\n") && !strings.Contains(value, "{{") && !strings.Contains(value, "{%")
}
func quote(value string) string { return "'" + strings.ReplaceAll(value, "'", "'\"'\"'") + "'" }

var versionPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._/@:+-]{0,199}$`)
var accountPattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_.@-]{0,127}$`)

const LogTruncationMarker = "[Multica: log output truncated at configured byte limit]"

func (c Config) Validate() error {
	if !validID(c.ReviewerID) || len(c.Targets) == 0 || len(c.Targets) > 100 {
		return errors.New("select a reviewer and 1 to 100 asset/account pairs")
	}
	for _, target := range c.Targets {
		if !validID(target.AssetID) || !accountPattern.MatchString(target.Account) {
			return errors.New("invalid asset or account")
		}
	}
	if len(c.Operations) == 0 || len(c.Operations) > 2 {
		return errors.New("select deploy or logs")
	}
	for _, op := range c.Operations {
		if op != "deploy" && op != "logs" {
			return errors.New("unsupported operation type")
		}
	}
	if (c.DeployScript != "" && !safePath(c.DeployScript)) || (c.HealthScript != "" && !safePath(c.HealthScript)) {
		return errors.New("deployment and health check require absolute script paths")
	}
	for _, file := range c.LogFiles {
		if !safePath(file) {
			return errors.New("logs require exact absolute file paths")
		}
	}
	if c.MaxLines < 1 || c.MaxLines > 10000 || c.MaxBytes < 1024 || c.MaxBytes > 262144 {
		return errors.New("log limits must be 1–10000 lines and 1024–262144 bytes")
	}
	return nil
}

func (c Config) Command(req Request) (string, error) {
	if err := c.Validate(); err != nil {
		return "", err
	}
	if !slices.Contains(c.Targets, Target{req.AssetID, req.Account}) || !slices.Contains(c.Operations, req.Type) {
		return "", errors.New("operation is outside the project's authorized scope")
	}
	if req.Command != "" {
		if strings.TrimSpace(req.Command) == "" || len(req.Command) > 16384 || strings.ContainsRune(req.Command, '\x00') || strings.Contains(req.Command, "{{") || strings.Contains(req.Command, "{%") {
			return "", errors.New("command must contain 1 to 16384 bytes without NUL or template expressions")
		}
		return reviewedCommand(req.Command, req.Type, c.MaxBytes), nil
	}
	switch req.Type {
	case "deploy":
		if !safePath(c.DeployScript) || !safePath(c.HealthScript) {
			return "", errors.New("provide deployment and health-check steps in command")
		}
		if !versionPattern.MatchString(req.Version) {
			return "", errors.New("a valid version or artifact identifier is required")
		}
		return "set -e\n" + quote(c.DeployScript) + " " + quote(req.Version) + "\n" + quote(c.HealthScript), nil
	case "logs":
		if !slices.Contains(c.LogFiles, req.LogFile) || req.Lines < 1 || req.Lines > c.MaxLines || len(req.Keyword) > 200 || strings.ContainsAny(req.Keyword, "\x00\r\n") || strings.Contains(req.Keyword, "{{") || strings.Contains(req.Keyword, "{%") {
			return "", errors.New("log query is outside the configured limits")
		}
		// Reject a symlink at the configured file path.
		command := fmt.Sprintf("test ! -L %s && test -f %s || exit 1\n", quote(req.LogFile), quote(req.LogFile))
		command += "result=$(mktemp) || exit 1\ntrap 'rm -f -- \"$result\"' EXIT HUP INT TERM\n"
		if req.Keyword == "" {
			command += fmt.Sprintf("tail -n %d -- %s > \"$result\" || exit 1\n", req.Lines, quote(req.LogFile))
		} else {
			// grep returns 1 for an empty result and greater values for read failures.
			command += fmt.Sprintf("grep -F -m %d -- %s %s > \"$result\"\ncode=$?\n[ \"$code\" -le 1 ] || exit \"$code\"\n", req.Lines, quote(req.Keyword), quote(req.LogFile))
		}
		command += fmt.Sprintf("head -c %d -- \"$result\" || exit 1\nif [ \"$(wc -c < \"$result\")\" -gt %d ]; then printf '\\n%%s\\n' %s; fi", c.MaxBytes, c.MaxBytes, quote(LogTruncationMarker))
		return command, nil
	}
	return "", errors.New("unsupported operation")
}

func reviewedCommand(command, operation string, maxBytes int) string {
	seconds := 60
	if operation == "deploy" {
		seconds = 600
	}
	// Drain the pipe after the capture limit so verbose deployments keep running.
	return "result=$(mktemp) || exit 1\n" +
		"status=$(mktemp) || { rm -f -- \"$result\"; exit 1; }\n" +
		"trap 'rm -f -- \"$result\" \"$status\"' EXIT HUP INT TERM\n" +
		fmt.Sprintf("(timeout %ds sh -c %s; printf '%%s' \"$?\" > \"$status\") 2>&1 | { head -c %d > \"$result\"; cat > /dev/null; }\n", seconds, quote(command), maxBytes+1) +
		fmt.Sprintf("head -c %d -- \"$result\"\nif [ \"$(wc -c < \"$result\")\" -gt %d ]; then printf '\\n%%s\\n' %s; fi\n", maxBytes, maxBytes, quote(LogTruncationMarker)) +
		"code=$(cat -- \"$status\")\nexit \"${code:-1}\""
}
