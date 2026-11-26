import { createServer, type Server } from "node:http";
import { test, expect } from "@playwright/test";
import { createTestApi, loginAsDefault } from "./helpers";
import type { TestApiClient } from "./fixtures";

test.describe("JumpServer configuration", () => {
  test.use({ locale: "en-US" });
  let api: TestApiClient;
  let upstream: Server;
  test.afterEach(async () => {
    await api?.cleanup();
    if (upstream)
      await new Promise<void>((resolve, reject) =>
        upstream.close((error) => (error ? reject(error) : resolve())),
      );
  });

  test("saves masked credentials and exposes project configuration after reload", async ({
    page,
  }) => {
    test.setTimeout(120000);
    const firstAsset = {
      id: "00000000-0000-0000-0000-000000000005",
      name: "Application alpha",
      address: "10.0.0.1",
    };
    const secondAsset = {
      id: "00000000-0000-0000-0000-000000000006",
      name: "Application beta",
      address: "10.0.0.2",
    };
    const searches: string[] = [];
    upstream = createServer((request, response) => {
      response.setHeader("Content-Type", "application/json");
      const url = new URL(request.url!, "http://fixture");
      if (url.pathname.startsWith("/api/v1/perms/users/self/assets/")) {
        expect(request.headers.authorization).toContain(
          'keyId="00000000-0000-0000-0000-000000000001"',
        );
        if (url.pathname === "/api/v1/perms/users/self/assets/") {
          const search = url.searchParams.get("search") ?? "";
          searches.push(search);
          const results = [firstAsset, secondAsset].filter((asset) =>
            `${asset.name} ${asset.address}`
              .toLowerCase()
              .includes(search.toLowerCase()),
          );
          const offset = Number(url.searchParams.get("offset"));
          response.end(
            JSON.stringify({
              count: results.length,
              results: results.slice(offset, offset + 1),
            }),
          );
        } else {
          const asset = url.pathname.includes(secondAsset.id)
            ? secondAsset
            : firstAsset;
          response.end(
            JSON.stringify({
              ...asset,
              permed_accounts: [
                {
                  name: "Application account",
                  username: asset === firstAsset ? "app" : "deploy",
                },
              ],
            }),
          );
        }
        return;
      }
      if (request.url !== "/api/v1/users/profile/permissions/") {
        response.writeHead(404).end();
        return;
      }
      const audit = request.headers.authorization?.includes(
        'keyId="00000000-0000-0000-0000-000000000002"',
      );
      response.setHeader("Content-Type", "application/json");
      response.end(
        JSON.stringify({
          id: audit ? "audit" : "operations",
          perms: audit
            ? [
                "audits.view_joblog",
                "ops.add_job",
                "ops.change_job",
                "ops.delete_job",
                "terminal.connect_terminal",
                "authentication.add_accesskey",
              ]
            : ["ops.add_job"],
        }),
      );
    });
    await new Promise<void>((resolve) =>
      upstream.listen(0, "127.0.0.1", resolve),
    );
    const address = upstream.address();
    if (!address || typeof address === "string")
      throw new Error("mock server did not start");
    const origin = `http://127.0.0.1:${address.port}`;
    api = await createTestApi();
    api.trackJumpserverFixtureOrigin(origin);
    const project = await api.createProject("JumpServer browser verification");
    const slug = await loginAsDefault(page);
    const errors: string[] = [];
    page.on("pageerror", (error) => errors.push(error.message));
    await page.goto(`/${slug}/settings?tab=code`);
    await page
      .getByRole("button", { name: "Add connection", exact: true })
      .click();
    await page.getByLabel("JumpServer URL", { exact: true }).fill(origin);
    const form = page
      .locator("form")
      .filter({ has: page.getByLabel("JumpServer URL", { exact: true }) });
    await form
      .getByLabel("Name", { exact: true })
      .fill("Browser JumpServer fixture");
    for (const [label, key] of [
      ["Operations account", "00000000-0000-0000-0000-000000000001"],
      ["Audit account", "00000000-0000-0000-0000-000000000002"],
    ]) {
      const group = form.getByRole("group", { name: label });
      await group.getByLabel("Access Key ID", { exact: true }).fill(key!);
      await group
        .getByLabel("Access Key Secret", { exact: true })
        .fill("browser-fixture-secret");
    }
    const response = page.waitForResponse(
      (res) =>
        res.url().endsWith("/api/jumpserver/connections") &&
        res.request().method() === "POST",
    );
    await form.getByRole("button", { name: "Save", exact: true }).click();
    const saved = await response;
    expect(saved.status()).toBe(200);
    expect(await saved.text()).not.toContain("browser-fixture-secret");
    await expect(
      page.getByText("Browser JumpServer fixture", { exact: true }),
    ).toBeVisible();
    await page.reload();
    await expect(
      page.getByText("Browser JumpServer fixture", { exact: true }),
    ).toBeVisible();
    expect(await page.locator("body").innerText()).not.toContain(
      "browser-fixture-secret",
    );
    await page.goto(`/${slug}/projects/${project.id}`);
    await page
      .getByRole("tab", { name: /Environments and deployments/ })
      .click();
    await expect(
      page.getByText("Ask a workspace administrator to bind a connection."),
    ).toBeVisible();
    const section = page.locator("section").filter({
      has: page.getByRole("heading", {
        name: "JumpServer connection and servers",
      }),
    });
    await section
      .getByRole("button", { name: "Configure", exact: true })
      .click();
    await section
      .getByRole("combobox", { name: "Connection", exact: true })
      .click();
    await page
      .getByRole("option", { name: "Browser JumpServer fixture", exact: true })
      .click();
    await expect(
      section.getByLabel("Allowed log files (one absolute path per line)"),
    ).toHaveCount(0);
    await expect(
      section.getByRole("button", { name: "Submit for review" }),
    ).toHaveCount(0);
    await expect(
      section.getByLabel("Deployment script (absolute path)"),
    ).toHaveCount(0);
    const assetPicker = section.getByRole("combobox", {
      name: "Asset",
      exact: true,
    });
    const accountPicker = section.getByRole("combobox", {
      name: "Asset account",
      exact: true,
    });
    await expect(accountPicker).toBeDisabled();
    await assetPicker.click();
    await expect(
      page.getByRole("option", { name: /Application alpha/ }),
    ).toBeVisible();
    await page.getByRole("button", { name: "Load more", exact: true }).click();
    await expect(
      page.getByRole("option", { name: /Application beta/ }),
    ).toBeVisible();
    await page
      .getByRole("combobox", { name: "Search name or address" })
      .fill("10.0.0.1");
    await page.getByRole("option", { name: /Application alpha/ }).click();
    await accountPicker.click();
    await page
      .getByRole("combobox", { name: "Search name or username" })
      .fill("app");
    await page
      .getByRole("option", { name: "Application account · app", exact: true })
      .click();
    await expect(accountPicker).toHaveText("app");
    await assetPicker.click();
    await page
      .getByRole("combobox", { name: "Search name or address" })
      .fill("10.0.0.2");
    await page.getByRole("option", { name: /Application beta/ }).click();
    await expect(assetPicker).toHaveText("Application beta · 10.0.0.2");
    await expect(accountPicker).toHaveText("Select an account");
    await accountPicker.click();
    await page
      .getByRole("option", {
        name: "Application account · deploy",
        exact: true,
      })
      .click();
    await expect(accountPicker).toHaveText("deploy");
    expect(searches).toContain("10.0.0.1");
    expect(searches).toContain("10.0.0.2");
    await expect(
      section.getByRole("button", { name: "Save", exact: true }),
    ).toBeDisabled();
    await page.screenshot({
      path: ".preview/jumpserver-configuration.png",
      fullPage: true,
    });
    await api.createOperationsActivity(project.id, "Database connection diagnosis");
    await page.getByRole("tab", { name: "Operations history", exact: true }).click();
    await expect(page.getByText("Database connection diagnosis", { exact: true })).toBeVisible();
    await expect(page.getByText("Execution details · 0")).toBeVisible();
    await page.reload();
    await expect(page.getByText("Database connection diagnosis", { exact: true })).toBeVisible();
    await page.getByLabel("Date (Beijing time)").fill("2000-01-01");
    await expect(page.getByText("No operations recorded on this date")).toBeVisible();
    expect(errors).toEqual([]);
  });
});
