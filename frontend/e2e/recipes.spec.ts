import { expect, test } from "@playwright/test";

import { fillPackage, openCatalog, openShopping, register, shoppingItem, uniqueUsername } from "./helpers";

// The test server delivers app and API under one origin (see pagination.spec).
const API = "/api";
const HEADERS = { "X-Requested-With": "slowpoke-e2e" };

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

test("puts a recipe on the list, suggests it for leftovers and takes it off again", async ({ page }) => {
  await register(page, uniqueUsername("recipelist"));
  const article = async (data: object) => {
    const res = await page.request.post(`${API}/me/articles`, { headers: HEADERS, data });
    expect(res.ok()).toBe(true);
    return ((await res.json()) as { id: string }).id;
  };
  const cream = await article({ name: "Cream", dimension: "volume", product: { package_amount: 200, price_cents: 100 } });
  const oil = await article({ name: "Oil", dimension: "volume" });
  const salt = await article({ name: "Salt", dimension: "mass" });
  expect((await page.request.put(`${API}/me/pantry/${oil}`, { headers: HEADERS })).ok()).toBe(true);
  const recipe = await page.request.post(`${API}/me/recipes`, {
    headers: HEADERS,
    data: {
      name: "Sauce",
      servings: 2,
      ingredients: [
        { article_id: cream, amount: 150 },
        { article_id: oil, amount: 10 },
        { article_id: salt, amount: 0 },
      ],
    },
  });
  expect(recipe.ok()).toBe(true);

  await openShopping(page);
  await page.getByRole("tab", { name: "Recipes", exact: true }).click();
  await page.getByRole("link", { name: /^Sauce/ }).click();
  await page.getByRole("button", { name: "Add to list", exact: true }).click();
  await page.getByRole("button", { name: "More servings" }).click();
  await expect(page.getByText("3 servings")).toBeVisible();
  await page.getByRole("button", { name: /^Add to / }).last().click();
  // Oil is stocked in the pantry (rule I5), salt is to taste.
  const notAdded = page.getByLabel("Not added");
  await expect(notAdded).toContainText("From the pantry: Oil");
  await expect(notAdded).toContainText("To taste: Salt");

  await page.goBack();
  await page.getByRole("tab", { name: "List", exact: true }).click();
  // 150 ml × 3 ÷ 2 = 225 ml takes two 200 ml packages, which leave 175 ml over (rule M6).
  await expect(shoppingItem(page, "Cream")).toBeVisible();
  await expect(shoppingItem(page, "Oil")).toHaveCount(0);
  await page.getByRole("link", { name: /^Sauce Uses up Cream/ }).click();
  await page.getByRole("button", { name: /^Remove from / }).click();
  await expect(page.getByRole("button", { name: /^Remove from / })).toHaveCount(0);

  await page.goBack();
  await expect(shoppingItem(page, "Cream")).toHaveCount(0);
});
