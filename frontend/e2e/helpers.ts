import { expect, type Locator, type Page } from "@playwright/test";

export const PASSWORD = "correct horse battery";

/**
 * A username no other test uses, so tests can run in parallel against the
 * same database. Usernames allow 3–32 lowercase letters, digits or "_".
 */
export function uniqueUsername(prefix: string): string {
  return `${prefix}_${Date.now().toString(36)}${Math.random().toString(36).slice(2, 6)}`;
}

/**
 * Matches an amount as the app shows it in the de-DE locale, e.g. "12,50 €".
 * Intl puts a non-breaking space before "€", hence \s instead of " ".
 */
export function euros(amount: string): RegExp {
  return new RegExp(`${escape(amount)}\\s€`);
}

/**
 * The estimated account balance that every ledger card and the ledger screen
 * show. Earlier screens stay hidden in the DOM, hence only visible ones.
 */
export function balance(scope: Page | Locator, amount: string): Locator {
  return scope.getByLabel(new RegExp(`^Estimated account balance: ${escape(amount)}\\s€$`)).filter({ visible: true });
}

const TABS = ["Overview", "Budget", "Pots", "More"];

/**
 * Opens a part of the open ledger: one of its pills (role "tab"), or a screen
 * listed under "More" (Recurring, Categories, Members, …), which goes there first.
 */
export async function openSection(page: Page, name: string): Promise<void> {
  if (TABS.includes(name)) {
    await page.getByRole("tab", { name, exact: true }).click();
    return;
  }
  await page.getByRole("tab", { name: "More", exact: true }).click();
  await page.getByRole("link", { name: new RegExp(`^${escape(name)} `) }).click();
}

/**
 * Returns from a screen opened through a tab of the ledger to its overview.
 * The browser's back button would return to the tab instead.
 */
export async function backToOverview(page: Page): Promise<void> {
  await page.goBack();
  await openSection(page, "Overview");
  await expect(page.getByText("Estimated account balance", { exact: true })).toBeVisible();
}

/** Creates an account, confirms the recovery code and returns that code. */
export async function register(page: Page, username: string): Promise<string> {
  await page.goto("/register");
  await page.getByLabel("Username").fill(username);
  await page.getByLabel("Display name").fill(username);
  await page.getByLabel("Password").fill(PASSWORD);
  await page.getByRole("button", { name: "Create account" }).click();
  const code = await recoveryCode(page);
  await page.getByRole("button", { name: "I have saved it, continue" }).click();
  await expectHome(page);
  return code;
}

/** The recovery code the app shows after registration or a reset: six words. */
export async function recoveryCode(page: Page): Promise<string> {
  const shown = page.getByLabel("Recovery code", { exact: true });
  await expect(shown).toHaveText(/^\s*\S+( \S+){5}\s*$/);
  return (await shown.innerText()).trim();
}

export async function signIn(page: Page, username: string, password = PASSWORD): Promise<void> {
  await page.getByLabel("Username").fill(username);
  await page.getByLabel("Password").fill(password);
  await page.getByRole("button", { name: "Sign in" }).click();
}

/** Opens "Me" in the bottom bar: account settings and signing out. */
export async function openMe(page: Page): Promise<void> {
  await page.getByRole("tab", { name: "Me", exact: true }).click();
}

export async function signOut(page: Page): Promise<void> {
  await openMe(page);
  await page.getByRole("button", { name: "Sign out" }).click();
}

/** The tile on the home hub that opens a module, e.g. "Money" or "Quests". */
export function moduleTile(page: Page, name: string): Locator {
  return page.getByRole("link", { name: new RegExp(`^${escape(name)}`) });
}

/** Home is the hub with the module tiles. */
export async function expectHome(page: Page): Promise<void> {
  await expect(moduleTile(page, "Money")).toBeVisible();
}

/**
 * The button above the pills that names the open ledger and opens the ledger
 * switch. Without a name it matches whichever ledger is open.
 */
