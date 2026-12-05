import { expect, test } from "@playwright/test";

import { expectHome, ledgerSwitch, openLedger, register, uniqueUsername } from "./helpers";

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

test("a ledger keeps the bar, forms open on top of it, and back leads home", async ({ page }) => {
  await register(page, uniqueUsername("shell"));
  await openLedger(page, "Personal");
  const me = page.getByRole("tab", { name: "Me", exact: true });
  await expect(me).toBeVisible();

  // Forms cover the bar.
  await page.getByRole("link", { name: "Transfer", exact: true }).click();
  await expect(me).toBeHidden();
  await page.goBack();
  await expect(me).toBeVisible();

  // Money replaced itself with the ledger, so one step back is home.
  await page.goBack();
  await expectHome(page);

  // Home leads back to the hub from deep inside the Home tab, too.
  await openLedger(page, "Personal");
  await page.getByRole("tab", { name: "Home", exact: true }).click();
  await expectHome(page);
});

test("a ledger switches its parts with pills at the top", async ({ page }) => {
  await register(page, uniqueUsername("shell"));
  await openLedger(page, "Personal");

  const pills = page.getByRole("tablist");
  await expect(pills.getByRole("tab", { name: "Overview", exact: true })).toHaveAttribute("aria-selected", "true");

  await pills.getByRole("tab", { name: "Pots", exact: true }).click();
  await expect(pills.getByRole("tab", { name: "Pots", exact: true })).toHaveAttribute("aria-selected", "true");
  await expect(pills.getByRole("tab", { name: "Overview", exact: true })).toHaveAttribute("aria-selected", "false");
  // Switching parts keeps the ledger.
  await expect(ledgerSwitch(page, "Personal")).toBeVisible();
});
