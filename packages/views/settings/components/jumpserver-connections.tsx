"use client";

import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { useWorkspaceId } from "@multica/core/hooks";
import {
  jumpserverConnectionsOptions,
  useSaveJumpserverConnection,
  type JumpserverConnection,
  type JumpserverConnectionInput,
} from "@multica/core/workbench/jumpserver";
import { Button } from "@multica/ui/components/ui/button";
import { Input } from "@multica/ui/components/ui/input";
import { useT } from "../../i18n";
import { SettingsSection } from "./settings-layout";

export function JumpserverConnections() {
  const { t } = useT("projects");
  const wsId = useWorkspaceId();
  const connections = useQuery(jumpserverConnectionsOptions(wsId));
  const save = useSaveJumpserverConnection(wsId);
  const [draft, setDraft] = useState<{
    id?: string;
    data: JumpserverConnectionInput;
  }>();
  const [error, setError] = useState("");
  const start = (connection?: JumpserverConnection) => {
    setError("");
    setDraft({
      id: connection?.id,
      data: {
        name: connection?.name ?? "",
        base_url: connection?.base_url ?? "",
        org_id: connection?.org_id ?? "00000000-0000-0000-0000-000000000002",
        expected_revision: connection?.revision ?? 0,
        credentials: {
          ops: { id: "", secret: "" },
          audit: { id: "", secret: "" },
        },
      },
    });
  };
  const submit = async () => {
    if (!draft) return;
    setError("");
    try {
      await save.mutateAsync({
        ...draft,
        data: {
          ...draft.data,
          credentials: {
            ops: { ...draft.data.credentials.ops },
            audit: { ...draft.data.credentials.audit },
          },
        },
      });
      setDraft(undefined);
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : String(cause));
    } finally {
      save.reset();
    }
  };
  const field = (key: "name" | "base_url" | "org_id", label: string) => (
    <label className="grid gap-1" key={key}>
      {label}
      <Input
        required
        value={draft?.data[key] ?? ""}
        onChange={(event) =>
          setDraft(
            (current) =>
              current && {
                ...current,
                data: { ...current.data, [key]: event.target.value },
              },
          )
        }
      />
    </label>
  );
  return (
    <SettingsSection title={t(($) => $.jumpserver.connections)}>
      <div className="space-y-3">
        {connections.isPending && <p>{t(($) => $.jumpserver.loading)}</p>}
        {connections.error && <p role="alert">{connections.error.message}</p>}
        {connections.data && !connections.data.encryption_configured && (
          <p role="alert">{t(($) => $.workbench.encryption_missing)}</p>
        )}
        {connections.data?.connections.map((connection) => (
          <div
            key={connection.id}
            className="flex flex-wrap items-center gap-3 rounded-xl border p-3"
          >
            <span className="font-medium">{connection.name}</span>
            <span className="break-all text-caption text-muted-foreground">
              {connection.base_url}
            </span>
            <Button
              variant="ghost"
              disabled={!!draft}
              onClick={() => start(connection)}
            >
              {t(($) => $.jumpserver.edit)}
            </Button>
          </div>
        ))}
        {!draft && (
          <Button
            variant="outline"
            disabled={!connections.data?.encryption_configured}
            onClick={() => start()}
          >
            {t(($) => $.jumpserver.add_connection)}
          </Button>
        )}
        {draft && (
          <form
            className="grid gap-3 rounded-xl border p-4"
            onSubmit={(event) => {
              event.preventDefault();
              void submit();
            }}
          >
            <fieldset disabled={save.isPending} className="grid gap-3">
              {field(
                "name",
                t(($) => $.jumpserver.name),
              )}
              {field(
                "base_url",
                t(($) => $.jumpserver.url),
              )}
              {field(
                "org_id",
                t(($) => $.jumpserver.organization),
              )}
              {draft.id && (
                <p className="text-caption text-muted-foreground">
                  {t(($) => $.jumpserver.keep_keys)}
                </p>
              )}
              {(["ops", "audit"] as const).map((kind) => (
                <fieldset key={kind} className="grid gap-2">
                  <legend className="font-medium">
                    {kind === "ops"
                      ? t(($) => $.jumpserver.ops_key)
                      : t(($) => $.jumpserver.audit_key)}
                  </legend>
                  {kind === "audit" && (
                    <p className="text-caption text-muted-foreground">
                      {t(($) => $.jumpserver.audit_help)}
                    </p>
                  )}
                  {(["id", "secret"] as const).map((part) => (
                    <label className="grid gap-1" key={part}>
                      {part === "id" ? "Access Key ID" : "Access Key Secret"}
                      <Input
                        type="password"
                        autoComplete="new-password"
                        required={!draft.id}
                        value={draft.data.credentials[kind][part]}
                        onChange={(event) =>
                          setDraft(
                            (current) =>
                              current && {
                                ...current,
                                data: {
                                  ...current.data,
                                  credentials: {
                                    ...current.data.credentials,
                                    [kind]: {
                                      ...current.data.credentials[kind],
                                      [part]: event.target.value,
                                    },
                                  },
                                },
                              },
                          )
                        }
                      />
                    </label>
                  ))}
                </fieldset>
              ))}
              <div className="flex gap-2">
                <Button type="submit" aria-busy={save.isPending}>
                  {t(($) => $.jumpserver.save)}
                </Button>
                <Button
                  type="button"
                  variant="outline"
                  onClick={() => setDraft(undefined)}
                >
                  {t(($) => $.jumpserver.cancel)}
                </Button>
              </div>
            </fieldset>
          </form>
        )}
        {error && <p role="alert">{error}</p>}
      </div>
    </SettingsSection>
  );
}
