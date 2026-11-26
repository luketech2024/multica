import { z } from "zod";
import { parseWithFallback } from "../api/schema";

export const JumpserverAssetSchema = z.object({
  id: z
    .string()
    .regex(/^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i),
  name: z.string(),
  address: z.string(),
});
export const JumpserverAssetsSchema = z.object({
  count: z.number().int().nonnegative(),
  results: z.array(JumpserverAssetSchema),
});
export const JumpserverAssetDetailSchema = JumpserverAssetSchema.extend({
  accounts: z.array(
    z.object({ name: z.string(), username: z.string().min(1) }),
  ),
});

export const JumpserverConnectionSchema = z.object({
  id: z.string(),
  name: z.string(),
  base_url: z.string(),
  org_id: z.string(),
  ops_user_id: z.string(),
  audit_user_id: z.string(),
  revision: z.number(),
});
export const JumpserverConnectionsSchema = z.object({
  connections: z.array(JumpserverConnectionSchema),
  encryption_configured: z.boolean(),
});
export const JumpserverConfigSchema = z.object({
  reviewer_id: z.string(),
  targets: z.array(z.object({ asset_id: z.string(), account: z.string() })),
  operations: z.array(z.string()),
  deploy_script: z.string(),
  health_script: z.string(),
  log_files: z.array(z.string()),
  max_lines: z.number(),
  max_bytes: z.number(),
});
export const JumpserverBindingSchema = z.object({
  binding: z
    .object({
      project_id: z.string(),
      connection_id: z.string(),
      revision: z.number(),
      config: JumpserverConfigSchema,
    })
    .nullable(),
});
export const JumpserverRequestSchema = z.object({
  activity_id: z.string().optional(),
  request_key: z.string().optional(),
  command: z.string().default(""),
  asset_id: z.string(),
  account: z.string(),
  type: z.string(),
  version: z.string().default(""),
  log_file: z.string().default(""),
  keyword: z.string().default(""),
  lines: z.number().default(100),
});
export const JumpserverOperationSchema = z.object({
  id: z.string(),
  project_id: z.string(),
  connection_id: z.string(),
  request: JumpserverRequestSchema,
  command: z.string(),
  status: z.string(),
  review_reason: z.string().default(""),
  review_issue_id: z.string().nullable().default(null),
  review_task_id: z.string().nullable().default(null),
  activity_id: z.string().nullable().default(null),
  execution_id: z.string().default(""),
  output: z.string().default(""),
  truncated: z.boolean().default(false),
  audit_status: z.string().default("pending"),
  audit_reason: z.string().default(""),
  audit_record: z.unknown().nullable().optional(),
  error: z.string().default(""),
  created_at: z.string(),
});
export const JumpserverOperationsSchema = z.object({
  operations: z.array(JumpserverOperationSchema),
});
export type JumpserverConfig = z.infer<typeof JumpserverConfigSchema>;
export type JumpserverConnection = z.infer<typeof JumpserverConnectionSchema>;
export type JumpserverBinding = z.infer<
  typeof JumpserverBindingSchema
>["binding"];
export type JumpserverRequest = z.infer<typeof JumpserverRequestSchema>;
export type JumpserverOperation = z.infer<typeof JumpserverOperationSchema>;
export type JumpserverConnectionInput = {
  name: string;
  base_url: string;
  org_id: string;
  expected_revision: number;
  credentials: {
    ops: { id: string; secret: string };
    audit: { id: string; secret: string };
  };
};
export type JumpserverBindingInput = {
  connection_id: string;
  config: JumpserverConfig;
  expected_revision: number;
};

export function parseJumpserver<T>(
  data: unknown,
  schema: z.ZodType<T>,
  endpoint: string,
): T {
  const parsed = parseWithFallback<T | null>(data, schema, null, { endpoint });
  if (parsed === null) throw new Error("Invalid JumpServer response");
  return parsed;
}

export const JumpserverActivitySchema = z.object({
  id: z.string(),
  project_id: z.string(),
  title: z.string(),
  summary: z.string().default(""),
  chat_session_id: z.string().nullable().default(null),
  completed_at: z.string().nullable().default(null),
  created_at: z.string(),
  updated_at: z.string(),
});
export const JumpserverHistorySchema = z.object({
  day: z.string(),
  timezone: z.string(),
  activities: z.array(JumpserverActivitySchema),
  operations: z.array(JumpserverOperationSchema),
});
export type JumpserverHistory = z.infer<typeof JumpserverHistorySchema>;
