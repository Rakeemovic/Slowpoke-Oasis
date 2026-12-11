import { expect, test } from "@playwright/test";

import {
  addShoppingItem,
  createHousehold,
  openShopping,
  register,
  shoppingItem,
  shoppingListSwitch,
  uniqueUsername,
} from "./helpers";

test("adds, edits and removes items on the personal list", async ({ page }) => {
  await register(page, uniqueUsername("shop"));
  await openShopping(page);
  await expect(shoppingListSwitch(page, "Shopping", "Personal")).toBeVisible();
  await expect(page.getByText("Nothing on this list yet")).toBeVisible();

  await addShoppingItem(page, "Milk", "2 l");
  await addShoppingItem(page, "Bread");
  await expect(shoppingItem(page, "Milk")).toContainText("2 l");
  await expect(shoppingItem(page, "Bread")).toBeVisible();

  await shoppingItem(page, "Milk").click();
  await page.getByRole("button", { name: "Dairy", exact: true }).click();
  await page.getByRole("button", { name: "Save", exact: true }).click();
  await expect(shoppingItem(page, "Milk")).toContainText("2 l · Dairy");

  await shoppingItem(page, "Milk").click();
  await page.getByRole("button", { name: "Remove item" }).click();
  await expect(shoppingItem(page, "Bread")).toBeVisible();
  await expect(shoppingItem(page, "Milk")).toHaveCount(0);
});

test("switches between household and personal lists and manages them", async ({ page }) => {
  await register(page, uniqueUsername("shop"));
  await createHousehold(page, "Flat");

  // The household's default list comes first.
  await openShopping(page);
  await shoppingListSwitch(page, "Shopping", "Flat").click();
  const sheet = page.getByRole("dialog", { name: "Switch list" });
  await sheet.getByRole("button", { name: "Shopping, Personal" }).click();
  await expect(shoppingListSwitch(page, "Shopping", "Personal")).toBeVisible();

  // A new personal list, made the default and opened.
  await shoppingListSwitch(page).click();
  await sheet.getByRole("link", { name: "Manage lists" }).click();
  await page.getByRole("link", { name: "New list, Personal" }).click();
  await page.getByLabel("Name", { exact: true }).fill("Party");
  await page.getByRole("button", { name: "Create list" }).click();
  await page.getByRole("link", { name: "Party, Personal" }).click();
  await page.getByRole("button", { name: "Make default" }).click();
  await expect(page.getByRole("link", { name: "Party, Personal" })).toBeVisible();
  await page.goBack();

  await shoppingListSwitch(page).click();
  await sheet.getByRole("button", { name: "Party, Personal" }).click();
  await addShoppingItem(page, "Chips");
  await expect(shoppingItem(page, "Chips")).toBeVisible();

  // The item went to Party only; the household list stays empty.
  await shoppingListSwitch(page).click();
  await sheet.getByRole("button", { name: "Shopping, Flat" }).click();
  await expect(page.getByText("Nothing on this list yet")).toBeVisible();
});
