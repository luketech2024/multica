"use client";

import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { useWorkspaceId } from "@multica/core/hooks";
import {
  jumpserverHistoryOptions,
  type JumpserverOperation,
} from "@multica/core/workbench/jumpserver";
import { AppLink } from "../../navigation";
import { useWorkspacePaths } from "@multica/core/paths";
import { useT } from "../../i18n";

function beijingDay() {
  return new Intl.DateTimeFormat("en-CA", {
    timeZone: "Asia/Shanghai",
    year: "numeric",
    month: "2-digit",
    day: "2-digit",
  }).format(new Date());
}

export function ProjectOperationsHistory({ projectId }: { projectId: string }) {
  const { t } = useT("projects");
  const wsId = useWorkspaceId();
  const paths = useWorkspacePaths();
  const [day, setDay] = useState(beijingDay);
  const history = useQuery(jumpserverHistoryOptions(wsId, projectId, day));
  const labels: Record<string, string> = {
    pending_review: t(($) => $.operations_history.pending_review),
    submitting: t(($) => $.operations_history.running),
    running: t(($) => $.operations_history.running),
    succeeded: t(($) => $.operations_history.succeeded),
    failed: t(($) => $.operations_history.failed),
    blocked: t(($) => $.operations_history.blocked),
    rejected: t(($) => $.operations_history.rejected),
    unknown: t(($) => $.operations_history.unknown),
    compliant: t(($) => $.operations_history.compliant),
    noncompliant: t(($) => $.operations_history.noncompliant),
    pending: t(($) => $.operations_history.pending_audit),
    not_required: t(($) => $.operations_history.not_required),
  };
  const groups = new Map<string, JumpserverOperation[]>();
  for (const operation of history.data?.operations ?? []) {
    const key = operation.activity_id ?? "";
    const group = groups.get(key) ?? [];
    group.push(operation);
    groups.set(key, group);
  }
  for (const activity of history.data?.activities ?? []) {
    const createdDay = new Intl.DateTimeFormat("en-CA", {
      timeZone: "Asia/Shanghai",
      year: "numeric",
      month: "2-digit",
      day: "2-digit",
    }).format(new Date(activity.created_at));
    if (createdDay === day && !activity.summary && !groups.has(activity.id))
      groups.set(activity.id, []);
  }
  return (
    <section className="grid gap-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <h2 className="text-heading-sm font-medium">
          {t(($) => $.operations_history.title)}
        </h2>
        <label className="flex items-center gap-2 text-caption">
          {t(($) => $.operations_history.date)}
          <input
            type="date"
            value={day}
            onChange={(event) => {
              if (event.target.value) setDay(event.target.value);
            }}
            className="rounded-md border bg-surface px-2 py-1"
          />
        </label>
      </div>
      {history.isPending && <p>{t(($) => $.jumpserver.loading)}</p>}
      {history.error && <p role="alert">{history.error.message}</p>}
      {history.isSuccess && groups.size === 0 && (
        <p className="text-caption text-muted-foreground">
          {t(($) => $.operations_history.empty)}
        </p>
      )}
      {[...groups].map(([id, operations]) => {
        const activity = history.data?.activities.find(
          (item) => item.id === id,
        );
        const attention = operations.find((operation) =>
          ["blocked", "failed", "unknown", "rejected"].includes(
            operation.status,
          ),
        );
        const waiting = operations.some(
          (operation) => operation.status === "pending_review",
        );
        const verifying = operations.some(
          (operation) =>
            operation.status === "succeeded" &&
            operation.audit_status === "pending",
        );
        const status = activity?.completed_at
          ? t(($) => $.operations_history.completed)
          : attention
            ? labels[attention.status]
            : waiting
              ? labels.pending_review
              : verifying
                ? labels.pending
                : t(($) => $.operations_history.open);
        return (
          <article
            key={id}
            className="rounded-xl border border-surface-border p-4"
          >
            <div className="flex flex-wrap items-center justify-between gap-2">
              <h3 className="font-medium">
                {activity?.title ?? t(($) => $.operations_history.unclassified)}
              </h3>
              <span className="text-caption text-muted-foreground">
                {status}
              </span>
            </div>
            {activity?.summary && (
              <p className="mt-2 whitespace-pre-wrap break-words text-caption">
                {activity.summary}
              </p>
            )}
            <details className="mt-3 text-caption">
              <summary className="cursor-pointer">
                {t(($) => $.operations_history.executions)} ·{" "}
                {operations.length}
              </summary>
              <ol className="mt-3 grid gap-3">
                {operations.map((operation) => (
                  <li
                    key={operation.id}
                    className="min-w-0 rounded-md border p-3"
                  >
                    <p>
                      {new Date(operation.created_at).toLocaleTimeString(
                        undefined,
                        { timeZone: "Asia/Shanghai" },
                      )}{" "}
                      · {labels[operation.status] ?? operation.status} ·{" "}
                      {labels[operation.audit_status] ?? operation.audit_status}
                    </p>
                    <p className="mt-1 break-all text-muted-foreground">
                      {operation.request.asset_id} · {operation.request.account}
                    </p>
                    <pre className="mt-2 max-h-56 overflow-auto whitespace-pre-wrap break-all">
                      {operation.request.command || operation.command}
                    </pre>
                    {operation.review_reason && (
                      <p className="mt-2 whitespace-pre-wrap">
                        {operation.review_reason}
                      </p>
                    )}
                    {operation.audit_reason && (
                      <p className="mt-2 whitespace-pre-wrap">
                        {operation.audit_reason}
                      </p>
                    )}
                    {operation.error && <p role="alert">{operation.error}</p>}
                    {operation.output && (
                      <details className="mt-2">
                        <summary className="cursor-pointer">
                          {t(($) => $.operations_history.output)}
                        </summary>
                        <pre className="mt-2 max-h-80 overflow-auto whitespace-pre-wrap break-all">
                          {operation.output}
                        </pre>
                      </details>
                    )}
                    {operation.review_issue_id && (
                      <AppLink
                        href={paths.issueDetail(operation.review_issue_id)}
                        className="mt-2 inline-block underline"
                      >
                        {t(($) => $.operations_history.legacy_review)}
                      </AppLink>
                    )}
                  </li>
                ))}
              </ol>
            </details>
          </article>
        );
      })}
    </section>
  );
}
