package jumpserver

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/gorilla/websocket"
)

type Key struct {
	ID     string `json:"id"`
	Secret string `json:"secret"`
}

type Credentials struct {
	Ops   Key `json:"ops"`
	Audit Key `json:"audit"`
}

type Client struct {
	BaseURL  string
	OrgID    string
	Key      Key
	ReadOnly bool
}

func ValidateURL(raw string) (string, error) {
	u, err := url.Parse(strings.TrimRight(strings.TrimSpace(raw), "/"))
	if err != nil || u.Hostname() == "" || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.Path != "" {
		return "", errors.New("JumpServer requires an HTTP(S) origin without credentials, path or query")
	}
	return u.String(), nil
}

func (c Client) headers(method, target string) http.Header {
	date := time.Now().UTC().Format(http.TimeFormat)
	signed := "(request-target): " + strings.ToLower(method) + " " + target + "\naccept: application/json\ndate: " + date
	mac := hmac.New(sha256.New, []byte(c.Key.Secret))
	mac.Write([]byte(signed))
	h := http.Header{}
	h.Set("Accept", "application/json")
	h.Set("Date", date)
	h.Set("Content-Type", "application/json")
	h.Set("X-JMS-ORG", c.OrgID)
	h.Set("Authorization", fmt.Sprintf(`Signature keyId="%s",algorithm="hmac-sha256",headers="(request-target) accept date",signature="%s"`, c.Key.ID, base64.StdEncoding.EncodeToString(mac.Sum(nil))))
	return h
}

