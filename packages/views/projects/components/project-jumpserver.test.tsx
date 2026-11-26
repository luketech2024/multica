import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { renderWithI18n } from "../../test/i18n";
import { ProjectJumpserver } from "./project-jumpserver";

const mock = vi.hoisted(() => ({
  role: "member",
  binding: null as unknown,
  submit: vi.fn(),
  save: vi.fn(),
  operations: [] as unknown[],
}));
vi.mock("@multica/core/hooks", () => ({ useWorkspaceId: () => "workspace" }));
vi.mock("@multica/core/permissions", () => ({
  useCurrentMember: () => ({ role: mock.role }),
}));
vi.mock("@multica/core/api", () => ({
  api: {
    getJumpserverBinding: async () => ({ binding: mock.binding }),
    listJumpserverOperations: async () => ({ operations: mock.operations }),
    submitJumpserverOperation: (...args: unknown[]) => mock.submit(...args),
    saveJumpserverBinding: (...args: unknown[]) => mock.save(...args),
    listJumpserverConnections: async () => ({ connections: [{ id: "connection", name: "JumpServer" }] }),
    listAgents: async () => [{ id: "reviewer", name: "Security", runtime_id: "runtime" }],
    getJumpserverAsset: async () => ({ id: "asset", name: "Application", address: "10.0.0.1", accounts: [{ name: "App", username: "app" }] }),
  },
}));
let client: QueryClient;
beforeEach(() => {
  mock.role = "member";
  mock.binding = null;
  mock.operations = [];
  mock.submit.mockReset();
  mock.save.mockReset();
  client = new QueryClient({
    defaultOptions: { queries: { retry: false }, mutations: { retry: false } },
  });
});

it("saves configuration with no log paths or deployment scripts", async () => {
  mock.role = "owner";
  const config = {
    reviewer_id: "reviewer", targets: [{ asset_id: "asset", account: "app" }],
    operations: ["logs", "deploy"], deploy_script: "", health_script: "",
    log_files: [], max_lines: 1000, max_bytes: 65536,
  };
  mock.binding = { project_id: "project", connection_id: "connection", revision: 1, config };
  mock.save.mockResolvedValue({ binding: mock.binding });
  mount();
  await screen.findByText(/Ask your operations agent/);
  fireEvent.click(screen.getByRole("button", { name: "Configure" }));
  await screen.findByText("Application · 10.0.0.1");
  expect(screen.queryByRole("textbox")).not.toBeInTheDocument();
  fireEvent.click(screen.getByRole("button", { name: "Save" }));
  await waitFor(() => expect(mock.save).toHaveBeenCalledWith("project", {
    connection_id: "connection", expected_revision: 1, config,
  }));
});
afterEach(() => {
  cleanup();
  client.clear();
});
function mount() {
  renderWithI18n(
    <QueryClientProvider client={client}>
      <ProjectJumpserver projectId="project" />
    </QueryClientProvider>,
  );
}

it("requires a binding and hides configuration from members", async () => {
  mount();
  expect(
    await screen.findByText(
      "Ask a workspace administrator to bind a connection.",
    ),
  ).toBeVisible();
  expect(
    screen.queryByRole("button", { name: "Configure" }),
  ).not.toBeInTheDocument();
  expect(
    screen.queryByRole("button", { name: "Submit for review" }),
  ).not.toBeInTheDocument();
});

it("keeps a bound project focused on configuration and conversational operations", async () => {
  mock.binding = {
    project_id: "project",
    connection_id: "connection",
    revision: 1,
    config: {
      reviewer_id: "reviewer",
      targets: [{ asset_id: "asset", account: "app" }],
      operations: ["logs", "deploy"],
      deploy_script: "",
      health_script: "",
      log_files: [],
      max_lines: 1000,
      max_bytes: 65536,
    },
  };
  mount();
  expect(await screen.findByText(/Ask your operations agent/)).toBeVisible();
  expect(screen.getByText("asset · app")).toBeVisible();
  expect(
    screen.queryByRole("button", { name: "Submit for review" }),
  ).not.toBeInTheDocument();
  expect(screen.queryByLabelText("Log file")).not.toBeInTheDocument();
  expect(screen.queryByLabelText("Keyword (optional)")).not.toBeInTheDocument();
  expect(mock.submit).not.toHaveBeenCalled();
});
