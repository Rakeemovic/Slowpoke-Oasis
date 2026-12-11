import { expect, test } from "@playwright/test";

import {
  createHousehold,
  fillPackage,
  openCatalog,
  openItemCapture,
  register,
  saveCapture,
  shoppingItem,
  shoppingListSwitch,
  uniqueUsername,
} from "./helpers";

test("creates a product, adds a package to the same name and shows the price trend", async ({ page }) => {
  await register(page, uniqueUsername("catalog"));
  await openCatalog(page);
  await expect(page.getByText("No products yet")).toBeVisible();

  await page.getByRole("link", { name: "New product" }).click();
  await page.getByLabel("Name", { exact: true }).fill("Rice");
  await page.getByRole("button", { name: "Groceries", exact: true }).click();
  await fillPackage(page, "1", "kg", "2.49");
  await page.getByRole("button", { name: "Save", exact: true }).click();
  const rice = page.getByRole("link", { name: /^Rice/ }).filter({ visible: true });
  await expect(rice).toContainText("1 kg · 2,49 €");

  // The same name, typed differently, offers to add the package instead (rule C1).
  await page.getByRole("link", { name: "New product" }).click();
  await page.getByLabel("Name", { exact: true }).fill("rice");
  await fillPackage(page, "500", "g");
  await page.getByRole("button", { name: "Save", exact: true }).click();
  await page.getByRole("button", { name: "Add package" }).click();
  await expect(rice).toBeVisible();

  await rice.click();
  await expect(page.getByRole("link", { name: /^Rice.*500 g/ })).toBeVisible();
  await page.getByRole("link", { name: /^Rice.*1 kg · 2,49 € · Default/ }).click();
  await page.getByLabel("Price (optional)").fill("2.79");
  await page.getByRole("button", { name: "Save", exact: true }).click();

  await page.getByRole("link", { name: /^Rice.*1 kg · 2,79 €/ }).click();
  await expect(page.getByText("Price trend")).toBeVisible();
  await expect(page.getByRole("img", { name: "Up from 2,49 €" })).toBeVisible();
});

test("manages shops and assigns them to packages and lists", async ({ page }) => {
  await register(page, uniqueUsername("shops"));
  await openCatalog(page);

  await page.getByRole("link", { name: "Shops" }).click();
  await page.getByLabel("New shop").fill("Corner shop");
  await page.getByRole("button", { name: "Add shop" }).click();
  await expect(page.getByRole("link", { name: "Corner shop" })).toBeVisible();
  await page.goBack();

  await page.getByRole("link", { name: "New product" }).click();
  await page.getByLabel("Name", { exact: true }).fill("Milk");
  await fillPackage(page, "1", "l", "1.19");
  await page.getByRole("button", { name: "Corner shop", exact: true }).click();
  await page.getByRole("button", { name: "Save", exact: true }).click();
  await expect(page.getByRole("link", { name: /^Milk/ }).filter({ visible: true })).toBeVisible();

  // The list's edit screen offers the shop too.
  await page.goto("/shopping/lists");
  await page.getByRole("link", { name: "Shopping, Personal" }).click();
  await page.getByRole("button", { name: "Corner shop", exact: true }).click();
  await page.getByRole("button", { name: "Save", exact: true }).click();
  await page.getByRole("link", { name: "Shopping, Personal" }).click();
  await expect(page.getByRole("button", { name: "Corner shop", exact: true })).toHaveAttribute("aria-selected", "true");

  // Renamed, then removed: a product names it, so it is archived (rule C11).
  await page.goto("/shopping/shops");
  await page.getByRole("link", { name: "Corner shop" }).click();
  await page.getByLabel("Name", { exact: true }).fill("Kiosk");
  await page.getByRole("button", { name: "Save", exact: true }).click();
  await page.getByRole("link", { name: "Kiosk" }).click();
  await page.getByRole("button", { name: "Remove shop" }).click();
  await page.getByRole("button", { name: "Remove shop" }).click();
  await expect(page.getByRole("link", { name: /^Kiosk.*Archived/ })).toBeVisible();
});

test("puts a catalog product on a list from the + sheet and edits its amount", async ({ page }) => {
  await register(page, uniqueUsername("article"));
  await createHousehold(page, "Flat");
  await openCatalog(page);
  await page.getByRole("link", { name: "New product" }).click();
  await page.getByLabel("Name", { exact: true }).fill("Rice");
  await fillPackage(page, "1", "kg", "2.49");
  await page.getByRole("button", { name: "Save", exact: true }).click();
  await page.getByRole("tab", { name: "List", exact: true }).click();
  await expect(shoppingListSwitch(page, "Shopping", "Flat")).toBeVisible();

  // Typing part of the name suggests the product; picking it adds the article (rule S8).
  let sheet = await openItemCapture(page);
  await sheet.getByLabel("Item", { exact: true }).fill("ric");
  await sheet.getByRole("button", { name: "Use Rice from Flat" }).click();
  await expect(sheet.getByLabel("Amount (optional)")).toBeHidden();
  await saveCapture(sheet);
  await expect(shoppingItem(page, "Rice")).toBeVisible();

  // Adding it again merges into one item with two packages (S9).
  sheet = await openItemCapture(page);
  await sheet.getByLabel("Item", { exact: true }).fill("Rice");
  await sheet.getByRole("button", { name: "Use Rice from Flat" }).click();
  await saveCapture(sheet);
  await expect(page.getByText("One more Rice on Shopping")).toBeVisible();
  await expect(shoppingItem(page, "Rice")).toContainText("2 packages");

  await shoppingItem(page, "Rice").click();
  await page.getByLabel("Amount needed (optional)").fill("1.5");
  await page.getByRole("button", { name: "kg", exact: true }).click();
  await page.getByLabel("Packages (optional)").fill("");
  await page.getByRole("button", { name: "1 kg · 2,49 €", exact: true }).click();
  await page.getByRole("button", { name: "Save", exact: true }).click();
  await expect(shoppingItem(page, "Rice")).toContainText("1,5 kg");
  await expect(shoppingItem(page, "Rice")).not.toContainText("packages");
});

test("copies a household product into the personal catalog when it goes on a personal list", async ({ page }) => {
  await register(page, uniqueUsername("copy"));
  await createHousehold(page, "Flat");
  await openCatalog(page);
  await page.getByRole("link", { name: "New product" }).click();
  await page.getByLabel("Name", { exact: true }).fill("Oat milk");
  await fillPackage(page, "1", "l");
  await page.getByRole("button", { name: "Save", exact: true }).click();

  await page.getByRole("tab", { name: "List", exact: true }).click();
  await shoppingListSwitch(page, "Shopping", "Flat").click();
  await page.getByRole("dialog", { name: "Switch list" }).getByRole("button", { name: "Shopping, Personal" }).click();
  await expect(shoppingListSwitch(page, "Shopping", "Personal")).toBeVisible();

  const sheet = await openItemCapture(page);
  await sheet.getByLabel("Item", { exact: true }).fill("oat");
  await sheet.getByRole("button", { name: "Use Oat milk from Flat" }).click();
  await expect(sheet.getByText("From the Flat catalog, copied to this list's")).toBeVisible();
  await saveCapture(sheet);
  await expect(shoppingItem(page, "Oat milk")).toBeVisible();

  // The copy now lives in the personal catalog (rule C12).
  await page.getByRole("tab", { name: "Catalog", exact: true }).click();
  await page.getByRole("button", { name: "Personal", exact: true }).click();
  await expect(page.getByRole("link", { name: /^Oat milk.*1 l/ }).filter({ visible: true })).toBeVisible();
});
