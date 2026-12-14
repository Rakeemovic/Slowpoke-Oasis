import { expect, test, type Browser, type Page } from "@playwright/test";

import {
  createHousehold,
  openLedger,
  openQuestCapture,
  openQuests,
  openSection,
  register,
  uniqueUsername,
} from "./helpers";

/** Opens the household quest board, the pill "Guild" in the Quests module. */
async function openGuild(page: Page): Promise<void> {
  await openQuests(page);
  await page.getByRole("tab", { name: "Guild", exact: true }).click();
}

/** The quest's row on the board or in the backlog; earlier screens stay hidden in the DOM. */
function questLink(page: Page, title: string) {
  return page.locator('a[href*="/quests/"]').filter({ hasText: title }).filter({ visible: true });
}

/**
 * Registers an owner and a member in two browser contexts and shares the
 * household "Flat" between them; the owner ends up back on Home.
 */
async function shareHousehold(ownerPage: Page, browser: Browser): Promise<{ memberPage: Page; member: string }> {
  const memberPage = await (await browser.newContext()).newPage();
  const member = uniqueUsername("mem");
  await register(ownerPage, uniqueUsername("own"));
  await register(memberPage, member);

  await createHousehold(ownerPage, "Flat");
  await openLedger(ownerPage, "Flat");
  await openSection(ownerPage, "Members");
  await ownerPage.getByLabel("Add member").fill(member);
  await ownerPage.getByRole("button", { name: "Add member" }).click();
  await expect(ownerPage.getByText(member)).toBeVisible();
  // The members screen sits above the tab bar; a fresh load is the short way home.
  await ownerPage.goto("/");
  return { memberPage, member };
}

test("two members add, take, report and confirm a household quest", async ({ page: ownerPage, browser }) => {
  const { memberPage } = await shareHousehold(ownerPage, browser);

  // The member adds a quest to the board: on the guild pill "+" aims at the household.
  await openGuild(memberPage);
  const sheet = await openQuestCapture(memberPage);
  await expect(sheet.getByRole("button", { name: "Add to Backlog · Flat" })).toBeVisible();
  await sheet.getByLabel("Title", { exact: true }).fill("Clean the windows");
  await sheet.getByRole("button", { name: "M", exact: true }).click();
  await sheet.getByRole("button", { name: "Save", exact: true }).click();
  await expect(sheet).toBeHidden();
  await expect(memberPage.getByText("Open", { exact: true })).toBeVisible();

  // The owner takes it from the board; it moves to "Taken" with them as holder.
  await openGuild(ownerPage);
  await ownerPage.getByRole("button", { name: "Take: Clean the windows" }).click();
  await expect(questLink(ownerPage, "Clean the windows")).toContainText("You");

  // In the owner's backlog it names its household; ticking it off only reports it.
  await ownerPage.getByRole("tab", { name: "Backlog", exact: true }).click();
  const held = questLink(ownerPage, "Clean the windows");
  await expect(held).toContainText("Flat");
  const check = ownerPage.getByRole("checkbox", { name: "Clean the windows" }).filter({ visible: true });
  await check.click();
  await expect(held).toContainText("Waiting for confirmation");
  await expect(check).toBeChecked();
  // Ticking it again takes the report back, once more reports it again.
  await check.click();
  await expect(held).not.toContainText("Waiting for confirmation");
  await check.click();
  await expect(held).toContainText("Waiting for confirmation");

  // The member's Today points to the quest to confirm; confirming asks first.
  await openQuests(memberPage);
  await memberPage.getByRole("link", { name: /1 quest to confirm/ }).click();
  await memberPage.getByRole("button", { name: "Confirm: Clean the windows" }).click();
  await memberPage.getByRole("alertdialog").getByRole("button", { name: "Confirm" }).click();
  await expect(memberPage.getByText("Done", { exact: true })).toBeVisible();
  await expect(memberPage.getByText("To confirm", { exact: true })).toHaveCount(0);

  // The owner sees it done on the board, and the member has nothing left to confirm.
  await ownerPage.getByRole("tab", { name: "Guild", exact: true }).click();
  await expect(ownerPage.getByText("Done", { exact: true })).toBeVisible();
  await memberPage.getByRole("tab", { name: "Today", exact: true }).click();
  await expect(memberPage.getByRole("link", { name: /to confirm/ })).toHaveCount(0);
});

test("the owner hands a quest over, it comes back, and without anyone to confirm it a report finishes it", async ({
  page: ownerPage,
  browser,
}) => {
  const { memberPage, member } = await shareHousehold(ownerPage, browser);

  // The owner adds a quest from the board and hands it to the member.
  await openGuild(ownerPage);
  const sheet = await openQuestCapture(ownerPage);
  await sheet.getByLabel("Title", { exact: true }).fill("Laundry");
  await sheet.getByRole("button", { name: "Save", exact: true }).click();
  await expect(sheet).toBeHidden();
  await questLink(ownerPage, "Laundry").click();
  await expect(ownerPage.getByText("Open, nobody has taken it yet")).toBeVisible();
  await ownerPage.getByRole("button", { name: member }).click();
  await expect(ownerPage.getByText(`Taken by ${member}`)).toBeVisible();

  // The member finds it in their backlog and gives it back from its screen.
  await openQuests(memberPage);
  await memberPage.getByRole("tab", { name: "Backlog", exact: true }).click();
  await questLink(memberPage, "Laundry").click();
  await expect(memberPage.getByText("Taken by you")).toBeVisible();
  // Only its creator and the owner change it.
  await expect(memberPage.getByRole("button", { name: "Save" })).toHaveCount(0);
  await memberPage.getByRole("button", { name: "Give back" }).click();
  await expect(memberPage.getByText("Open, nobody has taken it yet")).toBeVisible();

  // The owner takes away the member's right to confirm.
  await ownerPage.goto("/");
  await openLedger(ownerPage, "Flat");
  await openSection(ownerPage, "Members");
  const right = ownerPage.getByRole("switch", { name: `${member} may confirm quests` });
  await expect(right).toBeChecked();
  await right.click();
  await expect(right).not.toBeChecked();

  // With nobody else left to confirm, reporting the quest finishes it at once (rule H5).
  await ownerPage.goto("/");
  await openGuild(ownerPage);
  await ownerPage.getByRole("button", { name: "Take: Laundry" }).click();
  await ownerPage.getByRole("tab", { name: "Backlog", exact: true }).click();
  await ownerPage.getByRole("checkbox", { name: "Laundry" }).filter({ visible: true }).click();
  await expect(questLink(ownerPage, "Laundry")).toContainText("Done today");

  // So the member has nothing to confirm: no card on Today, nothing waiting on the board.
  await memberPage.goto("/");
  await openGuild(memberPage);
  await expect(memberPage.getByText("Done", { exact: true })).toBeVisible();
  await expect(memberPage.getByText("To confirm", { exact: true })).toHaveCount(0);
  await memberPage.getByRole("tab", { name: "Today", exact: true }).click();
  await expect(memberPage.getByRole("button", { name: "Pick from backlog" })).toBeVisible();
  await expect(memberPage.getByRole("link", { name: /to confirm/ })).toHaveCount(0);
});
