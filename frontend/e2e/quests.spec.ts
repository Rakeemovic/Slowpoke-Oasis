import { expect, test } from "@playwright/test";

import {
  addQuest,
  expectHome,
  openCapture,
  openLedger,
  openQuests,
  questRow,
  register,
  uniqueUsername,
} from "./helpers";

test("a quest is captured from home in three taps and lands in the backlog", async ({ page }) => {
  await register(page, uniqueUsername("quest"));

  // "+", the title, Save: the size is one optional tap more.
  await addQuest(page, "Call the plumber", "S");
  await expect(page.getByText("Quest added to the backlog")).toBeVisible();

  await openQuests(page);
  await page.getByRole("tab", { name: "Backlog", exact: true }).click();
  await expect(questRow(page, "Call the plumber")).toContainText("S");
  // Pressing the open Home tab again returns to the hub.
  await page.getByRole("tab", { name: "Home", exact: true }).click();
  await expectHome(page);

  // Outside a module the sheet starts with the type captured last.
  await page.getByRole("tab", { name: "Search", exact: true }).click();
  await page.getByRole("button", { name: "Add", exact: true }).click();
  await expect(page.getByRole("dialog", { name: "Add quest" })).toBeVisible();
  await page.getByRole("dialog").getByRole("button", { name: "Close" }).click();

  // Inside a ledger it starts with an expense all the same.
  await openLedger(page, "Personal");
  await page.getByRole("button", { name: "Add", exact: true }).click();
  await expect(page.getByRole("dialog", { name: "Add transaction" })).toBeVisible();
});

test("a quest is edited, ticked off, opened again and deleted", async ({ page }) => {
  await register(page, uniqueUsername("quest"));
  await openQuests(page);
  await page.getByRole("tab", { name: "Backlog", exact: true }).click();
  await expect(page.getByText("Your backlog is empty")).toBeVisible();

  // Inside the module the sheet starts with a quest, whatever was picked before.
  const booking = await openCapture(page);
  await booking.getByRole("button", { name: "Close" }).click();
  await page.getByRole("button", { name: "Add", exact: true }).click();
  const sheet = page.getByRole("dialog", { name: "Add quest" });
  await sheet.getByLabel("Title", { exact: true }).fill("Sort the papers");
  await sheet.getByRole("button", { name: "Save", exact: true }).click();
  await expect(sheet).toBeHidden();

  // The size explains itself on request.
  await questRow(page, "Sort the papers").click();
  await page.getByRole("button", { name: "About sizes" }).click();
  await expect(page.getByText(/XS is a quick one/)).toBeVisible();

  await page.getByLabel("Title", { exact: true }).fill("Sort the tax papers");
  await page.getByRole("button", { name: "M", exact: true }).click();
  await page.getByRole("button", { name: "Paperwork", exact: true }).click();
  await page.getByLabel("Due date (optional, YYYY-MM-DD)").fill("2030-01-31");
  await page.getByLabel("Note (optional)").fill("Folder in the hall");
  await page.getByRole("switch", { name: "Takes courage" }).click();
  await page.getByRole("button", { name: "Save", exact: true }).click();
  await expect(page.getByText("Quest saved")).toBeVisible();

  const row = questRow(page, "Sort the tax papers");
  await expect(row).toContainText("M · Paperwork · Due");

  // The edit screen keeps what was saved.
  await row.click();
  await expect(page.getByLabel("Note (optional)")).toHaveValue("Folder in the hall");
  await expect(page.getByRole("switch", { name: "Takes courage" })).toBeChecked();
  await page.goBack();

  // Ticking it off moves it to "Done"; ticking again opens it again.
  const box = page.getByRole("checkbox", { name: "Sort the tax papers" }).filter({ visible: true });
  await box.click();
  await expect(page.getByText("Quest done")).toBeVisible();
  await expect(box).toBeChecked();
  await expect(page.getByText(/No open quests/)).toBeVisible();
  await box.click();
  await expect(box).not.toBeChecked();

  await questRow(page, "Sort the tax papers").click();
  await page.getByRole("button", { name: "Delete quest" }).click();
  await page.getByRole("button", { name: "Delete", exact: true }).click();
  await expect(page.getByText("Quest deleted")).toBeVisible();
  await expect(page.getByText("Your backlog is empty")).toBeVisible();
});
