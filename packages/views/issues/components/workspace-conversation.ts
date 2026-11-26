import type { AgentTask, Issue, TimelineEntry } from "@multica/core/types";
import { buildCommentRunView, isActiveCommentRun, orderTimelineWithRuns, type CommentRun } from "./comment-runs";

export type ConversationSource = {
  issue: Issue;
  timeline: readonly TimelineEntry[];
  runs: readonly AgentTask[];
};

export type ConversationMessage = {
  source: Issue;
  id: string;
  time: string;
  entry?: TimelineEntry;
  run?: CommentRun;
  runs: CommentRun[];
  replies: TimelineEntry[];
};

export function requirementsConversationTime(issue: Issue, timeline: readonly TimelineEntry[]): string {
  const criteria = issue.acceptance_criteria;
  const publication = timeline.filter((entry) => {
    if (entry.type !== "activity" || entry.action !== "requirements_updated") return false;
    const after = entry.details?.after;
    if (!after || typeof after !== "object" || !("items" in after)
      || !Array.isArray(after.items) || after.items.length === 0) return false;
    return ("version" in after ? after.version : 1) === criteria?.version
      && ("draft_revision" in after ? after.draft_revision : undefined) === criteria?.draft_revision;
  }).sort((left, right) => Date.parse(left.created_at) - Date.parse(right.created_at))[0];
  // Old tasks may lack publication activity. Their creation time is stable
  // across later comments and checkbox updates, unlike issue.updated_at.
  return publication?.created_at ?? issue.created_at;
}

export function conversationRows(sources: ConversationSource[]): ConversationMessage[] {
  return sources.flatMap(({ issue, timeline, runs }) => {
    const view = buildCommentRunView(runs, timeline);
    const byId = new Map(view.timeline.map((entry) => [entry.id, entry]));
    const entries = view.timeline.filter((entry) => entry.type === "comment"
      || (entry.type === "activity" && entry.action === "execution_control"));
    const turns = new Map([...view.runs.values()].flat().concat(view.standaloneRuns)
      .map((run) => [run.task.id, run]));
    return orderTimelineWithRuns(entries, [...turns.values()], byId).map((item): ConversationMessage => {
      const run = "task" in item ? item : undefined;
      const entry = "task" in item ? (item.hasReply ? byId.get(item.commentId ?? "") : undefined) : item;
      return {
        source: issue,
        id: entry?.id ?? run!.task.id,
        time: entry?.created_at ?? (isActiveCommentRun(run!.task)
          ? run!.task.started_at ?? run!.task.created_at
          : run!.task.completed_at ?? run!.task.started_at ?? run!.task.created_at),
        entry, run,
        runs: run ? [run] : [],
        replies: [],
      };
    });
  }).sort((left, right) => Date.parse(left.time) - Date.parse(right.time) || left.id.localeCompare(right.id));
}
