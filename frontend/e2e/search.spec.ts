import { expect, test, type Page } from "@playwright/test";

import { book, createHousehold, euros, expectHome, openLedger, register, uniqueUsername } from "./helpers";

/** The search field of the Search tab (Home has a button of the same name). */
function searchField(page: Page) {
  return page.getByRole("textbox", { name: "Search bookings" });
}

/** A result row on the Search tab. Rows of the ledger lists stay hidden in the page. */
function result(page: Page, text: string) {
  return page.locator('a[href*="/transactions/"]').filter({ visible: true }).filter({ hasText: text });
}

test("search finds bookings by note and by amount, and opens them", async ({ page }) => {
  await register(page, uniqueUsername("search"));
  await openLedger(page, "Personal");
  await book(page, { kind: "Expense", amount: "3,20", category: "Groceries", note: "fresh basil" });
  await book(page, { kind: "Income", amount: "50", category: "Salary", note: "bonus" });

  await page.getByRole("tab", { name: "Search", exact: true }).click();
  await expect(page.getByText("Search your bookings")).toBeVisible();

  await searchField(page).fill("BASIL");
  await expect(result(page, "Groceries")).toContainText("Personal · Today");
  await expect(result(page, "Groceries")).toContainText(euros("-3,20"));
  await expect(result(page, "Salary")).toHaveCount(0);

  // An amount finds the booking of exactly that amount, whatever its text.
  await searchField(page).fill("50");
  await expect(result(page, "Salary")).toContainText("bonus");
  await expect(result(page, "Groceries")).toHaveCount(0);

  await searchField(page).fill("nothing like this");
  await expect(page.getByText("No matches for “nothing like this”")).toBeVisible();

  // One letter is too short: the hint comes back instead of a search.
  await searchField(page).fill("b");
  await expect(page.getByText("Search your bookings")).toBeVisible();

  await searchField(page).fill("basil");
  await result(page, "Groceries").click();
  await expect(page.getByLabel("Amount (€)")).toHaveValue("3.20");
});

test("the field on Home leads to search, which covers household ledgers", async ({ page }) => {
  await register(page, uniqueUsername("search"));
  await createHousehold(page, "Search Flat");
  await openLedger(page, "Search Flat");
  await book(page, { kind: "Expense", amount: "4", category: "Household", note: "shared soap" });

  await page.getByRole("tab", { name: "Home", exact: true }).click();
  await expectHome(page);
  await page.getByRole("button", { name: "Search bookings" }).click();
  await expect(searchField(page)).toBeFocused();
  // The frame around the field takes the ring colour while typing.
  const frame = page.locator(":has(> input[aria-label='Search bookings'])").filter({ visible: true });
  await expect(frame).toHaveClass(/border-ring/);
  await page.keyboard.type("soap");
  await expect(result(page, "Household")).toContainText("Search Flat · Today");
});
