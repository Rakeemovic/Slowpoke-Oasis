import { expect, test } from "@playwright/test";

import { openQuests, register, uniqueUsername } from "./helpers";

// The test server delivers app and API under one origin (see pagination.spec).
const API = "/api";
const HEADERS = { "X-Requested-With": "slowpoke-e2e" };
const DAY_MS = 24 * 60 * 60 * 1000;

test("the weekly rest looks back on the week and keeps the path on Today", async ({ page }) => {
  await register(page, uniqueUsername("campfire"));
  const created = await page.request.post(`${API}/me/tasks`, { headers: HEADERS, data: { title: "Water the herbs" } });
  const { id } = await created.json();
  expect((await page.request.post(`${API}/me/tasks/${id}/complete`, { headers: HEADERS })).ok()).toBe(true);

  // The rest day is tomorrow: the server takes the app's date at most a day ahead (rule Q34).
  const tomorrow = new Date(Date.now() + DAY_MS);
  const weekday = tomorrow.getDay() || 7; // ISO: Monday 1 … Sunday 7
  expect((await page.request.put(`${API}/me/review-weekday`, { headers: HEADERS, data: { weekday } })).ok()).toBe(true);

  // A new account waits for its first rest day (rule Q31).
  await openQuests(page);
  const card = page.getByRole("link", { name: /^Weekly rest/ });
  await expect(card).toHaveCount(0);

  // A day later the rest day has come, and today's quest lies in the week before it.
  await page.clock.setFixedTime(tomorrow);
  await page.reload();
  await card.click();
  await expect(page.getByText("Water the herbs").filter({ visible: true })).toBeVisible();

  await page.getByLabel("Intention 1").fill("Call grandma");
  await page.getByRole("button", { name: "Finish weekly rest · +2 coins" }).click();
  await expect(page.getByText("Homecoming! · +2 coins")).toBeVisible();

  // Back on Today the card is gone and the path stays (rule Q33).
  await expect(page.getByText("Call grandma").filter({ visible: true })).toBeVisible();
  await expect(card).toHaveCount(0);
});
