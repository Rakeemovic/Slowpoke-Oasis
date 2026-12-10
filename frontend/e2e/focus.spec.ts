import { expect, test, type Page } from "@playwright/test";

import { addQuest, openQuests, pickForToday, register, uniqueUsername } from "./helpers";

/** Puts a new quest on Today and starts its 10 minute focus timer from its row. */
async function startFocus(page: Page, title: string): Promise<void> {
  await register(page, uniqueUsername("focus"));
  await addQuest(page, title, "M");
  await openQuests(page);
  await pickForToday(page, title);
  await page.getByRole("button", { name: `Start 10 min: ${title}` }).click();
  await expect(timer(page)).toHaveAttribute("aria-label", "About 10 min left");
}

function timer(page: Page) {
  return page.getByRole("timer").filter({ visible: true });
}

/** Drags the length slider to the stop at `index` of the 32 stops (1–10, then 15–120 in fives). */
async function slideTo(page: Page, index: number): Promise<void> {
  const box = await page.getByRole("slider", { name: "Length" }).boundingBox();
  if (!box) {
    throw new Error("no slider");
  }
  const y = box.y + box.height / 2;
  const from = box.x + (9 / 31) * box.width;
  const to = box.x + (index / 31) * box.width;
  await page.mouse.move(from, y);
  await page.mouse.down();
  // In small moves, so the gesture activates and follows the pointer.
  for (let i = 1; i <= 10; i++) {
    await page.mouse.move(from + ((to - from) * i) / 10, y);
  }
  await page.mouse.up();
}

test("the focus timer keeps running, changes its length and offers to check the quest off", async ({ page }) => {
  await page.clock.install();
  await startFocus(page, "Tidy the desk");

  // Index 12 is 25 minutes: past 10 the slider snaps to every 5 minutes.
  await slideTo(page, 12);
  await expect(page.getByRole("slider", { name: "Length" })).toHaveAttribute("aria-valuetext", "25 min");
  await expect(timer(page)).toHaveAttribute("aria-label", "About 25 min left");

  // Leaving the screen keeps the timer; the row opens it again.
  await page.goBack();
  await page.getByRole("button", { name: "Focus timer running: Tidy the desk" }).click();
  await expect(timer(page)).toHaveAttribute("aria-label", "About 25 min left");

  await page.clock.fastForward("25:01");
  await expect(page.getByText("Time's up, nice focus")).toBeVisible();
  await page.getByRole("button", { name: "Mark done" }).click();

  await expect(page.getByRole("checkbox", { name: "Tidy the desk" }).filter({ visible: true })).toBeChecked();
  await expect(page.getByRole("button", { name: /Start 10 min: Tidy the desk/ })).toHaveCount(0);
});

test("stopping the focus timer ends it without a trace", async ({ page }) => {
  await startFocus(page, "Call the landlord");
  await page.getByRole("button", { name: "Stop", exact: true }).click();

  await expect(page.getByRole("button", { name: "Start 10 min: Call the landlord" })).toBeVisible();
  await expect(page.getByRole("checkbox", { name: "Call the landlord" }).filter({ visible: true })).not.toBeChecked();
});
