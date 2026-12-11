import { expect, test, type Page } from "@playwright/test";

import {
  addShoppingItem,
  createHousehold,
  openShopping,
  register,
  shoppingListSwitch,
  uniqueUsername,
} from "./helpers";

// The test server delivers app and API under one origin (see pagination.spec).
const API = "/api";
const HEADERS = { "X-Requested-With": "slowpoke-e2e" };

/** Type and amount of the personal ledger's bookings, newest first. */
async function personalBookings(page: Page): Promise<{ type: string; amount_cents: number }[]> {
  const me = await (await page.request.get(`${API}/me`, { headers: HEADERS })).json();
  const res = await page.request.get(`${API}/ledgers/${me.personal_ledger_id}/transactions`, { headers: HEADERS });
  return ((await res.json()) as { type: string; amount_cents: number }[]).map(({ type, amount_cents }) => ({
    type,
    amount_cents,
  }));
}

/** Starts a trip over the household list (bread) and the personal one (coffee), both in the cart. */
async function shopBreadAndCoffee(page: Page): Promise<void> {
  await register(page, uniqueUsername("checkout"));
  await createHousehold(page, "Flat");
  await openShopping(page);
  await addShoppingItem(page, "Bread");
  await shoppingListSwitch(page).click();
  await page.getByRole("dialog", { name: "Switch list" }).getByRole("button", { name: "Shopping, Personal" }).click();
  await addShoppingItem(page, "Coffee");
  await page.getByRole("button", { name: "Go shopping" }).click();
  await page.getByRole("dialog", { name: "Go shopping" }).getByRole("button", { name: "Start shopping" }).click();
  await page.getByRole("checkbox", { name: "Bread" }).click();
  await page.getByRole("checkbox", { name: "Coffee" }).click();
  await expect(page.getByRole("checkbox", { name: "Coffee" })).toHaveAttribute("aria-checked", "true");
}

test("finishes a trip with household and personal items on one receipt", async ({ page }) => {
  await shopBreadAndCoffee(page);

  // Free text has no price or category yet.
  await page.getByRole("button", { name: "Finish shopping" }).click();
  await expect(page.getByText("Enter what Bread cost.")).toBeVisible();
  await expect(page.getByRole("button", { name: "Book" })).toBeDisabled();
  await page.getByLabel("Paid for Bread").fill("2,50");
  await page.getByLabel("Paid for Coffee").fill("4");
  // Household items come first, so the first Groceries chip is Bread's.
  await page.getByRole("button", { name: "Groceries", exact: true }).first().click();
  await page.getByRole("button", { name: "Groceries", exact: true }).last().click();

  // The receipt says 7 €: 0,50 € more, spread by the ledgers' sums (B6).
  await page.getByLabel("Receipt total").fill("7");
  await expect(page.getByLabel("Open difference: +0,50 €")).toBeVisible();
  await expect(page.getByText("Booked in Flat · 2,69 €")).toBeVisible();
  await expect(page.getByText("Booked in Personal · 4,31 €")).toBeVisible();

  // Putting the whole difference on the household changes the split.
  await page.getByRole("button", { name: "Adjust the split" }).click();
  await page.getByLabel("Difference · Flat").fill("0,50");
  await page.getByLabel("Difference · Personal").fill("0");
  await expect(page.getByText("Booked in Flat · 3,00 €")).toBeVisible();
  await expect(page.getByText("Booked in Personal · 4,00 €")).toBeVisible();

  // The household's part was paid personally.
  await page.getByRole("button", { name: "I paid" }).click();
  await page.getByRole("button", { name: "Book" }).click();
  await expect(page.getByText("Booked 2 expenses")).toBeVisible();
  await expect(page.getByRole("button", { name: "Go shopping" })).toBeVisible();

  // The personal ledger has its expense and the transfer to the household (B8).
  await expect
    .poll(() => personalBookings(page))
    .toEqual(
      expect.arrayContaining([
        { type: "expense", amount_cents: -400 },
        { type: "transfer_out", amount_cents: -300 },
      ]),
    );
});

test("books separate receipts and suggests items added while shopping as spontaneous", async ({ page }) => {
  await shopBreadAndCoffee(page);
  // Added in the shop: suggested as spontaneous (B2).
  await addShoppingItem(page, "Chocolate");
  await page.getByRole("checkbox", { name: "Chocolate" }).click();
  await expect(page.getByRole("checkbox", { name: "Chocolate" })).toHaveAttribute("aria-checked", "true");

  await page.getByRole("button", { name: "Finish shopping" }).click();
  await page.getByLabel("Paid for Bread").fill("2,50");
  await page.getByLabel("Paid for Coffee").fill("4");
  await page.getByLabel("Paid for Chocolate").fill("1");
  const groceries = page.getByRole("button", { name: "Groceries", exact: true });
  for (let i = 0; i < 3; i++) {
    await groceries.nth(i).click();
  }
  await expect(page.getByText("Groceries ⚡")).toBeVisible();

  // One receipt per ledger; the personal difference goes to the spontaneous booking.
  await page.getByRole("button", { name: "Separate receipts" }).click();
  await page.getByLabel("Receipt total · Flat").fill("2,50");
  await page.getByLabel("Receipt total · Personal").fill("6");
  await expect(page.getByLabel("Open difference: +1,00 €")).toBeVisible();
  await page.getByRole("button", { name: "Groceries ⚡", exact: true }).click();
  await expect(page.getByText("Booked in Personal · 6,00 €")).toBeVisible();

  await page.getByRole("button", { name: "Book" }).click();
  await expect(page.getByText("Booked 3 expenses")).toBeVisible();
  await expect
    .poll(() => personalBookings(page))
    .toEqual(
      expect.arrayContaining([
        { type: "expense", amount_cents: -400 },
        { type: "expense", amount_cents: -200 },
      ]),
    );
});
