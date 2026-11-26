import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, screen } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { renderWithI18n } from "../../test/i18n";
import { ProjectOperationsHistory } from "./project-operations-history";

vi.mock("@multica/core/hooks", () => ({ useWorkspaceId: () => "workspace" }));
vi.mock("@multica/core/paths", () => ({
  useWorkspacePaths: () => ({
    issueDetail: (id: string) => `/test/issues/${id}`,
  }),
}));
vi.mock("../../navigation", () => ({
  AppLink: ({
    href,
    children,
  }: {
    href: string;
    children: React.ReactNode;
  }) => <a href={href}>{children}</a>,
}));
const now = new Date().toISOString();
vi.mock("@multica/core/api", () => ({
  api: {
    getJumpserverHistory: async () => ({
      day: "2026-11-26",
      timezone: "Asia/Shanghai",
      activities: [
        {
          id: "objective",
          title: "Database diagnosis",
          summary: "Container connection works",
          completed_at: now,
          created_at: now,
        },
      ],
      operations: ["hostname", "uptime"].map((command, i) => ({
        id: `op-${i}`,
        activity_id: "objective",
        request: { command, asset_id: "host", account: "app" },
        status: "succeeded",
        audit_status: "not_required",
        created_at: now,
        output: "diagnostic output",
      })),
    }),
  },
}));
afterEach(cleanup);
it("groups executions under one objective and expands their evidence", async () => {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false, gcTime: 0 } },
  });
  renderWithI18n(
    <QueryClientProvider client={client}>
      <ProjectOperationsHistory projectId="project" />
    </QueryClientProvider>,
  );
  expect(await screen.findByText("Database diagnosis")).toBeVisible();
  expect(screen.getAllByRole("article")).toHaveLength(1);
  expect(screen.getByText("Container connection works")).toBeVisible();
  fireEvent.click(screen.getByText("Execution details · 2"));
  expect(screen.getByText("hostname")).toBeVisible();
  expect(screen.getByText("uptime")).toBeVisible();
  client.clear();
});
