import { expect, test } from "@playwright/test";

import { openQuests, questRow, register, uniqueUsername } from "./helpers";

// The test server delivers app and API under one origin (see pagination.spec).
const API = "/api";
const HEADERS = { "X-Requested-With": "slowpoke-e2e" };
const WEEKDAYS = ["Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun"];

/** A date as YYYY-MM-DD in local time, `delta` days from today, like the app sends it. */
function localDay(delta: number): string {
  const d = new Date();
  d.setDate(d.getDate() + delta);
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}-${String(d.getDate()).padStart(2, "0")}`;
}

test("a routine brings its quest to Today, is checked off there and archived", async ({ page }) => {
  await register(page, uniqueUsername("routine"));
  await openQuests(page);
  await page.getByRole("tab", { name: "Routines", exact: true }).click();
  await expect(page.getByText("No routines yet")).toBeVisible();

  await page.getByRole("link", { name: "New routine" }).click();
  await page.getByLabel("Title", { exact: true }).fill("Water plants");
  // Without a weekday the routine is not saved.
  await page.getByRole("button", { name: "Save", exact: true }).click();
  await expect(page.getByText("Pick at least one weekday.")).toBeVisible();
  for (const day of WEEKDAYS) {
    await page.getByRole("button", { name: day, exact: true }).click();
  }
  await page.getByRole("button", { name: "S", exact: true }).click();
  await page.getByRole("button", { name: "Save", exact: true }).click();

  // By its address: the quest on Today has the same name and stays in the DOM.
  const routine = page.locator('a[href^="/routines/"]').filter({ hasText: "Water plants" }).filter({ visible: true });
  await expect(routine).toContainText("Every day · S");

  // Today lists it in its own section and it pays like any quest.
  await page.getByRole("tab", { name: "Today", exact: true }).click();
  const section = page.getByRole("heading", { name: "Routines" });
  await expect(section).toBeVisible();
  await expect(page.getByRole("button", { name: /^Later/ })).toHaveCount(0);
  const check = page.getByRole("checkbox", { name: "Water plants" }).filter({ visible: true });
  await check.click();
  await expect(page.getByText("Quest done · +2 coins")).toBeVisible();
  await expect(check).toBeChecked();

  // Archived and brought back (rule Q27).
  await page.getByRole("tab", { name: "Routines", exact: true }).click();
  await routine.click();
  await page.getByRole("button", { name: "Archive routine" }).click();
  await expect(page.getByRole("heading", { name: "Archived" })).toBeVisible();
  await routine.click();
  await page.getByRole("button", { name: "Unarchive routine" }).click();
  await expect(page.getByRole("heading", { name: "Active" })).toBeVisible();
});

test("a routine quest of an earlier day this week names its weekday", async ({ page }) => {
  // On a Monday, yesterday belongs to last week and is no longer listed (rule Q25).
  test.skip(new Date().getDay() === 1, "needs an earlier day in this week");
  await register(page, uniqueUsername("routine"));
  const created = await page.request.post(`${API}/me/routines?date=${localDay(-1)}`, {
    headers: HEADERS,
    data: { title: "Stretch", weekdays: [1, 2, 3, 4, 5, 6, 7] },
  });
  expect(created.ok()).toBeTruthy();

  await openQuests(page);
  const yesterday = WEEKDAYS[(new Date().getDay() + 5) % 7];
  await expect(questRow(page, "Stretch")).toHaveCount(2);
  await expect(questRow(page, "Stretch").filter({ hasText: yesterday })).toHaveCount(1);
});
