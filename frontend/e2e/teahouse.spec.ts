import { expect, test, type Page } from "@playwright/test";

import { expectHome, moduleTile, register, uniqueUsername } from "./helpers";

// The test server delivers app and API under one origin (see pagination.spec).
const API = "/api";
const HEADERS = { "X-Requested-With": "slowpoke-e2e" };

/** Earns coins through the API: a quest of the given size, checked off. */
async function earn(page: Page, points: number): Promise<void> {
  const created = await page.request.post(`${API}/me/tasks`, { headers: HEADERS, data: { title: "Taxes", points } });
  expect(created.ok()).toBeTruthy();
  const { id } = await created.json();
  expect((await page.request.post(`${API}/me/tasks/${id}/complete`, { headers: HEADERS })).ok()).toBeTruthy();
}

async function openTeahouse(page: Page): Promise<void> {
  await page.getByRole("tab", { name: "Home", exact: true }).click();
  await expectHome(page);
  await moduleTile(page, "Oasis").click();
  await expect(page.getByRole("heading", { name: "Teahouse", exact: true })).toBeVisible();
}

function balance(page: Page, coins: number) {
  return page.getByLabel(`Balance: ${coins} coins`).filter({ visible: true });
}

test("rewards are redeemed with enough coins and can be undone the same day", async ({ page }) => {
  await register(page, uniqueUsername("tea"));
  await openTeahouse(page);

  // Every account starts with rewards; without coins they say what is missing.
  await expect(balance(page, 0)).toBeVisible();
  await expect(page.getByRole("button", { name: "A fancy tea or coffee: 5 more coins needed" })).toBeDisabled();

  await earn(page, 13);
  await openTeahouse(page);
  await expect(balance(page, 13)).toBeVisible();
  await page.getByRole("button", { name: "Redeem A fancy tea or coffee" }).click();
  await expect(page.getByText("Enjoy: A fancy tea or coffee · −5 coins")).toBeVisible();
  await expect(balance(page, 8)).toBeVisible();
  await expect(page.getByText("Recently enjoyed")).toBeVisible();

  await page.getByRole("button", { name: "Undo A fancy tea or coffee" }).click();
  await expect(balance(page, 13)).toBeVisible();
  await expect(page.getByText("Recently enjoyed")).toBeHidden();
});

test("own rewards are added with a suggested price and deleted", async ({ page }) => {
  await register(page, uniqueUsername("tea"));
  await openTeahouse(page);

  await page.getByRole("link", { name: "New reward" }).click();
  await page.getByLabel("Name", { exact: true }).fill("Ice cream");
  await page.getByRole("button", { name: "Sweets", exact: true }).click();
  // The course suggests its price until one is typed.
  await expect(page.getByLabel("Price in coins")).toHaveValue("50");
  await page.getByLabel("Price in coins").fill("12");
  await page.getByRole("button", { name: "Save", exact: true }).click();

  const row = page.getByRole("link", { name: /Ice cream/ }).filter({ visible: true });
  await expect(row).toContainText("12 coins");
  await expect(page.getByRole("button", { name: "Ice cream: 12 more coins needed" })).toBeVisible();

  await row.click();
  await page.getByRole("button", { name: "Delete reward" }).click();
  await page.getByRole("button", { name: "Delete reward" }).last().click();
  await expect(page.getByRole("heading", { name: "Teahouse", exact: true })).toBeVisible();
  await expect(row).toHaveCount(0);
});