func (c Client) Request(ctx context.Context, method, path string, body, out any) error {
	if c.ReadOnly && method != http.MethodGet {
		return errors.New("audit credentials are restricted to read-only requests by Multica")
	}
	var data []byte
	var err error
	if body != nil {
		data, err = json.Marshal(body)
		if err != nil {
			return err
		}
	}
	req, err := http.NewRequestWithContext(ctx, method, c.BaseURL+path, bytes.NewReader(data))
	if err != nil {
		return errors.New("invalid JumpServer request")
	}
	req.Header = c.headers(method, req.URL.RequestURI())
	client := &http.Client{Timeout: 20 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Do(req)
	if err != nil {
		return errors.New("JumpServer request failed or timed out")
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		var fields map[string]json.RawMessage
		raw, readErr := io.ReadAll(io.LimitReader(res.Body, 4097))
		if readErr == nil && len(raw) <= 4096 && json.Unmarshal(raw, &fields) == nil {
			details := make(map[string]json.RawMessage)
			for _, field := range []string{"detail", "error", "non_field_errors", "is_periodic", "interval", "crontab", "assets", "nodes", "runas", "runas_policy", "type", "module", "args", "timeout"} {
				if value, ok := fields[field]; ok {
					details[field] = value
				}
			}
			if len(details) > 0 {
				encoded, _ := json.Marshal(details)
				message := string(encoded)
				for _, secret := range []string{c.Key.ID, c.Key.Secret} {
					if secret != "" {
						escaped, _ := json.Marshal(secret)
						message = strings.ReplaceAll(message, string(escaped[1:len(escaped)-1]), "[redacted]")
					}
				}
				return fmt.Errorf("JumpServer returned HTTP %d: %s", res.StatusCode, message)
			}
		}
		return fmt.Errorf("JumpServer returned HTTP %d", res.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, 2*1024*1024+1))
	if err != nil || len(raw) > 2*1024*1024 {
		return errors.New("JumpServer response is unavailable or too large")
	}
	if err = json.Unmarshal(raw, out); err != nil {
		return errors.New("invalid JumpServer response")
	}
	return nil
}

type Identity struct {
	ID    string   `json:"id"`
	Perms []string `json:"perms"`
}

func (c Client) Identity(ctx context.Context) (Identity, error) {
	var identity Identity
	err := c.Request(ctx, "GET", "/api/v1/users/profile/permissions/", nil, &identity)
	if err == nil && identity.ID == "" {
		err = errors.New("JumpServer identity is missing")
	}
	return identity, err
}

func ValidateAuditPermissions(perms []string) error {
	hasAudit := false
	for _, perm := range perms {
		if perm == "audits.view_joblog" {
			hasAudit = true
		}
		// Community Edition auditors inherit job and self-service permissions.
		// Multica enforces read-only use through the audit client's request guard.
		if perm == "*" || perm == "users.add_user" || perm == "rbac.add_rolebinding" || perm == "rbac.add_systemrolebinding" || perm == "rbac.add_orgrolebinding" {
			return errors.New("audit account must not have administrator permissions")
		}
	}
	if !hasAudit {
		return errors.New("audit account requires audits.view_joblog")
	}
	return nil
}

func ValidateOpsPermissions(perms []string) error {
	hasJob := false
	for _, permission := range perms {
		if permission == "ops.add_job" {
			hasJob = true
		}
		if permission == "*" || permission == "users.add_user" || permission == "rbac.add_rolebinding" || permission == "rbac.add_systemrolebinding" || permission == "rbac.add_orgrolebinding" {
			return errors.New("operations account must not have administrator permissions")
		}
	}
	if !hasJob {
		return errors.New("operations account requires ops.add_job")
	}
	return nil
}

type Execution struct {
	Raw      json.RawMessage `json:"-"`
	ID       string          `json:"id"`
	TaskID   string          `json:"task_id"`
	Material string          `json:"material"`
	Finished bool            `json:"is_finished"`
	Success  bool            `json:"is_success"`
}

func (c Client) Submit(ctx context.Context, taskID string, request Request, command string) (string, error) {
	body := map[string]any{"name": "multica-" + taskID, "type": "adhoc", "instant": true, "is_periodic": false, "module": "shell", "args": command, "assets": []string{request.AssetID}, "nodes": []string{}, "runas": request.Account, "runas_policy": "skip", "timeout": 600, "comment": "Multica operation " + taskID}
	var result struct {
		TaskID string `json:"task_id"`
	}
	err := c.Request(ctx, "POST", "/api/v1/ops/jobs/", body, &result)
	if err == nil && !validID(result.TaskID) {
		err = errors.New("JumpServer did not return an execution ID")
	}
	return result.TaskID, err
}

func (c Client) Execution(ctx context.Context, id string, audit bool) (Execution, error) {
	var result Execution
	if !validID(id) {
		return result, errors.New("invalid execution ID")
	}
	endpoint := "/api/v1/ops/job-executions/"
	if audit {
		endpoint = "/api/v1/audits/job-logs/"
	}
	var raw json.RawMessage
	err := c.Request(ctx, "GET", endpoint+id+"/", nil, &raw)
	if err == nil {
		err = json.Unmarshal(raw, &result)
		result.Raw = raw
	}
	if err == nil && result.ID != id {
		err = errors.New("JumpServer execution identity mismatch")
	}
	return result, err
}

func (c Client) Output(ctx context.Context, id string, limit int) (string, bool, error) {
	if !validID(id) {
		return "", false, errors.New("invalid task ID")
	}
	wsURL := strings.Replace(c.BaseURL, "http", "ws", 1) + "/ws/ops/tasks/log/"
	dialer := websocket.Dialer{HandshakeTimeout: 10 * time.Second}
	headers := c.headers("GET", "/ws/ops/tasks/log/")
	headers.Set("Cookie", "X-JMS-ORG="+c.OrgID)
	conn, _, err := dialer.DialContext(ctx, wsURL, headers)
	if err != nil {
		return "", false, errors.New("JumpServer output connection failed")
	}
	defer conn.Close()
	conn.SetReadLimit(1024 * 1024)
	conn.SetReadDeadline(time.Now().Add(15 * time.Second))
	if err = conn.WriteJSON(map[string]string{"task": id, "type": "ansible"}); err != nil {
		return "", false, errors.New("failed to request JumpServer output")
	}
	var output strings.Builder
	for {
		var message struct {
			Event   string `json:"event"`
			Message string `json:"message"`
			Task    string `json:"task"`
		}
		if err = conn.ReadJSON(&message); err != nil {
			return output.String(), false, errors.New("JumpServer output is incomplete")
		}
		if message.Task != "" && message.Task != id {
			return "", false, errors.New("JumpServer output identity mismatch")
		}
		if message.Event == "unavailable" {
			return output.String(), false, errors.New("JumpServer output is unavailable")
		}
		end := strings.Contains(message.Message, "\x00\x00\x00\x00\x00") || message.Event == "end"
		text := strings.ReplaceAll(message.Message, "\x00", "")
		remaining := limit - output.Len()
		if len(text) > remaining {
			output.WriteString(text[:remaining])
			return strings.ToValidUTF8(output.String(), ""), true, nil
		}
		output.WriteString(text)
		if end {
			return output.String(), false, nil
		}
	}
}
