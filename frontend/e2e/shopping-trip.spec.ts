import { expect, test, type Page } from "@playwright/test";

import {
  addShoppingItem,
  createHousehold,
  openShopping,
  register,
  shoppingItem,
  shoppingListSwitch,
  uniqueUsername,
} from "./helpers";

/** Gives an item on the open list an aisle through its edit screen. */
async function setAisle(page: Page, item: string, aisle: string): Promise<void> {
  await shoppingItem(page, item).click();
  await page.getByRole("button", { name: aisle, exact: true }).click();
  await page.getByRole("button", { name: "Save", exact: true }).click();
  await expect(shoppingItem(page, item)).toContainText(aisle);
}

/** The items of shopping mode in the order shown, by their checkboxes. */
async function tripOrder(page: Page): Promise<string[]> {
  return page
    .getByRole("checkbox")
    .filter({ visible: true })
    .evaluateAll((boxes) => boxes.map((b) => b.getAttribute("aria-label") ?? ""));
}

test("shops household and personal lists together, sorted by aisle", async ({ page }) => {
  await register(page, uniqueUsername("trip"));
  await createHousehold(page, "Flat");

  // The household list gets bread, apples and zucchini; the personal list coffee.
  await openShopping(page);
  await addShoppingItem(page, "Bread");
  await setAisle(page, "Bread", "Bakery");
  await addShoppingItem(page, "Apples", "1 kg");
  await setAisle(page, "Apples", "Produce");
  await addShoppingItem(page, "Zucchini");
  await shoppingListSwitch(page).click();
  await page.getByRole("dialog", { name: "Switch list" }).getByRole("button", { name: "Shopping, Personal" }).click();
  await addShoppingItem(page, "Coffee");

  // Both default lists are ticked when the trip starts.
  await page.getByRole("button", { name: "Go shopping" }).click();
  const sheet = page.getByRole("dialog", { name: "Go shopping" });
  const picks = sheet.getByRole("button", { name: "Shopping", exact: true });
  await expect(picks).toHaveCount(2);
  for (const pick of await picks.all()) {
    await expect(pick).toHaveAttribute("aria-selected", "true");
  }
  await sheet.getByRole("button", { name: "Start shopping" }).click();

  // Walking order, items without an aisle under Other, alphabetical inside.
  await expect(page.getByLabel("Flat: no estimate yet")).toBeVisible();
  await expect(page.getByLabel("Me: no estimate yet")).toBeVisible();
  await expect.poll(() => tripOrder(page)).toEqual(["Apples", "Bread", "Coffee", "Zucchini"]);
  await expect(page.getByText("1 kg · Flat")).toBeVisible();

  // Ticked items move to the cart, missing ones to the end.
  await page.getByRole("checkbox", { name: "Apples" }).click();
  await expect(page.getByRole("checkbox", { name: "Apples" })).toHaveAttribute("aria-checked", "true");
  await page.getByRole("button", { name: "Not available: Zucchini" }).click();
  await expect(page.getByRole("button", { name: "Available after all: Zucchini" })).toBeVisible();
  await expect.poll(() => tripOrder(page)).toEqual(["Bread", "Coffee", "Apples", "Zucchini"]);

  // Items added in the shop join the trip.
  await addShoppingItem(page, "Milk");
  await expect.poll(() => tripOrder(page)).toEqual(["Bread", "Coffee", "Milk", "Apples", "Zucchini"]);

  // Cancelling ends shopping mode; the lists are back.
  await page.getByRole("button", { name: "Cancel trip" }).click();
  await page.getByRole("button", { name: "Cancel trip" }).last().click();
  await expect(page.getByRole("button", { name: "Go shopping" })).toBeVisible();
  await expect(shoppingItem(page, "Coffee")).toBeVisible();
});
