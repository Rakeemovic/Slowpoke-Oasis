import { expect, test, type Page } from "@playwright/test";

import { euros, expectHome, expectMoney, moduleTile, openMe, register, uniqueUsername } from "./helpers";

/** Opens a module from the hub, checks its screen and goes back to the hub. */
async function visit(page: Page, tile: string, check: () => Promise<void>): Promise<void> {
  await moduleTile(page, tile).click();
  await check();
  await page.goBack();
  await expectHome(page);
}

test("the hub leads to every module and to search", async ({ page }) => {
  await register(page, uniqueUsername("hub"));

  // A new ledger has nothing to spend, but the tile still shows the glance.
  await expect(moduleTile(page, "Money")).toContainText(euros("0,00"));
  await expect(moduleTile(page, "Money")).toContainText("safe to spend today");
  await visit(page, "Money", () => expectMoney(page));

  await visit(page, "Quests", async () => {
    await expect(page.getByRole("heading", { name: "Quests", exact: true })).toBeVisible();
    await expect(page.getByRole("button", { name: "Pick from backlog" })).toBeVisible();
  });
  await visit(page, "Market", async () => {
    await expect(page.getByRole("heading", { name: "Market", exact: true })).toBeVisible();
    await expect(moduleTile(page, "Money")).toBeHidden();
    await expect(page.getByText("Nothing on this list yet")).toBeVisible();
  });
  await visit(page, "Oasis", async () => {
    await expect(page.getByRole("heading", { name: "Teahouse", exact: true })).toBeVisible();
    await expect(moduleTile(page, "Money")).toBeHidden();
  });

  await page.getByRole("button", { name: "Search bookings" }).click();
  await expect(page.getByText("Search your bookings")).toBeVisible();
});

test("the tiles use plain words without game terms", async ({ page }) => {
  await register(page, uniqueUsername("hub"));
  await openMe(page);
  await page.getByRole("switch", { name: "Game terms" }).click();

  await page.getByRole("tab", { name: "Home", exact: true }).click();
  await expect(moduleTile(page, "Tasks")).toBeVisible();
  await expect(moduleTile(page, "Tasks")).toContainText("0 points");
  await expect(moduleTile(page, "Tasks")).toContainText("Level 1 · Stage 1");
  await expect(moduleTile(page, "Home")).toBeVisible();
  await expect(moduleTile(page, "Shopping")).toBeVisible();
  await expect(moduleTile(page, "Quests")).toHaveCount(0);
  await expect(moduleTile(page, "Market")).toHaveCount(0);
  await expect(moduleTile(page, "Oasis")).toHaveCount(0);
});
