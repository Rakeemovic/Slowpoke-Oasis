import { expect, test, type Locator, type Page } from "@playwright/test";

import { addQuest, openQuests, pickForToday, questRow, register, uniqueUsername } from "./helpers";

/** Adds a step in the open edit screen; it appears in the list of steps. */
async function addStep(page: Page, title: string): Promise<void> {
  await page.getByLabel("New step").fill(title);
  await page.getByRole("button", { name: "Add", exact: true }).click();
  await expect(stepBox(page, title)).toBeVisible();
}

/** A step's check box in the edit screen. */
function stepBox(page: Page, title: string): Locator {
  return page.getByLabel("Steps", { exact: true }).getByRole("checkbox", { name: title, exact: true });
}

/** The titles of the steps in the edit screen, top to bottom. */
async function stepOrder(page: Page): Promise<string[]> {
  return page
    .getByLabel("Steps", { exact: true })
    .getByRole("checkbox")
    .evaluateAll((boxes) => boxes.map((b) => b.getAttribute("aria-label") ?? ""));
}

/** Drags a step by its handle by `rows` rows (negative = up). */
async function dragStep(page: Page, title: string, rows: number): Promise<void> {
  const handle = page.getByLabel(`Reorder ${title}`);
  const box = await handle.boundingBox();
  if (!box) {
    throw new Error(`no handle for ${title}`);
  }
  const x = box.x + box.width / 2;
  const y = box.y + box.height / 2;
  await page.mouse.move(x, y);
  await page.mouse.down();
  // In small moves, so the gesture activates and follows the pointer.
  for (let i = 1; i <= 10; i++) {
    await page.mouse.move(x, y + (rows * box.height * i) / 10);
  }
  await page.mouse.up();
}

test("steps are added, reordered by dragging and checked off from Today", async ({ page }) => {
  await register(page, uniqueUsername("steps"));
  await addQuest(page, "Clean the flat", "L");
  await openQuests(page);
  await pickForToday(page, "Clean the flat");

  await questRow(page, "Clean the flat").click();
  await page.getByLabel("First step (optional, under 2 minutes)").fill("Open the windows");
  await page.getByRole("button", { name: "Save", exact: true }).click();

  await questRow(page, "Clean the flat").click();
  await addStep(page, "Kitchen");
  await addStep(page, "Bathroom");
  await addStep(page, "Hallway");
  await dragStep(page, "Hallway", -2);
  await expect.poll(() => stepOrder(page)).toEqual(["Hallway", "Kitchen", "Bathroom"]);
  // Accepting the quest counts as a done step, so the bar starts at 1 of 4 (#60).
  await expect(progress(page)).toHaveAttribute("aria-valuenow", "25");

  // Renaming goes through the step's editor.
  await page.getByRole("button", { name: "Edit step Bathroom" }).click();
  await page.getByLabel("Step", { exact: true }).fill("Bath");
  await page.getByRole("button", { name: "Save step" }).click();
  await expect(stepBox(page, "Bath")).toBeVisible();
  await page.goBack();

  // Today: first the first step, then the steps in their order.
  await expect(questRow(page, "Clean the flat")).toContainText("0/3 steps");
  await page.getByRole("checkbox", { name: "First step: Open the windows" }).click();
  for (const title of ["Hallway", "Kitchen"]) {
    const next = page.getByRole("checkbox", { name: `Next step: ${title}` });
    await next.click();
    await expect(next).toBeHidden();
  }
  await expect(questRow(page, "Clean the flat")).toContainText("2/3 steps");
  await expect(progress(page)).toHaveAttribute("aria-valuenow", "75");

  // The last step completes the quest.
  await page.getByRole("checkbox", { name: "Next step: Bath" }).click();
  const quest = page.getByRole("checkbox", { name: "Clean the flat", exact: true }).filter({ visible: true });
  await expect(quest).toHaveAttribute("aria-checked", "true");
  await expect(progress(page)).toHaveAttribute("aria-label", "Progress 100 %, done");
});

/** The visible progress bar with a head start; one quest has steps in this test. */
function progress(page: Page): Locator {
  return page.getByRole("progressbar").filter({ visible: true });
}

test("a warden's steps get sizes and the warden is marked in the backlog", async ({ page }) => {
  await register(page, uniqueUsername("warden"));
  await addQuest(page, "Move house", "XL");
  await openQuests(page);
  await page.getByRole("tab", { name: "Backlog" }).click();

  await questRow(page, "Move house").click();
  await addStep(page, "Pack books");
  // No sizes on a normal quest.
  const editor = page.getByLabel("Edit step", { exact: true });
  await page.getByRole("button", { name: "Edit step Pack books" }).click();
  await expect(editor).toBeVisible();
  await expect(editor.getByRole("button", { name: "M", exact: true })).toBeHidden();
  await page.getByRole("button", { name: "Cancel" }).click();

  await page.getByRole("switch", { name: "Warden" }).click();
  await expect(page.getByRole("button", { name: "Edit step Pack books" })).toContainText("XS");
  await page.getByRole("button", { name: "Edit step Pack books" }).click();
  await editor.getByRole("button", { name: "M", exact: true }).click();
  await page.getByRole("button", { name: "Save step" }).click();
  await expect(page.getByRole("button", { name: "Edit step Pack books" })).toContainText("M");

  await page.goBack();
  await expect(questRow(page, "Move house")).toContainText("Warden");
  await expect(questRow(page, "Move house")).toContainText("0/1 steps");
});