export function ledgerSwitch(page: Page, name?: string): Locator {
  const label = name ? new RegExp(`^${escape(name)}, switch ledger$`) : /, switch ledger$/;
  return page.getByRole("button", { name: label }).filter({ visible: true }).first();
}

/** Opens the Money module from the hub; it opens the ledger used last, else the personal one. */
export async function openMoney(page: Page): Promise<void> {
  await page.getByRole("tab", { name: "Home", exact: true }).click();
  await moduleTile(page, "Money").click();
  await expectMoney(page);
}

export async function expectMoney(page: Page): Promise<void> {
  await expect(ledgerSwitch(page)).toBeVisible();
}

/** Opens the ledger switch and returns its sheet, which lists every ledger with its balance. */
export async function openLedgerSwitch(page: Page): Promise<Locator> {
  await ledgerSwitch(page).click();
  const sheet = page.getByRole("dialog", { name: "Switch ledger" });
  await expect(sheet).toBeVisible();
  return sheet;
}

/** A ledger's row in the open ledger switch. */
export function ledgerChoice(sheet: Locator, name: string): Locator {
  return sheet.getByRole("button", { name: new RegExp(`^${escape(name)}`) });
}

/** Switches the open Money module to another ledger through the switch above the pills. */
export async function switchLedger(page: Page, name: string): Promise<void> {
  await ledgerChoice(await openLedgerSwitch(page), name).click();
  await expect(ledgerSwitch(page, name)).toBeVisible();
}

/** Opens the overview of a ledger, through the hub and the ledger switch as needed. */
export async function openLedger(page: Page, name: string): Promise<void> {
  if (!(await ledgerSwitch(page).isVisible())) {
    await openMoney(page);
  }
  if (!(await ledgerSwitch(page, name).isVisible())) {
    await switchLedger(page, name);
  }
  await openSection(page, "Overview");
  await expect(page.getByText("Estimated account balance", { exact: true })).toBeVisible();
}

/** Creates a household under Me. Its ledger then shows up in the ledger switch. */
export async function createHousehold(page: Page, name: string): Promise<void> {
  await openMe(page);
  await page.getByLabel(/^(Guild|Household) name$/).fill(name);
  await page.getByRole("button", { name: /^Create (guild|household)$/ }).click();
  await expect(page.getByText(new RegExp(`“${escape(name)}” created`))).toBeVisible();
}

export interface Booking {
  kind: "Expense" | "Income";
  amount: string;
  category: string;
  /** Creates the category in the form instead of picking an existing one. */
  newCategory?: boolean;
  note?: string;
}

/**
 * Fills the booking form. The caller says whether the category is new,
 * because checking for it on screen would race with the categories loading.
 */
export async function fillBooking(scope: Page | Locator, booking: Booking): Promise<void> {
  await scope.getByRole("button", { name: booking.kind, exact: true }).click();
  await scope.getByLabel("Amount (€)").fill(booking.amount);
  const category = scope.getByRole("button", { name: booking.category, exact: true });
  if (booking.newCategory) {
    await scope.getByRole("button", { name: "New category", exact: true }).click();
    await scope.getByLabel(`New ${booking.kind.toLowerCase()} category`).fill(booking.category);
    await scope.getByRole("button", { name: "Add", exact: true }).click();
    await expect(category).toBeVisible();
  } else {
    await category.click();
  }
  await scope.getByLabel("Note (optional)").fill(booking.note ?? "");
}

/**
 * Opens the "+" sheet from the bottom bar for an expense or income and
 * returns it. Inside a ledger it books into that ledger, elsewhere into the
 * personal ledger. Outside a module the sheet starts with the type captured
 * last, so it switches to Expense if needed.
 */
export async function openCapture(page: Page): Promise<Locator> {
  await page.getByRole("button", { name: "Add", exact: true }).click();
  const dialog = page.getByRole("dialog");
  const expense = dialog.getByRole("tab", { name: "Expense", exact: true });
  if ((await expense.getAttribute("aria-selected")) !== "true") {
    await expense.click();
  }
  const sheet = page.getByRole("dialog", { name: "Add transaction" });
  await expect(sheet.getByLabel("Amount (€)")).toBeVisible();
  return sheet;
}

