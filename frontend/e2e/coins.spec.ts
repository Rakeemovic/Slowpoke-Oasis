import { expect, test } from "@playwright/test";

import { addQuest, moduleTile, openQuests, questRow, register, uniqueUsername } from "./helpers";

test("a quest pays its size once, and the Quests tile shows the coins", async ({ page }) => {
  await register(page, uniqueUsername("coins"));
  await expect(moduleTile(page, "Quests")).toContainText("0 coins");
  await expect(moduleTile(page, "Quests")).toContainText("Floor 1 · Sand Vaults");
  await addQuest(page, "Taxes", "M");
  await openQuests(page);
  await page.getByRole("tab", { name: "Backlog" }).click();

  const box = page.getByRole("checkbox", { name: "Taxes", exact: true }).filter({ visible: true });
  await box.click();
  await expect(page.getByText("Quest done · +3 coins")).toBeVisible();

  // Opened again and checked off again: no more coins (rule G4).
  await box.click();
  await expect(box).toHaveAttribute("aria-checked", "false");
  await box.click();
  await expect(box).toHaveAttribute("aria-checked", "true");
  await expect(page.getByText("Quest done", { exact: true })).toBeVisible();

  await page.getByRole("tab", { name: "Home", exact: true }).click();
  await page.getByRole("tab", { name: "Home", exact: true }).click();
  await expect(moduleTile(page, "Quests")).toContainText("3 coins");
});

test("a warden pays its steps and a bonus when all are done, reaching floor 2", async ({ page }) => {
  await register(page, uniqueUsername("bonus"));
  await addQuest(page, "Move house", "XL");
  await openQuests(page);
  await page.getByRole("tab", { name: "Backlog" }).click();

  await questRow(page, "Move house").click();
  await page.getByRole("switch", { name: "Warden" }).click();
  await page.getByLabel("New step").fill("Pack books");
  await page.getByRole("button", { name: "Add", exact: true }).click();
  // The only step: XS pays 1, the bonus 21; the quest's own size pays nothing.
  await page.getByLabel("Steps", { exact: true }).getByRole("checkbox", { name: "Pack books" }).click();
  await expect(page.getByText("Quest done · +22 coins")).toBeVisible();
  // 22 XP: floor 2 starts at 20 (rule G6).
  await expect(page.getByText("Floor 2 reached!")).toBeVisible();

  // The edit screen lies above the tab bar.
  await page.goBack();
  await page.getByRole("tab", { name: "Home", exact: true }).click();
  await page.getByRole("tab", { name: "Home", exact: true }).click();
  await expect(moduleTile(page, "Quests")).toContainText("22 coins");
  await expect(moduleTile(page, "Quests")).toContainText("Floor 2 · Sand Vaults");
});
