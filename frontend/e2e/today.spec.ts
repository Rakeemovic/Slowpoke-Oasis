import { expect, test, type Page } from "@playwright/test";

import {
  addQuest,
  freeDoors,
  openMe,
  openQuests,
  pickForToday,
  questRow,
  register,
  uniqueUsername,
} from "./helpers";

// The test server delivers app and API under one origin (see pagination.spec).
const API = "/api";
const HEADERS = { "X-Requested-With": "slowpoke-e2e" };

/** A date as YYYY-MM-DD in local time, `delta` days from today, like the app sends it. */
function localDay(delta: number): string {
  const d = new Date();
  d.setDate(d.getDate() + delta);
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}-${String(d.getDate()).padStart(2, "0")}`;
}

/** Creates a quest through the API and puts it on the given day, as if it had been picked then. */
async function questOnDay(page: Page, title: string, points: number, day: string): Promise<void> {
  const created = await page.request.post(`${API}/me/tasks`, { headers: HEADERS, data: { title, points } });
  expect(created.ok()).toBeTruthy();
  const { id } = await created.json();
  const put = await page.request.put(`${API}/me/today/${id}?date=${day}`, { headers: HEADERS });
  expect(put.ok()).toBeTruthy();
}

test("three doors are picked from the backlog, quick quests never take one", async ({ page }) => {
  await register(page, uniqueUsername("today"));
  await addQuest(page, "Laundry", "M");
  await addQuest(page, "Taxes", "L");
  await addQuest(page, "Garden");
  await addQuest(page, "Attic", "XL");
  await addQuest(page, "Water plants", "XS");

  await openQuests(page);
  await expect(freeDoors(page)).toHaveCount(3);
  await expect(page.getByText("0 of 3 open")).toBeVisible();

  // A free door opens the same choice as "Pick from backlog".
  await freeDoors(page).first().click();
  await page.getByRole("dialog", { name: "Pick from backlog" }).getByRole("button", { name: /^Laundry/ }).click();
  await expect(questRow(page, "Laundry")).toBeVisible();
  await pickForToday(page, "Taxes");
  await pickForToday(page, "Garden");
  await expect(freeDoors(page)).toHaveCount(0);
  await expect(page.getByText("3 of 3 open")).toBeVisible();

  // Today is full: main quests are greyed out, quick quests still fit.
  await page.getByRole("button", { name: "Pick from backlog" }).click();
  const sheet = page.getByRole("dialog", { name: "Pick from backlog" });
  await expect(sheet.getByText(/Today has 3 open main quests/)).toBeVisible();
  await expect(sheet.getByRole("button", { name: /^Attic/ })).toBeDisabled();
  await sheet.getByRole("button", { name: /^Water plants/ }).click();
  await expect(page.getByRole("heading", { name: "Side chambers" })).toBeVisible();
  await expect(questRow(page, "Water plants")).toBeVisible();

  // "Later" returns a quest to the backlog and frees its door.
  await page.getByRole("button", { name: "Later: Taxes" }).click();
  await expect(questRow(page, "Taxes")).toHaveCount(0);
  await expect(freeDoors(page)).toHaveCount(1);

  // A done quest stays in view, ticked off, and frees its door too.
  const laundry = page.getByRole("checkbox", { name: "Laundry" }).filter({ visible: true });
  await laundry.click();
  await expect(laundry).toBeChecked();
  await expect(page.getByText("1 of 3 open")).toBeVisible();
  await expect(freeDoors(page)).toHaveCount(2);
});

test("open quests of yesterday are offered again, not shown as overdue", async ({ page }) => {
  await register(page, uniqueUsername("today"));
  await questOnDay(page, "Call the bank", 3, localDay(-1));
  await questOnDay(page, "Fix the shelf", 5, localDay(-1));
  await questOnDay(page, "Reply to Anna", 1, localDay(-1));

  await openQuests(page);
  const card = page.getByRole("region", { name: "Carry over" });
  await expect(card.getByText("Still open from yesterday: pick them up again?")).toBeVisible();
  // Everything fits, so everything is preselected; leave one behind.
  await expect(card.getByRole("checkbox", { name: "Reply to Anna" })).toBeChecked();
  await card.getByRole("checkbox", { name: "Fix the shelf" }).click();
  await card.getByRole("button", { name: "Pick up" }).click();

  await expect(card).toBeHidden();
  await expect(questRow(page, "Call the bank")).toBeVisible();
  await expect(questRow(page, "Reply to Anna")).toBeVisible();
  await expect(questRow(page, "Fix the shelf")).toHaveCount(0);
  await expect(freeDoors(page)).toHaveCount(2);
});

test("the edit screen puts a quest on Today, and Today speaks plainly in neutral mode", async ({ page }) => {
  await register(page, uniqueUsername("today"));
  await addQuest(page, "Book the dentist", "S");

  await openQuests(page);
  await page.getByRole("tab", { name: "Backlog", exact: true }).click();
  await questRow(page, "Book the dentist").click();
  await page.getByRole("switch", { name: "On Today" }).click();
  await page.getByRole("button", { name: "Save", exact: true }).click();
  await expect(page.getByText("Quest saved")).toBeVisible();
  await expect(questRow(page, "Book the dentist")).toContainText("Today");

  await page.getByRole("tab", { name: "Today", exact: true }).click();
  await expect(questRow(page, "Book the dentist")).toBeVisible();
  await expect(page.getByRole("heading", { name: "Doors" })).toBeVisible();

  // Neutral mode: the same screen without the game world.
  await openMe(page);
  await page.getByRole("switch", { name: "Game terms" }).click();
  await page.getByRole("tab", { name: "Home", exact: true }).click();
  await expect(page.getByRole("heading", { name: "Today's tasks" })).toBeVisible();
  await expect(page.getByRole("heading", { name: "Quick tasks" })).toBeVisible();
  await expect(freeDoors(page).first()).toHaveAccessibleName(/^Free slot: pick a task$/);
});

test("the energy check-in sorts bigger quests out of the way, never out of reach", async ({ page }) => {
  await register(page, uniqueUsername("today"));
  await addQuest(page, "Water plants", "XS");
  await addQuest(page, "Dishes", "S");
  await addQuest(page, "Taxes", "L");
  await addQuest(page, "Attic", "XXL");
  await addQuest(page, "Call grandma");

  await openQuests(page);
  const levels = page.getByRole("button", { name: /^(Low|Normal|High)$/ }).filter({ visible: true });
  // Nothing is chosen at first, and then nothing is sorted out.
  await expect(levels).toHaveCount(3);
  for (const level of await levels.all()) {
    await expect(level).toHaveAttribute("aria-selected", "false");
  }
  const sheet = page.getByRole("dialog", { name: "Pick from backlog" });
  const bigger = sheet.getByRole("button", { name: /^Bigger quests/ });
  await page.getByRole("button", { name: "Pick from backlog" }).click();
  await expect(sheet.getByRole("button", { name: /^Attic/ })).toBeVisible();
  await expect(bigger).toHaveCount(0);
  await sheet.getByRole("button", { name: "Close" }).click();
  await expect(sheet).toBeHidden();

  // Low: XS and S, and quests without a size, stay on top; the rest waits collapsed.
  const low = page.getByRole("button", { name: "Low", exact: true }).filter({ visible: true });
  await low.click();
  await expect(low).toHaveAttribute("aria-selected", "true");
  await page.getByRole("button", { name: "Pick from backlog" }).click();
  await expect(sheet.getByRole("button", { name: /^Dishes/ })).toBeVisible();
  await expect(sheet.getByRole("button", { name: /^Call grandma/ })).toBeVisible();
  await expect(bigger).toHaveAccessibleName("Bigger quests (2)");
  await expect(sheet.getByRole("button", { name: /^Taxes/ })).toHaveCount(0);
  await bigger.click();
  await sheet.getByRole("button", { name: /^Taxes/ }).click();
  await expect(sheet).toBeHidden();
  await expect(questRow(page, "Taxes")).toBeVisible();

  // The choice is kept for the day, on this device, and a second tap clears it.
  await page.reload();
  await expect(low).toHaveAttribute("aria-selected", "true");
  await low.click();
  await expect(low).toHaveAttribute("aria-selected", "false");
  await page.getByRole("button", { name: "Pick from backlog" }).click();
  await expect(sheet.getByRole("button", { name: /^Attic/ })).toBeVisible();
  await expect(bigger).toHaveCount(0);
});

test("a first step stands in for its quest on Today until it is checked off", async ({ page }) => {
  await register(page, uniqueUsername("step"));
  await addQuest(page, "Taxes", "L");
  await openQuests(page);
  await pickForToday(page, "Taxes");

  // Entered in the edit screen only.
  await questRow(page, "Taxes").click();
  await page.getByLabel("First step (optional, under 2 minutes)").fill("Open the folder");
  await page.getByRole("button", { name: "Save", exact: true }).click();

  // Today shows the step large and the quest small; its box ticks off only the step.
  const step = page.getByRole("checkbox", { name: "First step: Open the folder" });
  await expect(step).toBeVisible();
  await expect(questRow(page, "Taxes")).toContainText("Open the folder");
  await step.click();
  await expect(step).toBeHidden();
  const quest = page.getByRole("checkbox", { name: "Taxes", exact: true }).filter({ visible: true });
  await expect(quest).toHaveAttribute("aria-checked", "false");
  await expect(questRow(page, "Taxes")).not.toContainText("Open the folder");

  // The edit screen shows the check and can clear it again.
  await questRow(page, "Taxes").click();
  const done = page.getByRole("switch", { name: "First step done" });
  await expect(done).toBeChecked();
  await done.click();
  await page.getByRole("button", { name: "Save", exact: true }).click();
  await expect(page.getByRole("checkbox", { name: "First step: Open the folder" })).toBeVisible();
});
