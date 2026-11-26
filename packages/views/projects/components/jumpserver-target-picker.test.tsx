import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, screen } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { renderWithI18n } from "../../test/i18n";
import { JumpserverTargetPicker } from "./jumpserver-target-picker";

const lookup = vi.hoisted(() => vi.fn());
vi.mock("@multica/core/hooks", () => ({ useWorkspaceId: () => "workspace" }));
vi.mock("@multica/core/api", () => ({ api: { getJumpserverAsset: lookup } }));
const assetId = "00000000-0000-0000-0000-000000000005";
let client: QueryClient;
afterEach(() => {
  cleanup();
  client.clear();
  lookup.mockReset();
});

function mount() {
  client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  renderWithI18n(
    <QueryClientProvider client={client}>
      <JumpserverTargetPicker
        connectionId="connection"
        assetId={assetId}
        account="legacy-user"
        onChange={vi.fn()}
      />
    </QueryClientProvider>,
  );
}

it("keeps existing bindings visible when lookup is unavailable", async () => {
  lookup.mockRejectedValue(new Error("JumpServer unavailable"));
  mount();
  expect(await screen.findByRole("alert")).toHaveTextContent(
    "JumpServer unavailable",
  );
  expect(
    screen.getByRole("combobox", { name: "Asset" }),
  ).toHaveTextContent(assetId);
  expect(
    screen.getByRole("combobox", { name: "Asset account" }),
  ).toHaveTextContent("legacy-user");
});

it("resolves a saved asset outside the search page without dropping its saved account", async () => {
  lookup.mockResolvedValue({
    id: assetId,
    name: "Saved asset",
    address: "10.0.0.8",
    accounts: [],
  });
  mount();
  expect(await screen.findByText("Saved asset · 10.0.0.8")).toBeVisible();
  expect(
    screen.getByRole("combobox", { name: "Asset account" }),
  ).toHaveTextContent("legacy-user");
  expect(lookup).toHaveBeenCalledWith("connection", assetId);
});
