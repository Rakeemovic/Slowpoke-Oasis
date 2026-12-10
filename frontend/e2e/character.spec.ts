import { expect, test } from "@playwright/test";

import { bar, openQuests, register, uniqueUsername } from "./helpers";

// The test server delivers app and API under one origin (see pagination.spec).
const API = "/api";
const HEADERS = { "X-Requested-With": "slowpoke-e2e" };

test("the character sheet shows floor, coins, guild card and attributes", async ({ page }) => {
  await register(page, uniqueUsername("hero"));
  await openQuests(page);
  await page.getByRole("tab", { name: "Character" }).click();
  await expect(page.getByText("Floor 1 · Sand Vaults").filter({ visible: true })).toBeVisible();
  await expect(page.getByText("Copper").filter({ visible: true })).toBeVisible();
  await expect(page.getByText(/grows here/).filter({ visible: true })).toBeVisible();

  // A brave M quest in Sport: 3 coins for Strength and, for the courage, Wisdom (rule G7).
  const categories = await (await page.request.get(`${API}/me/task-categories`, { headers: HEADERS })).json();
  const sport = categories.find((c: { name: string }) => c.name === "Sport");
  const created = await page.request.post(`${API}/me/tasks`, {
    headers: HEADERS,
    data: { title: "Run", points: 3, category_id: sport.id, is_courage: true },
  });
  const { id } = await created.json();
  expect((await page.request.post(`${API}/me/tasks/${id}/complete`, { headers: HEADERS })).ok()).toBe(true);

  await page.getByRole("tab", { name: "Backlog" }).click();
  await page.getByRole("tab", { name: "Character" }).click();
  await expect(bar(page, "Strength")).toHaveAttribute("aria-valuenow", "100");
  await expect(bar(page, "Wisdom")).toHaveAttribute("aria-valuenow", "100");
  await expect(bar(page, "Charisma")).toHaveAttribute("aria-valuenow", "0");
  await expect(page.getByText("3 of 20 XP to Floor 2").filter({ visible: true })).toBeVisible();
  await expect(page.getByText(/grows here/).filter({ visible: true })).toHaveCount(0);
});
