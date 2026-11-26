"use client";

import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { useWorkspaceId } from "@multica/core/hooks";
import { useCurrentMember } from "@multica/core/permissions";
import { agentListOptions } from "@multica/core/workspace/queries";
import {
  jumpserverConnectionsOptions,
  jumpserverBindingOptions,
  useSaveJumpserverBinding,
  type JumpserverBinding,
  type JumpserverConfig,
} from "@multica/core/workbench/jumpserver";
import { Button } from "@multica/ui/components/ui/button";
import { JumpserverTargetPicker } from "./jumpserver-target-picker";
import { ConfigurationSelect } from "./configuration-select";
import { useT } from "../../i18n";

const emptyConfig: JumpserverConfig = {
  reviewer_id: "",
  targets: [],
  operations: ["logs", "deploy"],
  deploy_script: "",
  health_script: "",
  log_files: [],
  max_lines: 1000,
  max_bytes: 65536,
};

function BindingEditor({
  projectId,
  binding,
  onClose,
}: {
  projectId: string;
  binding: JumpserverBinding;
  onClose: () => void;
}) {
  const { t } = useT("projects");
  const wsId = useWorkspaceId();
  const connections = useQuery(jumpserverConnectionsOptions(wsId));
  const agents = useQuery(agentListOptions(wsId));
  const save = useSaveJumpserverBinding(wsId, projectId);
  const [connectionId, setConnectionId] = useState(
    binding?.connection_id ?? "",
  );
  const [config, setConfig] = useState(binding?.config ?? emptyConfig);
  const [targets, setTargets] = useState(
    (binding?.config.targets ?? [{ asset_id: "", account: "" }]).map(
      (target) => ({ ...target, rowId: crypto.randomUUID() }),
    ),
  );
  const [error, setError] = useState("");
  const submit = async () => {
    setError("");
    try {
      await save.mutateAsync({
        connection_id: connectionId,
        expected_revision: binding?.revision ?? 0,
        config: {
          ...config,
          targets: targets.map(({ asset_id, account }) => ({
            asset_id,
            account,
          })),
        },
      });
      onClose();
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : String(cause));
    }
  };
  return (
    <form
      onSubmit={(event) => {
        event.preventDefault();
        void submit();
      }}
      className="rounded-xl border p-4"
    >
      <fieldset className="grid gap-3" disabled={save.isPending}>
        <ConfigurationSelect
          label={t(($) => $.jumpserver.connection)}
          value={connectionId}
          onChange={(value) => {
            if (value === connectionId) return;
            setConnectionId(value);
            setTargets([
              { asset_id: "", account: "", rowId: crypto.randomUUID() },
            ]);
          }}
          items={(connections.data?.connections ?? []).map((connection) => ({
            value: connection.id,
            label: connection.name,
          }))}
        />
        <ConfigurationSelect
          label={t(($) => $.jumpserver.reviewer)}
          value={config.reviewer_id}
          onChange={(value) => setConfig({ ...config, reviewer_id: value })}
          items={(agents.data ?? [])
            .filter((agent) => !!agent.runtime_id && !agent.archived_at)
            .map((agent) => ({ value: agent.id, label: agent.name }))}
        />
        {targets.map((target, index) => (
          <div className="flex flex-wrap items-end gap-2" key={target.rowId}>
            <JumpserverTargetPicker
              connectionId={connectionId}
              assetId={target.asset_id}
              account={target.account}
              onChange={(asset_id, account) =>
                setTargets(
                  targets.map((item, i) =>
                    i === index ? { ...item, asset_id, account } : item,
                  ),
                )
              }
            />
            <Button
              type="button"
              variant="ghost"
              disabled={targets.length === 1}
              onClick={() => setTargets(targets.filter((_, i) => i !== index))}
            >
              {t(($) => $.jumpserver.remove)}
            </Button>
          </div>
        ))}
        <Button
          type="button"
          variant="outline"
          onClick={() =>
            setTargets([
              ...targets,
              { asset_id: "", account: "", rowId: crypto.randomUUID() },
            ])
          }
        >
          {t(($) => $.jumpserver.add_target)}
        </Button>
        <div className="flex gap-4">
          {(["deploy", "logs"] as const).map((type) => (
            <label key={type} className="flex items-center gap-2">
              <input
                type="checkbox"
                checked={config.operations.includes(type)}
                onChange={(event) =>
                  setConfig({
                    ...config,
                    operations: event.target.checked
                      ? [...config.operations, type]
                      : config.operations.filter((value) => value !== type),
                  })
                }
              />
              {type === "deploy"
                ? t(($) => $.jumpserver.deploy)
                : t(($) => $.jumpserver.logs)}
            </label>
          ))}
        </div>
        <div className="flex gap-2">
          <Button
            type="submit"
            disabled={
              !connectionId ||
              !config.reviewer_id ||
              targets.some((target) => !target.asset_id || !target.account)
            }
            aria-busy={save.isPending}
          >
            {t(($) => $.jumpserver.save)}
          </Button>
          <Button type="button" variant="outline" onClick={onClose}>
            {t(($) => $.jumpserver.cancel)}
          </Button>
        </div>
      </fieldset>
      {(error || connections.error || agents.error) && (
        <p role="alert">
          {error || connections.error?.message || agents.error?.message}
        </p>
      )}
    </form>
  );
}

export function ProjectJumpserver({ projectId }: { projectId: string }) {
  const { t } = useT("projects");
  const wsId = useWorkspaceId();
  const { role } = useCurrentMember(wsId);
  const binding = useQuery(jumpserverBindingOptions(wsId, projectId));
  const [editing, setEditing] = useState(false);
  return (
    <section className="mb-6 grid gap-4">
      <div className="flex items-center justify-between gap-3">
        <h2 className="text-heading-sm font-medium">
          {t(($) => $.jumpserver.title)}
        </h2>
        {(role === "owner" || role === "admin") && (
          <Button
            variant="outline"
            disabled={binding.isPending || binding.isError}
            onClick={() => setEditing(!editing)}
          >
            {t(($) => $.jumpserver.configure)}
          </Button>
        )}
      </div>
      {binding.isPending && <p>{t(($) => $.jumpserver.loading)}</p>}
      {binding.error && <p role="alert">{binding.error.message}</p>}
      {editing && (
        <BindingEditor
          projectId={projectId}
          binding={binding.data?.binding ?? null}
          onClose={() => setEditing(false)}
        />
      )}
      {binding.isSuccess && (
        <p className="text-caption text-muted-foreground">
          {binding.data.binding
            ? t(($) => $.jumpserver.conversation_help)
            : t(($) => $.jumpserver.unbound)}
        </p>
      )}
      {!editing && binding.data?.binding && (
        <ul className="grid gap-1 text-caption">
          {binding.data.binding.config.targets.map((target) => (
            <li
              key={`${target.asset_id}/${target.account}`}
              className="break-all"
            >
              {target.asset_id} · {target.account}
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}
