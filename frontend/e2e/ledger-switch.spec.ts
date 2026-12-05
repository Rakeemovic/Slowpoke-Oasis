import { expect, test } from "@playwright/test";

import {
  balance,
  book,
  createHousehold,
  expectHome,
  ledgerSwitch,
  openLedger,
  openMoney,
  openSection,
  register,
  switchLedger,
  uniqueUsername,
} from "./helpers";

test("the switch changes the ledger and keeps the open part", async ({ page }) => {
  await register(page, uniqueUsername("sw"));
  await createHousehold(page, "Flat");
  await openLedger(page, "Personal");
  await book(page, { kind: "Income", amount: "50", category: "Salary" });

  await switchLedger(page, "Flat");
  await expect(balance(page, "0,00")).toBeVisible();

  // On Budget, switching back stays on Budget.
  await openSection(page, "Budget");
  await switchLedger(page, "Personal");
  await expect(page.getByRole("tab", { name: "Budget", exact: true })).toHaveAttribute("aria-selected", "true");
  await openSection(page, "Overview");
  await expect(balance(page, "50,00")).toBeVisible();
});

test("Money opens the ledger used last", async ({ page }) => {
  await register(page, uniqueUsername("sw"));
  await createHousehold(page, "Flat");
  await openLedger(page, "Flat");

  await page.goBack();
  await expectHome(page);
  await openMoney(page);
  await expect(ledgerSwitch(page, "Flat")).toBeVisible();

  // Also after a reload: the choice is stored on the device.
  await page.goto("/");
  await openMoney(page);
  await expect(ledgerSwitch(page, "Flat")).toBeVisible();
});
