import { expect, test } from "@playwright/test";

import {
  balance,
  createHousehold,
  fillBooking,
  ledgerSwitch,
  openCapture,
  openLedger,
  openMoney,
  register,
  saveCapture,
  uniqueUsername,
} from "./helpers";

test("the + books into the personal ledger from home", async ({ page }) => {
  await register(page, uniqueUsername("cap"));

  const sheet = await openCapture(page);
  // Outside a module, a new device starts with expenses; items come with their module.
  await expect(sheet.getByRole("tab", { name: "Expense", exact: true })).toHaveAttribute("aria-selected", "true");
  await expect(sheet.getByRole("tab", { name: "Item", exact: true })).toBeDisabled();
  await expect(sheet.getByRole("button", { name: "Book into Personal · Main" })).toBeVisible();

  await fillBooking(sheet, { kind: "Income", amount: "80", category: "Salary" });
  await saveCapture(sheet);

  await openMoney(page);
  await expect(ledgerSwitch(page, "Personal")).toBeVisible();
  await expect(balance(page, "80,00")).toBeVisible();
});

test("inside a ledger the + books into it, and the target can be changed", async ({ page }) => {
  await register(page, uniqueUsername("cap"));
  await createHousehold(page, "Flat");
  await openLedger(page, "Flat");

  let sheet = await openCapture(page);
  await expect(sheet.getByRole("button", { name: "Book into Flat · Main" })).toBeVisible();
  await fillBooking(sheet, { kind: "Expense", amount: "12,50", category: "Groceries" });
  await saveCapture(sheet);
  // The open overview shows the booking at once.
  await expect(balance(page, "-12,50")).toBeVisible();

  // From the household, book into the personal ledger instead.
  sheet = await openCapture(page);
  await sheet.getByRole("button", { name: "Book into Flat · Main" }).click();
  await sheet.getByRole("button", { name: "Personal", exact: true }).click();
  await expect(sheet.getByRole("button", { name: "Book into Personal · Main" })).toBeVisible();
  await fillBooking(sheet, { kind: "Income", amount: "20", category: "Salary" });
  await saveCapture(sheet);

  await expect(balance(page, "-12,50")).toBeVisible();
  await openLedger(page, "Personal");
  await expect(balance(page, "20,00")).toBeVisible();
});
