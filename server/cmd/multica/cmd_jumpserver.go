package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"time"

	"github.com/multica-ai/multica/server/internal/cli"
	"github.com/spf13/cobra"
)

func init() {
	command := &cobra.Command{Use: "jumpserver", Short: "Request, review and audit project operations through JumpServer"}
	for _, action := range []string{"binding", "list", "submit", "get", "wait", "review", "refresh", "audit", "attest", "activities", "activity-create", "activity-update", "history"} {
		child := &cobra.Command{Use: action + " <id>", Short: "JumpServer " + action, Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
			client, err := newAPIClient(cmd)
			if err != nil {
				return err
			}
			ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
			defer cancel()
			if action == "wait" {
				result, err := waitJumpserver(ctx, client, args[0], 2*time.Second, 50*time.Second)
				if err != nil {
					return err
				}
				return cli.PrintJSON(os.Stdout, result)
			}
			path := "/api/jumpserver/operations/" + url.PathEscape(args[0])
			switch action {
			case "activities", "activity-create", "activity-update":
				path = "/api/projects/" + url.PathEscape(args[0]) + "/jumpserver/activities"
				if action == "activity-update" {
					id, _ := cmd.Flags().GetString("activity")
					path += "/" + url.PathEscape(id)
				}
			case "history":
				day, _ := cmd.Flags().GetString("day")
				path = "/api/projects/" + url.PathEscape(args[0]) + "/jumpserver/history?day=" + url.QueryEscape(day)
			case "binding":
				path = "/api/projects/" + url.PathEscape(args[0]) + "/jumpserver"
			case "list", "submit":
				path = "/api/projects/" + url.PathEscape(args[0]) + "/jumpserver/operations"
			case "review", "refresh", "audit", "attest":
				path += "/" + action
			}
			var result map[string]any
			if action == "binding" || action == "list" || action == "get" || action == "activities" || action == "history" {
				err = client.GetJSON(ctx, path, &result)
			} else {
				input := map[string]any{}
				if action == "submit" || action == "review" || action == "attest" || action == "activity-create" || action == "activity-update" {
					file, _ := cmd.Flags().GetString("file")
					raw, e := os.ReadFile(file)
					if e != nil {
						return e
					}
					if json.Unmarshal(raw, &input) != nil || input == nil {
						return fmt.Errorf("file must contain a JSON object")
					}
				}
				err = client.PostJSON(ctx, path, input, &result)
			}
			if err != nil {
				if cli.ServerErrorCode(err) == "jumpserver_self_review" {
					return cli.WithUserMessage("The operations agent is also this project's reviewer. Select a different review agent in the project's JumpServer settings, then retry the request.", err)
				}
				return err
			}
			return cli.PrintJSON(os.Stdout, result)
		}}
		child.Flags().String("output", "json", "Output format (json)")
		if action == "submit" || action == "review" || action == "attest" || action == "activity-create" || action == "activity-update" {
			child.Flags().String("file", "", "UTF-8 JSON request file")
			_ = child.MarkFlagRequired("file")
		}
		if action == "activity-update" {
			child.Flags().String("activity", "", "Activity ID")
			_ = child.MarkFlagRequired("activity")
		}
		if action == "history" {
			child.Flags().String("day", "", "Date in Asia/Shanghai (YYYY-MM-DD)")
		}
		command.AddCommand(child)
	}
	rootCmd.AddCommand(command)
}

func waitJumpserver(ctx context.Context, client *cli.APIClient, id string, interval, duration time.Duration) (map[string]any, error) {
	path := "/api/jumpserver/operations/" + url.PathEscape(id)
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	timer := time.NewTimer(duration)
	defer timer.Stop()
	for {
		var result map[string]any
		if err := client.GetJSON(ctx, path, &result); err != nil {
			return nil, err
		}
		if result["status"] == "running" {
			if err := client.PostJSON(ctx, path+"/refresh", map[string]any{}, &result); err != nil {
				return nil, err
			}
		}
		switch result["status"] {
		case "pending_review", "submitting", "running":
		default:
			return result, nil
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-timer.C:
			return result, nil
		case <-ticker.C:
		}
	}
}
