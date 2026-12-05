import { expect, test } from "@playwright/test";

import { expectHome, expectMoney, openLedger, register, uniqueUsername } from "./helpers";

test("the bottom bar leads to home, lists, search and me", async ({ page }) => {
  await register(page, uniqueUsername("shell"));

  await page.getByRole("tab", { name: "Lists", exact: true }).click();
  await expect(page.getByText("All your lists in one place")).toBeVisible();

  await page.getByRole("tab", { name: "Search", exact: true }).click();
  await expect(page.getByText("Search is coming")).toBeVisible();

  await page.getByRole("tab", { name: "Me", exact: true }).click();
  await expect(page.getByRole("button", { name: "Sign out" })).toBeVisible();

  await page.getByRole("tab", { name: "Home", exact: true }).click();
  await expectHome(page);
});

test("the + opens the capture sheet, which closes again", async ({ page }) => {
  await register(page, uniqueUsername("shell"));

  await page.getByRole("button", { name: "Add", exact: true }).click();
  const sheet = page.getByRole("dialog", { name: "Add" });
  await expect(sheet.getByText("Coming soon")).toBeVisible();

  await sheet.getByRole("button", { name: "Close" }).click();
  await expect(sheet).toBeHidden();
  await expectHome(page);
});

test("a ledger opens on top of the bar, and back leads home", async ({ page }) => {
  await register(page, uniqueUsername("shell"));
  await openLedger(page, "Personal");
  await expect(page.getByRole("tab", { name: "Me", exact: true })).toBeHidden();

  await page.goBack();
  await expectMoney(page);
  await page.goBack();
  await expectHome(page);
  await expect(page.getByRole("tab", { name: "Me", exact: true })).toBeVisible();
});

test("a ledger switches its parts with pills at the top", async ({ page }) => {
  await register(page, uniqueUsername("shell"));
  await openLedger(page, "Personal");

  const pills = page.getByRole("tablist");
  await expect(pills.getByRole("tab", { name: "Overview", exact: true })).toHaveAttribute("aria-selected", "true");

  await pills.getByRole("tab", { name: "Pots", exact: true }).click();
  await expect(pills.getByRole("tab", { name: "Pots", exact: true })).toHaveAttribute("aria-selected", "true");
  await expect(pills.getByRole("tab", { name: "Overview", exact: true })).toHaveAttribute("aria-selected", "false");
  // Switching keeps the ledger: its name stays in the header.
  await expect(page.getByRole("heading", { name: "Personal", exact: true })).toBeVisible();
});