/** Opens the "+" sheet for a quest (switching to it if needed) and returns it. */
export async function openQuestCapture(page: Page): Promise<Locator> {
  await page.getByRole("button", { name: "Add", exact: true }).click();
  await page.getByRole("dialog").getByRole("tab", { name: "Quest", exact: true }).click();
  const sheet = page.getByRole("dialog", { name: "Add quest" });
  await expect(sheet.getByLabel("Title", { exact: true })).toBeVisible();
  return sheet;
}

/** Captures a quest through the "+" sheet: a title and, if given, a size. */
export async function addQuest(page: Page, title: string, size?: string): Promise<void> {
  const sheet = await openQuestCapture(page);
  await sheet.getByLabel("Title", { exact: true }).fill(title);
  if (size) {
    await sheet.getByRole("button", { name: size, exact: true }).click();
  }
  await sheet.getByRole("button", { name: "Save", exact: true }).click();
  await expect(sheet).toBeHidden();
}

/** Opens the Quests module from the hub; it opens on Today, and the pill "Backlog" lists every quest. */
export async function openQuests(page: Page): Promise<void> {
  await page.getByRole("tab", { name: "Home", exact: true }).click();
  await moduleTile(page, "Quests").click();
  await expect(page.getByRole("button", { name: "Pick from backlog" })).toBeVisible();
}

/** The free door slots on Today; each opens the backlog to pick a quest. */
export function freeDoors(page: Page): Locator {
  return page.getByRole("button", { name: /^(Free door|Free slot): pick a / }).filter({ visible: true });
}

/** On Today, picks a quest from the backlog through "Pick from backlog". */
export async function pickForToday(page: Page, title: string): Promise<void> {
  await page.getByRole("button", { name: "Pick from backlog" }).click();
  const sheet = page.getByRole("dialog", { name: "Pick from backlog" });
  await sheet.getByRole("button", { name: new RegExp(`^${escape(title)}`) }).click();
  await expect(sheet).toBeHidden();
}

/** A quest's row in the backlog: the link that opens it. Hidden screens stay in the DOM. */
export function questRow(page: Page, title: string): Locator {
  return page.locator('a[href*="/quests/"]').filter({ hasText: title }).filter({ visible: true });
}

/** Saves the booking in the "+" sheet; the sheet closes. */
export async function saveCapture(sheet: Locator): Promise<void> {
  await sheet.getByRole("button", { name: "Save", exact: true }).click();
  await expect(sheet).toBeHidden();
}

/** Books an income or expense into the open ledger through the "+" sheet. */
export async function book(page: Page, booking: Booking): Promise<void> {
  const sheet = await openCapture(page);
  await fillBooking(sheet, booking);
  await saveCapture(sheet);
  await expect(page.getByText("Estimated account balance", { exact: true })).toBeVisible();
}

/** In the "+" sheet, unfolds the line under the amount and picks a pot. */
export async function choosePot(page: Page, pot: string): Promise<void> {
  const sheet = page.getByRole("dialog", { name: "Add transaction" });
  await sheet.getByRole("button", { name: /^Book into / }).click();
  await sheet.getByRole("button", { name: pot, exact: true }).click();
}

/**
 * A row in the transaction list of the open ledger. Matched by its target, so
 * a row like "Transfer to …" is not confused with the "Transfer" button.
 * Rows the user may not change are no links and need page.getByText instead.
 */
export function transactionRow(page: Page, title: string): Locator {
  return page.locator('a[href*="/transactions/"]').filter({ hasText: title });
}

