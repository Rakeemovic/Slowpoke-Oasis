import { expect, test } from "@playwright/test";

import { fillPackage, openCatalog, register, uniqueUsername } from "./helpers";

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
