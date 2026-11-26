// @vitest-environment node
import { expect, it } from "vitest";
import type { AcceptanceCriteria, AgentTask, Issue, TimelineEntry } from "@multica/core/types";
import { conversationRows, requirementsConversationTime } from "./workspace-conversation";

function comment(id: string, created_at: string, fields: Partial<TimelineEntry> = {}): TimelineEntry {
  return { id, created_at, type: "comment", actor_type: "member", content: id, ...fields } as TimelineEntry;
}

it("places late replies at their own time across parent and child conversations", () => {
  const prompt = comment("prompt", "2026-11-13T10:00:00+08:00");
  const intervening = comment("intervening", "2026-11-13T02:01:00Z");
  const reply = comment("reply", "2026-11-13T10:02:00+08:00", {
    parent_id: prompt.id, actor_type: "agent", source_task_id: "run",
  });
  const followup = comment("followup", "2026-11-13T10:03:00+08:00", { parent_id: prompt.id });
  const run = { id: "run", issue_id: "child", status: "completed", created_at: prompt.created_at,
    trigger_comment_id: prompt.id, delivered_comment_ids: [prompt.id], completed_at: reply.created_at } as AgentTask;
  const rows = conversationRows([
    { issue: { id: "parent" } as Issue, timeline: [intervening], runs: [] },
    { issue: { id: "child" } as Issue, timeline: [prompt, reply, followup], runs: [run] },
  ]);
  expect(rows.map((row) => row.id)).toEqual(["prompt", "intervening", "reply", "followup"]);
  expect(rows.every((row) => row.replies.length === 0)).toBe(true);
  expect(rows[2]?.run?.task.id).toBe("run");
  expect(rows[0]?.runs).toEqual([]);
});

it("keeps a running turn after its input without rendering the input twice", () => {
  const prompt = comment("prompt", "2026-11-13T10:00:00+08:00");
  const run = { id: "run", issue_id: "child", status: "running", created_at: "2026-11-13T10:00:01+08:00",
    trigger_comment_id: prompt.id, delivered_comment_ids: [prompt.id] } as AgentTask;
  const rows = conversationRows([{ issue: { id: "child" } as Issue, timeline: [prompt], runs: [run] }]);
  expect(rows.map((row) => row.id)).toEqual(["prompt", "run"]);
  expect(rows[1]?.entry).toBeUndefined();
});

it("renders an unprompted run's published response only once", () => {
  const reply = comment("reply", "2026-11-13T10:02:00+08:00", { actor_type: "agent", source_task_id: "run" });
  const run = { id: "run", issue_id: "child", status: "completed", created_at: "2026-11-13T10:00:00+08:00",
    completed_at: reply.created_at } as AgentTask;
  const rows = conversationRows([{ issue: { id: "child" } as Issue, timeline: [reply], runs: [run] }]);
  expect(rows.map((row) => row.id)).toEqual(["reply"]);
});

it("places the newly started execution after the previous run's final reply", () => {
  const reply = comment("reply", "2026-11-13T17:59:15+08:00", { actor_type: "agent", source_task_id: "previous" });
  const previous = { id: "previous", issue_id: "issue", status: "completed", created_at: "2026-11-13T17:57:04+08:00",
    completed_at: "2026-11-13T17:59:21+08:00" } as AgentTask;
  const next = { id: "next", issue_id: "issue", status: "running", created_at: "2026-11-13T17:59:10+08:00",
    started_at: "2026-11-13T17:59:21+08:00" } as AgentTask;
  const rows = conversationRows([{ issue: { id: "issue" } as Issue, timeline: [reply], runs: [previous, next] }]);
  expect(rows.map((row) => row.id)).toEqual(["reply", "next"]);
});

it("keeps a finished run without a reply at its completion time", () => {
  const followup = comment("followup", "2026-11-13T10:01:00+08:00");
  const run = { id: "run", issue_id: "issue", status: "failed", created_at: "2026-11-13T10:00:00+08:00",
    completed_at: "2026-11-13T10:02:00+08:00" } as AgentTask;
  expect(conversationRows([{ issue: { id: "issue" } as Issue, timeline: [followup], runs: [run] }])
    .map((row) => row.id)).toEqual(["followup", "run"]);
});

it("anchors the current requirements draft to publication rather than later checks or comments", () => {
  const issue = { id: "issue", created_at: "2026-11-13T17:11:38+08:00", updated_at: "2026-11-13T18:00:00+08:00",
    acceptance_criteria: { version: 1, draft_revision: 2 } as AcceptanceCriteria } as Issue;
  const publication = (id: string, created_at: string, draft_revision: number): TimelineEntry => ({
    id, type: "activity", actor_type: "agent", actor_id: "agent", action: "requirements_updated", created_at,
    details: { after: { version: 1, draft_revision, items: [{ id: "A-01" }] } },
  });
  const timeline = [
    publication("check", "2026-11-13T17:59:08+08:00", 2),
    publication("old-draft", "2026-11-13T17:55:44+08:00", 1),
    publication("draft", "2026-11-13T17:59:03+08:00", 2),
    comment("followup", "2026-11-13T18:00:00+08:00"),
  ];
  expect(requirementsConversationTime(issue, timeline)).toBe("2026-11-13T17:59:03+08:00");
  expect(requirementsConversationTime(issue, [])).toBe(issue.created_at);
});