/** Creates a payment due today, so it falls into the current month whatever the date. */
export async function createPaymentDueToday(
  page: Page,
  name: string,
  amount: string,
  category: string,
  yearly = false,
): Promise<void> {
  await openSection(page, "Recurring");
  await page.getByRole("link", { name: "New recurring payment" }).click();
  await page.getByLabel("Name", { exact: true }).fill(name);
  await page.getByLabel("Amount (€)").fill(amount);
  await page.getByRole("button", { name: category, exact: true }).click();
  if (yearly) {
    await page.getByRole("button", { name: "Yearly", exact: true }).click();
  }
  await page.getByLabel("Due day (1–31)").fill(String(new Date().getDate()));
  await page.getByRole("button", { name: "Save" }).click();
  await expect(page.getByRole("link", { name: new RegExp(`^${name} `) })).toContainText(`on day ${new Date().getDate()}`);
  await backToOverview(page);
}

/**
 * Opens a pot from the pot list and waits for its form. A click that lands
 * while the list is still reloading can get lost under load (the traces of
 * two failed runs show no request after it), so the click is repeated until
 * the form is there.
 */
export async function openPot(page: Page, name: string | RegExp): Promise<void> {
  await expect(async () => {
    await page.getByRole("link", { name }).click({ timeout: 3000 });
    await expect(page.getByLabel("Name", { exact: true })).toBeVisible({ timeout: 3000 });
  }).toPass({ timeout: 20_000 });
}

/**
 * The fill of a progress row (see ProgressRow), named like the row. It is
 * decoration for screen readers, so it is found by its label, and a fill of
 * 0 % has no size. Screens that are not shown stay in the DOM, hidden; only
 * the bar on the shown screen counts.
 */
export function bar(page: Page, name: string): Locator {
  // A fill of 0 % has no size and never counts as visible, so visibility is
  // checked on the row that holds it.
  const fill = `[aria-label="${name} progress"]`;
  return page.locator(`:has(> ${fill})`).filter({ visible: true }).locator(fill);
}

function escape(text: string): string {
  return text.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
}

/** Opens the Shopping module ("Market" with game terms) from the hub on the list it opens with. */
export async function openShopping(page: Page): Promise<void> {
  await page.getByRole("tab", { name: "Home", exact: true }).click();
  await moduleTile(page, "Market").click();
  await expect(shoppingListSwitch(page)).toBeVisible();
}

/** The button naming the open shopping list and its scope; it opens the list switch. */
export function shoppingListSwitch(page: Page, list?: string, scope?: string): Locator {
  const label = list && scope ? new RegExp(`^${escape(list)}, ${escape(scope)}, switch list$`) : /, switch list$/;
  return page.getByRole("button", { name: label }).filter({ visible: true });
}

/** An item on the open shopping list; its name starts the row's link. */
export function shoppingItem(page: Page, text: string): Locator {
  return page.getByRole("link", { name: new RegExp(`^${escape(text)}`) }).filter({ visible: true });
}

/** Adds a shopping item through the "+" sheet to the list it preselects. */
export async function addShoppingItem(page: Page, text: string, amount?: string): Promise<void> {
  const sheet = await openItemCapture(page);
  await sheet.getByLabel("Item", { exact: true }).fill(text);
  if (amount) {
    await sheet.getByLabel("Amount (optional)").fill(amount);
  }
  await sheet.getByRole("button", { name: "Save", exact: true }).click();
  await expect(sheet).toBeHidden();
}

/** Opens the "+" sheet for a shopping item and returns it. */
export async function openItemCapture(page: Page): Promise<Locator> {
  await page.getByRole("button", { name: "Add", exact: true }).click();
  await page.getByRole("dialog").getByRole("tab", { name: "Item", exact: true }).click();
  return page.getByRole("dialog", { name: "Add item" });
}

/** Opens the Catalog pill of the Shopping module. */
export async function openCatalog(page: Page): Promise<void> {
  await openShopping(page);
  await page.getByRole("tab", { name: "Catalog", exact: true }).click();
}

/** Fills the package fields of a product form: size with unit, and the price if given. */
export async function fillPackage(page: Page, size: string, unit: string, price?: string): Promise<void> {
  await page.getByLabel("Package size", { exact: true }).fill(size);
  await page.getByRole("button", { name: unit, exact: true }).click();
  if (price) {
    await page.getByLabel("Price (optional)").fill(price);
  }
}
