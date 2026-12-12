import { expect, test } from "@playwright/test";

import { fillPackage, openCatalog, register, uniqueUsername } from "./helpers";

test("writes a recipe with a new ingredient, shows its price, edits and deletes it", async ({ page }) => {
  await register(page, uniqueUsername("recipe"));
  await openCatalog(page);
  await page.getByRole("link", { name: "New product" }).click();
  await page.getByLabel("Name", { exact: true }).fill("Milk");
  await fillPackage(page, "1", "l", "1");
  await page.getByRole("button", { name: "Save", exact: true }).click();

  await page.getByRole("tab", { name: "Recipes", exact: true }).click();
  await expect(page.getByText("No recipes yet")).toBeVisible();
  await page.getByRole("link", { name: "New recipe" }).click();
  await page.getByLabel("Name", { exact: true }).fill("Pancakes");
  await page.getByLabel("Servings").fill("2");
  const add = page.getByLabel("Add an ingredient");
  await add.fill("mil");
  await page.getByRole("button", { name: "Add Milk" }).click();
  await page.getByLabel("Amount of Milk").fill("250");
  // Flour is not in the catalog yet: created right here, measured in grams.
  await add.fill("Flour");
  await page.getByRole("button", { name: "New product Flour" }).click();
  await page.getByRole("button", { name: "Grams" }).click();
  await page.getByLabel("Amount of Flour").fill("200");
  await page.getByLabel("Next step").fill("Mix everything");
  await page.getByRole("button", { name: "Add step" }).click();
  await page.getByRole("button", { name: "Save recipe" }).click();

  await expect(page.getByRole("heading", { name: "Pancakes" })).toBeVisible();
  await expect(page.getByText("250 ml")).toBeVisible();
  await expect(page.getByText("200 g")).toBeVisible();
  await expect(page.getByText("Mix everything")).toBeVisible();
  // 250 ml at 0.1 ct per ml for 2 servings, rounded half up; one 1 l carton to buy.
  await expect(page.getByLabel(/^Per serving: 0,13/)).toBeVisible();
  await expect(page.getByLabel(/^To buy: 1,00/)).toBeVisible();
  await expect(page.getByText(/Some ingredients have no price yet/)).toBeVisible();

  await page.getByRole("link", { name: "Edit recipe" }).click();
  await page.getByLabel("Name", { exact: true }).fill("Crêpes");
  await page.getByRole("button", { name: "Save recipe" }).click();
  await expect(page.getByRole("heading", { name: "Crêpes" })).toBeVisible();

  await page.getByRole("link", { name: "Edit recipe" }).click();
  await page.getByRole("button", { name: "Delete recipe" }).click();
  await page.getByRole("alertdialog").getByRole("button", { name: "Delete recipe" }).click();
  await expect(page.getByText("No recipes yet")).toBeVisible();
});
