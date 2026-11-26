// @vitest-environment node
import { describe, expect, it } from "vitest";
import {
  JumpserverHistorySchema,
  JumpserverAssetsSchema,
  JumpserverAssetDetailSchema,
  JumpserverRequestSchema,
  JumpserverConnectionsSchema,
  JumpserverOperationSchema,
  parseJumpserver,
} from "./jumpserver-schemas";

describe("JumpServer API boundary", () => {
  it("reads conversational commands and preserves structured request defaults", () => {
    const request = { asset_id: "asset", account: "app", type: "logs" };
    expect(
      parseJumpserver(request, JumpserverRequestSchema, "request").command,
    ).toBe("");
    expect(
      parseJumpserver(
        { ...request, command: "journalctl -n 100 --no-pager" },
        JumpserverRequestSchema,
        "request",
      ).command,
    ).toBe("journalctl -n 100 --no-pager");
    expect(() =>
      parseJumpserver(
        { ...request, command: 123 },
        JumpserverRequestSchema,
        "request",
      ),
    ).toThrow("Invalid JumpServer response");
  });
  it("rejects malformed asset and account lookup responses", () => {
    expect(() =>
      parseJumpserver(
        { count: 1, results: [{ id: "bad" }] },
        JumpserverAssetsSchema,
        "assets",
      ),
    ).toThrow("Invalid JumpServer response");
    expect(() =>
      parseJumpserver(
        {
          id: "00000000-0000-0000-0000-000000000005",
          name: "app",
          address: "10.0.0.1",
          accounts: [{ name: "App" }],
        },
        JumpserverAssetDetailSchema,
        "asset",
      ),
    ).toThrow("Invalid JumpServer response");
  });
  it("rejects malformed connections instead of presenting a successful save", () => {
    expect(() =>
      parseJumpserver(
        { connections: [{ id: 1 }], encryption_configured: true },
        JumpserverConnectionsSchema,
        "connections",
      ),
    ).toThrow("Invalid JumpServer response");
  });
  it("keeps unknown operation statuses readable and defaults optional fields", () => {
    const result = parseJumpserver(
      {
        id: "op",
        project_id: "project",
        connection_id: "connection",
        request: { asset_id: "asset", account: "app", type: "logs" },
        command: "tail",
        status: "future_status",
        created_at: "2026-11-24T00:00:00Z",
      },
      JumpserverOperationSchema,
      "operation",
    );
    expect(result.status).toBe("future_status");
    expect(result.audit_status).toBe("pending");
    expect(result.truncated).toBe(false);
    expect(result.review_issue_id).toBeNull();
  });
  it("preserves a direct diagnostic result without requiring an audit", () => {
    const result = parseJumpserver(
      {
        id: "op",
        project_id: "project",
        connection_id: "connection",
        request: {
          asset_id: "asset",
          account: "app",
          type: "logs",
          command: "hostname",
        },
        command: "hostname",
        status: "succeeded",
        audit_status: "not_required",
        review_issue_id: null,
        output: "server",
        created_at: "2026-11-26T00:00:00Z",
      },
      JumpserverOperationSchema,
      "operation",
    );
    expect(result.audit_status).toBe("not_required");
    expect(result.review_issue_id).toBeNull();
    expect(result.output).toBe("server");
  });
  it("strips unexpected credential fields from connection responses", () => {
    const result = parseJumpserver(
      {
        connections: [
          {
            id: "id",
            name: "Instance",
            base_url: "https://example.test",
            org_id: "org",
            ops_user_id: "ops",
            audit_user_id: "audit",
            revision: 1,
            secret: "should never arrive",
          },
        ],
        encryption_configured: true,
      },
      JumpserverConnectionsSchema,
      "connections",
    );
    expect(result.connections[0]).not.toHaveProperty("secret");
  });
});

it("validates operation history and keeps grouping identifiers", () => {
  const record = {
    day: "2026-11-26",
    timezone: "Asia/Shanghai",
    activities: [
      {
        id: "a",
        project_id: "p",
        title: "Connection diagnosis",
        created_at: "2026-11-26",
        updated_at: "2026-11-26",
      },
    ],
    operations: [],
  };
  expect(
    parseJumpserver(record, JumpserverHistorySchema, "history").activities[0]
      ?.completed_at,
  ).toBeNull();
  expect(() =>
    parseJumpserver(
      { ...record, operations: [{}] },
      JumpserverHistorySchema,
      "history",
    ),
  ).toThrow();
});
