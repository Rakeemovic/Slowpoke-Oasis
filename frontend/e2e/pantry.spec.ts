import { expect, test } from "@playwright/test";

import { fillPackage, openCatalog, register, shoppingItem, uniqueUsername } from "./helpers";

test("keeps a product in the pantry, suggests it when low and puts it on the list when out", async ({ page }) => {
  await register(page, uniqueUsername("pantry"));
  await openCatalog(page);
  await page.getByRole("link", { name: "New product" }).click();
  await page.getByLabel("Name", { exact: true }).fill("Milk");
  await fillPackage(page, "1", "l");
  await page.getByRole("button", { name: "Save", exact: true }).click();
  await page.getByRole("link", { name: /^Milk/ }).filter({ visible: true }).click();
  await page.getByRole("switch", { name: /Keep in the pantry/ }).click();
  await expect(page.getByText("Kept in the pantry")).toBeVisible();
  await page.goBack();

  await page.getByRole("tab", { name: "Pantry", exact: true }).click();
  const milk = page.getByRole("group", { name: "Milk" }).filter({ visible: true });
  await expect(milk.getByRole("button", { name: "Stocked" })).toHaveAttribute("aria-selected", "true");
  await milk.getByRole("button", { name: "Low" }).click();

  // Low is only a suggestion above the default list (rule I4); "Add" marks it out (I3).
  await page.getByRole("tab", { name: "List", exact: true }).click();
  await page.getByRole("button", { name: "Add Milk" }).click();
  await expect(shoppingItem(page, "Milk")).toBeVisible();
  await expect(page.getByRole("button", { name: "Add Milk" })).toHaveCount(0);

  await page.getByRole("tab", { name: "Pantry", exact: true }).click();
  await expect(milk.getByRole("button", { name: "Out" })).toHaveAttribute("aria-selected", "true");
  await milk.getByRole("button", { name: "Stocked" }).click();
  await page.getByRole("tab", { name: "List", exact: true }).click();
  await expect(shoppingItem(page, "Milk")).toHaveCount(0);
});
