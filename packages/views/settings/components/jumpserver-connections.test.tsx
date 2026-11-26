import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, screen, waitFor, within } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { renderWithI18n } from "../../test/i18n";
import { JumpserverConnections } from "./jumpserver-connections";

const mock = vi.hoisted(() => ({ configured: true, save: vi.fn(), savedSecret: "" }));
vi.mock("@multica/core/hooks", () => ({ useWorkspaceId: () => "workspace" }));
vi.mock("@multica/core/api", () => ({ api: {
  listJumpserverConnections: async () => ({ connections: [], encryption_configured: mock.configured }),
  saveJumpserverConnection: (data: { credentials: { ops: { secret: string } } }) => { mock.savedSecret = data.credentials.ops.secret; return mock.save(data); },
} }));
let client: QueryClient;
function mount() {
  client = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
  renderWithI18n(<QueryClientProvider client={client}><JumpserverConnections /></QueryClientProvider>);
}
afterEach(() => { cleanup(); client.clear(); mock.save.mockReset(); mock.configured = true; });

it("requires encryption before accepting credentials", async () => {
  mock.configured = false;
  mount();
  await screen.findByRole("alert");
  expect(screen.getByRole("button", { name: "Add connection" })).toBeDisabled();
});

it("saves both identities and clears secrets from mutation variables", async () => {
  mock.save.mockResolvedValue({ connections: [], encryption_configured: true });
  mount();
  const add = screen.getByRole("button", { name: "Add connection" });
  await waitFor(() => expect(add).toBeEnabled());
  fireEvent.click(add);
  fireEvent.change(screen.getByLabelText("Name"), { target: { value: "Test instance" } });
  fireEvent.change(screen.getByLabelText("JumpServer URL"), { target: { value: "https://instance.test" } });
  expect(screen.getByText(/The account may have additional permissions in JumpServer/)).toBeVisible();
  for (const label of ["Operations account", "Audit account"]) {
    const group = screen.getByRole("group", { name: label });
    fireEvent.change(within(group).getByLabelText("Access Key ID"), { target: { value: label === "Operations account" ? "ops-id" : "audit-id" } });
    fireEvent.change(within(group).getByLabelText("Access Key Secret"), { target: { value: "test-secret" } });
  }
  fireEvent.click(screen.getByRole("button", { name: "Save" }));
  await waitFor(() => expect(screen.queryByRole("group", { name: "Operations account" })).not.toBeInTheDocument());
  expect(mock.savedSecret).toBe("test-secret");
  expect(mock.save.mock.calls[0]?.[0].credentials.ops.secret).toBe("");
  expect(mock.save.mock.calls[0]?.[0].credentials.audit.secret).toBe("");
});
