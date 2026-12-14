import { request } from "@/api/client";
import type {
  Balance,
  Budget,
  Category,
  CategoryChange,
  Coins,
  DeletedTransaction,
  Household,
  Me,
  Member,
  NewCategory,
  NewLedgerTransfer,
  NewPot,
  NewPotTransfer,
  NewTask,
  NewTransaction,
  Occurrence,
  Completion,
  Paid,
  PlanScope,
  Pot,
  PotChange,
  PurposeReport,
  ReconcileInput,
  ReconcileResult,
  RecurringPayment,
  RecurringPaymentChange,
  RecurringPaymentInput,
  Redemption,
  ReserveRate,
  Reward,
  RewardInput,
  Routine,
  RoutineInput,
  SafeToSpend,
  SavingsGoal,
  SearchResult,
  Article,
  ArticleChange,
  ArticleInput,
  PantryItem,
  Recipe,
  RecipeInput,
  RecipeOnList,
  RecipeSuggestion,
  PriceChange,
  ProductChange,
  ProductInput,
  Shop,
  ShoppingItem,
  ShoppingItemInput,
  ShoppingList,
  ShoppingListChange,
  ShoppingTrip,
  CartItem,
  FinishTripInput,
  Subtask,
  Task,
  TaskCategory,
  TaskChange,
  TodayView,
  Transaction,
  TransactionChange,
  WeeklyRest,
  WeeklyReview,
} from "@/api/types";

// One small function per API endpoint, so screens never build URLs themselves.

export const auth = {
  /** The answer carries the recovery code. The server shows it only this once. */
  register: (input: { username: string; password: string; display_name: string }) =>
    request<{ id: string; recovery_code: string }>("POST", "/auth/register", input),

  /** Sets a new password with the recovery code. The code is used up; the answer carries a new one. */
  recover: (input: { username: string; recovery_code: string; new_password: string }) =>
    request<{ recovery_code: string }>("POST", "/auth/recover", input),

  /** Other devices are signed out; this one stays signed in. */
  changePassword: (currentPassword: string, newPassword: string) =>
    request<void>("PUT", "/auth/password", { current_password: currentPassword, new_password: newPassword }),

  /** Native apps receive a token. The web app asks for a cookie and gets no body. */
  login: (username: string, password: string, cookie: boolean) =>
    request<{ token: string } | undefined>("POST", "/auth/login", { username, password, cookie }),

  logout: () => request<void>("POST", "/auth/logout"),

  me: () => request<Me>("GET", "/me"),

  /** One day for the weekly reviews of all ledgers, 1 = Monday to 7 = Sunday (rule W1). */
  setReviewWeekday: (weekday: number) => request<void>("PUT", "/me/review-weekday", { weekday }),
};

export const households = {
  list: () => request<Household[]>("GET", "/households"),
  create: (name: string) => request<{ id: string; ledger_id: string }>("POST", "/households", { name }),

  members: (householdId: string) => request<Member[]>("GET", `/households/${enc(householdId)}/members`),

  /** Owner only. */
  addMember: (householdId: string, username: string) =>
    request<void>("POST", `/households/${enc(householdId)}/members`, { username }),

  /** The owner removes someone else, or any member removes themselves to leave. */
  removeMember: (householdId: string, userId: string) =>
    request<void>("DELETE", `/households/${enc(householdId)}/members/${enc(userId)}`),

  /** Owner only. The current owner becomes a regular member. */
  transferOwnership: (householdId: string, userId: string) =>
    request<void>("PUT", `/households/${enc(householdId)}/owner/${enc(userId)}`),

  /** Owner only: takes away or gives back a member's right to confirm quests (rule H6). */
  setConfirmRight: (householdId: string, userId: string, allowed: boolean) =>
    request<void>("PUT", `/households/${enc(householdId)}/members/${enc(userId)}/confirm-right`, { allowed }),

  /** The household quest board (rules H1–H7). Checking off and reopening go through tasks.complete/reopen. */
  quests: {
    list: (householdId: string, limit: number, offset: number, status?: "open" | "done") =>
      request<Task[]>(
        "GET",
        `/households/${enc(householdId)}/quests?limit=${limit}&offset=${offset}${status ? `&status=${status}` : ""}`,
      ),

    get: (householdId: string, questId: string) =>
      request<Task>("GET", `/households/${enc(householdId)}/quests/${enc(questId)}`),

    /** Every member may add a quest; it starts in the household backlog (rule H1). */
    create: (householdId: string, quest: NewTask) =>
      request<{ id: string }>("POST", `/households/${enc(householdId)}/quests`, quest),

    /** Creator and owner only (rule H1); no first step. */
    update: (householdId: string, questId: string, change: TaskChange, date: string) =>
      request<void>("PATCH", `/households/${enc(householdId)}/quests/${enc(questId)}?date=${enc(date)}`, change),

    /** Creator and owner only (rule H1). */
    remove: (householdId: string, questId: string) =>
      request<void>("DELETE", `/households/${enc(householdId)}/quests/${enc(questId)}`),

    take: (householdId: string, questId: string) =>
      request<void>("POST", `/households/${enc(householdId)}/quests/${enc(questId)}/take`),

    /** Owner only: pushes the quest to a member (rule H2). */
    assign: (householdId: string, questId: string, userId: string) =>
      request<void>("PUT", `/households/${enc(householdId)}/quests/${enc(questId)}/assignee`, { user_id: userId }),

    /** The holder hands the quest back to the household backlog (rule H2). */
    giveBack: (householdId: string, questId: string) =>
      request<void>("POST", `/households/${enc(householdId)}/quests/${enc(questId)}/give-back`),

    /** Another member with the right confirms a reported quest; final (rule H5). */
    confirm: (householdId: string, questId: string) =>
      request<void>("POST", `/households/${enc(householdId)}/quests/${enc(questId)}/confirm`),
  },
};

export const ledgers = {
  categories: (ledgerId: string) => request<Category[]>("GET", `/ledgers/${enc(ledgerId)}/categories`),

  /** Every member may create categories; a ledger has at most 50 (rule K7). */
  createCategory: (ledgerId: string, category: NewCategory) =>
    request<{ id: string }>("POST", `/ledgers/${enc(ledgerId)}/categories`, category),

  /** Owner only (rule K9). */
  updateCategory: (ledgerId: string, categoryId: string, change: CategoryChange) =>
    request<void>("PATCH", `/ledgers/${enc(ledgerId)}/categories/${enc(categoryId)}`, change),

  /**
   * Owner only. The bookings move to moveTo, another active category of the
   * same kind, or without it to the fallback category (rules K2, K6).
   */
  deleteCategory: (ledgerId: string, categoryId: string, moveTo?: string) =>
    request<{ moved_to: string; moved_transactions: number }>(
      "DELETE",
      `/ledgers/${enc(ledgerId)}/categories/${enc(categoryId)}${moveTo ? `?move_to=${enc(moveTo)}` : ""}`,
    ),

  /** Newest first. The server returns at most 100 by default and 500 at most; page with limit and offset. */
  transactions: (ledgerId: string, page: { limit: number; offset: number }) =>
    request<Transaction[]>("GET", `/ledgers/${enc(ledgerId)}/transactions?limit=${page.limit}&offset=${page.offset}`),

  createTransaction: (ledgerId: string, tx: NewTransaction | NewPotTransfer) =>
    request<{ id: string; topped_up_cents?: number }>("POST", `/ledgers/${enc(ledgerId)}/transactions`, tx),

  /** Bookings of all the user's ledgers whose text contains the query or whose amount equals it (rule X23). */
  search: (query: string, page: { limit: number; offset: number }) =>
    request<SearchResult[]>("GET", `/transactions/search?q=${enc(query)}&limit=${page.limit}&offset=${page.offset}`),
  transaction: (ledgerId: string, id: string) => request<Transaction>("GET", `/ledgers/${enc(ledgerId)}/transactions/${enc(id)}`),

  /** Incomes, expenses and transfers between pots; a transfer between ledgers can only be deleted. */
  updateTransaction: (ledgerId: string, id: string, change: TransactionChange | NewPotTransfer) =>
    request<void>("PATCH", `/ledgers/${enc(ledgerId)}/transactions/${enc(id)}`, change),

  /** Only the author may mark an expense as spontaneous (rule X20); nothing else changes. */
  markSpontaneous: (ledgerId: string, id: string, spontaneous: boolean) =>
    request<void>("PATCH", `/ledgers/${enc(ledgerId)}/transactions/${enc(id)}`, { is_spontaneous: spontaneous }),

  /** Soft delete; a transfer between ledgers loses both legs. */
  deleteTransaction: (ledgerId: string, id: string) =>
    request<void>("DELETE", `/ledgers/${enc(ledgerId)}/transactions/${enc(id)}`),

  /** Soft-deleted transactions that can still be restored (they are removed for good after 30 days). */
  deletedTransactions: (ledgerId: string, page: { limit: number; offset: number }) =>
    request<DeletedTransaction[]>(
      "GET",
      `/ledgers/${enc(ledgerId)}/transactions/deleted?limit=${page.limit}&offset=${page.offset}`,
    ),

  /** A transfer between ledgers comes back with both legs. */
  restoreTransaction: (ledgerId: string, id: string) =>
    request<void>("POST", `/ledgers/${enc(ledgerId)}/transactions/${enc(id)}/restore`),

  /** asOf is the app's local today, since the server may be in another time zone. */
  balance: (ledgerId: string, asOf: string) => request<Balance>("GET", `/ledgers/${enc(ledgerId)}/balance?date=${enc(asOf)}`),

  /** Compares the real balance with the ledger on date, the app's local today; owner only (rule L9). */
  reconcile: (ledgerId: string, input: ReconcileInput, date: string) =>
    request<ReconcileResult>("POST", `/ledgers/${enc(ledgerId)}/reconciliations?date=${enc(date)}`, input),

  /** Pots that save a rate (target date or fixed rate), with this period's rate; date is the app's local today. */
  savingsGoals: (ledgerId: string, date: string) =>
    request<SavingsGoal[]>("GET", `/ledgers/${enc(ledgerId)}/savings-goals?date=${enc(date)}`),

  /** What is safe to spend until the end of the payday period; date is the app's local today. */
  safeToSpend: (ledgerId: string, date: string) =>
    request<SafeToSpend>("GET", `/ledgers/${enc(ledgerId)}/safe-to-spend?date=${enc(date)}`),

  /**
   * The budget of the main pot for one month, by default the current one.
   * date is the app's local today and decides which month is current.
   */
  budget: (ledgerId: string, date: string, month?: string) =>
    request<Budget>("GET", `/ledgers/${enc(ledgerId)}/budget?date=${enc(date)}${month ? `&month=${enc(month)}` : ""}`),

  /** What the ledger spent in one payday period, by purpose; date is the app's local today (rule L10). */
  purposeReport: (ledgerId: string, date: string, month?: string) =>
    request<PurposeReport>(
      "GET",
      `/ledgers/${enc(ledgerId)}/purpose-report?date=${enc(date)}${month ? `&month=${enc(month)}` : ""}`,
    ),

  /** The open review of the signed-in user, if any; date is the app's local today. */
  weeklyReview: (ledgerId: string, date: string) =>
    request<WeeklyReview>("GET", `/ledgers/${enc(ledgerId)}/weekly-review?date=${enc(date)}`),

  completeWeeklyReview: (ledgerId: string, date: string) =>
    request<void>("POST", `/ledgers/${enc(ledgerId)}/weekly-review?date=${enc(date)}`),
};

export const pots = {
  /** The default pot comes first. Archived pots are included. */
  list: (ledgerId: string) => request<Pot[]>("GET", `/ledgers/${enc(ledgerId)}/pots`),

  /** date is the app's local today: a round-up chosen for the new pot starts with it (rule T10). */
  create: (ledgerId: string, pot: NewPot, date: string) =>
    request<{ id: string }>("POST", `/ledgers/${enc(ledgerId)}/pots?date=${enc(date)}`, pot),

  /**
   * Only the fields sent are changed. date is the app's local today: a
   * round-up switched on starts with it (rule T10).
   */
  update: (ledgerId: string, potId: string, change: Partial<PotChange>, date: string) =>
    request<void>("PATCH", `/ledgers/${enc(ledgerId)}/pots/${enc(potId)}?date=${enc(date)}`, change),

  /** Monthly pots need a scope (rule P5); one-time pots take none. */
  setPlanned: (ledgerId: string, potId: string, categoryId: string, amountCents: number, date: string, scope?: PlanScope) =>
    request<void>("PUT", `${planLinePath(ledgerId, potId, categoryId)}?date=${enc(date)}`, {
      amount_cents: amountCents,
      scope,
    }),

  removePlanned: (ledgerId: string, potId: string, categoryId: string, date: string, scope?: PlanScope) =>
    request<void>(
      "DELETE",
      `${planLinePath(ledgerId, potId, categoryId)}?date=${enc(date)}${scope ? `&scope=${enc(scope)}` : ""}`,
    ),
};

function planLinePath(ledgerId: string, potId: string, categoryId: string): string {
  return `/ledgers/${enc(ledgerId)}/pots/${enc(potId)}/lines/${enc(categoryId)}`;
}

// date is the app's local today: the server may run in another time zone.
export const recurring = {
  /** Archived payments are included. */
  list: (ledgerId: string, date: string) => request<RecurringPayment[]>("GET", `${recurringPath(ledgerId)}?date=${enc(date)}`),

  /** Every member may create one (rule R8). Earlier due dates never become open (rule R5). */
  create: (ledgerId: string, payment: RecurringPaymentInput, date: string) =>
    request<{ id: string }>("POST", `${recurringPath(ledgerId)}?date=${enc(date)}`, payment),

  /** Owner only (rule R8). */
  update: (ledgerId: string, paymentId: string, change: RecurringPaymentChange, date: string) =>
    request<void>("PATCH", `${recurringPath(ledgerId)}/${enc(paymentId)}?date=${enc(date)}`, change),

  /** Open occurrences up to the end of the current payday period, oldest first. */
  due: (ledgerId: string, date: string) => request<Occurrence[]>("GET", `${recurringPath(ledgerId)}/due?date=${enc(date)}`),

  /** The rates of the current payday period for the active reserves, by due date. */
  reserveRates: (ledgerId: string, date: string) =>
    request<ReserveRate[]>("GET", `${recurringPath(ledgerId)}/reserves?date=${enc(date)}`),

  /** Every member may skip an occurrence and undo it (rule R7). */
  skip: (ledgerId: string, paymentId: string, dueOn: string) =>
    request<void>("PUT", `${recurringPath(ledgerId)}/${enc(paymentId)}/skips/${enc(dueOn)}`),

  undoSkip: (ledgerId: string, paymentId: string, dueOn: string) =>
    request<void>("DELETE", `${recurringPath(ledgerId)}/${enc(paymentId)}/skips/${enc(dueOn)}`),
};

function recurringPath(ledgerId: string): string {
  return `/ledgers/${enc(ledgerId)}/recurring-payments`;
}

export const transfers = {
  create: (transfer: NewLedgerTransfer) => request<{ out_id: string; in_id: string }>("POST", "/transfers", transfer),
};

// Personal tasks ("quests"). date is the app's local today: it decides what
// counts as being on Today (rules Q13, Q14).
export const tasks = {
  /** Open tasks first (newest first), then done ones (finished last first); status narrows it down. */
  list: (limit: number, offset: number, status?: "open" | "done") =>
    request<Task[]>("GET", `/me/tasks?limit=${limit}&offset=${offset}${status ? `&status=${status}` : ""}`),

  get: (taskId: string) => request<Task>("GET", `/me/tasks/${enc(taskId)}`),

  /** Only the title is required; the task lands in the backlog. */
  create: (task: NewTask) => request<{ id: string }>("POST", "/me/tasks", task),

  update: (taskId: string, change: TaskChange, date: string) =>
    request<void>("PATCH", `/me/tasks/${enc(taskId)}?date=${enc(date)}`, change),

  /** Moves the task to the recycle bin for 30 days. */
  remove: (taskId: string) => request<void>("DELETE", `/me/tasks/${enc(taskId)}`),

  /** coins: what the quest paid now, 0 if it had paid before (rule G4). */
  complete: (taskId: string) => request<Completion>("POST", `/me/tasks/${enc(taskId)}/complete`),

  /** Spendable balance, XP ever earned and the level (rules G5, G6). */
  coins: () => request<Coins>("GET", "/me/coins"),

  reopen: (taskId: string, date: string) => request<void>("POST", `/me/tasks/${enc(taskId)}/reopen?date=${enc(date)}`),

  /** Archived categories are included. */
  categories: () => request<TaskCategory[]>("GET", "/me/task-categories"),

  /** Steps of a quest, in their order (rules Q17–Q20). */
  subtasks: {
    list: (taskId: string) => request<Subtask[]>("GET", `/me/tasks/${enc(taskId)}/subtasks`),

    /** Appended at the end; points only on wardens (rule Q18). */
    create: (taskId: string, title: string, points = 0) =>
      request<{ id: string }>("POST", `/me/tasks/${enc(taskId)}/subtasks`, { title, points }),

    /** 0 removes the size. */
    update: (taskId: string, subtaskId: string, change: Partial<{ title: string; points: number }>) =>
      request<void>("PATCH", `/me/tasks/${enc(taskId)}/subtasks/${enc(subtaskId)}`, change),

    /** For good, without a recycle bin. */
    remove: (taskId: string, subtaskId: string) =>
      request<void>("DELETE", `/me/tasks/${enc(taskId)}/subtasks/${enc(subtaskId)}`),

    /** Every subtask of the quest exactly once, in the new order. */
    reorder: (taskId: string, ids: string[]) =>
      request<void>("PUT", `/me/tasks/${enc(taskId)}/subtasks/order`, { ids }),

    /** task_done: this was the last open one, so the quest is done too; coins: what both paid now. */
    complete: (taskId: string, subtaskId: string) =>
      request<Paid & { task_done: boolean }>("POST", `/me/tasks/${enc(taskId)}/subtasks/${enc(subtaskId)}/complete`),

    /** Reopens a done quest too, within the limit of Today (rule Q13). */
    reopen: (taskId: string, subtaskId: string, date: string) =>
      request<void>("POST", `/me/tasks/${enc(taskId)}/subtasks/${enc(subtaskId)}/reopen?date=${enc(date)}`),
  },

  /** Active and archived routines (rule Q23). */
  routines: {
    list: () => request<Routine[]>("GET", "/me/routines"),

    get: (routineId: string) => request<Routine>("GET", `/me/routines/${enc(routineId)}`),

    /** Starts on `date`, the app's today (rule Q24). */
    create: (routine: RoutineInput, date: string) =>
      request<{ id: string }>("POST", `/me/routines?date=${enc(date)}`, routine),

    /** Archiving moves its open quests of this week to the recycle bin (rule Q27). */
    update: (routineId: string, change: Partial<RoutineInput & { archived: boolean }>, date: string) =>
      request<void>("PATCH", `/me/routines/${enc(routineId)}?date=${enc(date)}`, change),
  },

  /** The quests on Today, and an offer to pick up open quests of an earlier day (rules Q14, Q15). */
  today: (date: string) => request<TodayView>("GET", `/me/today?date=${enc(date)}`),

  /** 409 when it would be a 4th open main quest (rule Q13). */
  putOnToday: (taskId: string, date: string) => request<void>("PUT", `/me/today/${enc(taskId)}?date=${enc(date)}`),

  /** Marks the week of `date` as a rest week, which pauses the streak (rule Q29), or takes it off. */
  setResting: (resting: boolean, date: string) =>
    request<void>("PUT", `/me/rest-week?date=${enc(date)}`, { resting }),

  /** The weekly rest of date with its campfire report (rule Q31). */
  weeklyRest: (date: string) => request<WeeklyRest>("GET", `/me/weekly-rest?date=${enc(date)}`),

  /** Completes the open weekly rest with up to 3 intentions; pays 2 coins (rules Q32, Q33). */
  completeWeeklyRest: (date: string, path: string[]) =>
    request<Paid>("POST", `/me/weekly-rest?date=${enc(date)}`, { path }),

  /** Back to the backlog. */
  takeOffToday: (taskId: string) => request<void>("DELETE", `/me/today/${enc(taskId)}`),

  /**
   * Answers the offer of day `from`: the picked quests go on Today, every
   * other open quest of earlier days back to the backlog. All or nothing.
   */
  answerCarryOver: (from: string, taskIds: string[], date: string) =>
    request<void>("POST", `/me/today/carry-over?date=${enc(date)}`, { from, task_ids: taskIds }),
};

/** The teahouse: personal rewards bought with coins (rules G8–G11). */
export const teahouse = {
  rewards: () => request<Reward[]>("GET", "/me/rewards"),
  create: (reward: RewardInput) => request<{ id: string }>("POST", "/me/rewards", reward),
  update: (rewardId: string, change: Partial<RewardInput>) =>
    request<void>("PATCH", `/me/rewards/${enc(rewardId)}`, change),
  remove: (rewardId: string) => request<void>("DELETE", `/me/rewards/${enc(rewardId)}`),
  /** Spends the price; 409 without enough coins. Answers the redemption and the balance left. */
  redeem: (rewardId: string, date: string) =>
    request<{ id: string; balance: number }>("POST", `/me/rewards/${enc(rewardId)}/redeem?date=${enc(date)}`),
  /** The latest 10 redemptions, newest first. */
  history: (date: string) => request<Redemption[]>("GET", `/me/redemptions?date=${enc(date)}`),
  /** Gives the coins back; only on the day of the redemption. */
  undo: (redemptionId: string, date: string) =>
    request<void>("DELETE", `/me/redemptions/${enc(redemptionId)}?date=${enc(date)}`),
};

/**
 * Shopping lists and their items. Without a household ID they are the user's
 * own; with one, the household's, shared by all members (rules S1, S2).
 */
export const shopping = {
  /** Active lists first, the default on top; the default list is created on first read. */
  lists: (householdId?: string) => request<ShoppingList[]>("GET", shoppingPath(householdId)),
  createList: (householdId: string | undefined, name: string) =>
    request<{ id: string }>("POST", shoppingPath(householdId), { name }),
  updateList: (householdId: string | undefined, listId: string, change: ShoppingListChange) =>
    request<void>("PATCH", `${shoppingPath(householdId)}/${enc(listId)}`, change),

  /** In the order they were added. */
  items: (householdId: string | undefined, listId: string) =>
    request<ShoppingItem[]>("GET", `${shoppingPath(householdId)}/${enc(listId)}/items`),
  addItem: (householdId: string | undefined, listId: string, item: ShoppingItemInput) =>
    request<{ id: string }>("POST", `${shoppingPath(householdId)}/${enc(listId)}/items`, item),
  updateItem: (householdId: string | undefined, listId: string, itemId: string, change: ShoppingItemInput) =>
    request<void>("PATCH", `${shoppingPath(householdId)}/${enc(listId)}/items/${enc(itemId)}`, change),
  removeItem: (householdId: string | undefined, listId: string, itemId: string) =>
    request<void>("DELETE", `${shoppingPath(householdId)}/${enc(listId)}/items/${enc(itemId)}`),
  /** `in_cart` only while shopping the item's list (S11); `open` and `unavailable` any time. */
  setItemState: (householdId: string | undefined, listId: string, itemId: string, state: ShoppingItem["state"]) =>
    request<void>("PATCH", `${shoppingPath(householdId)}/${enc(listId)}/items/${enc(itemId)}`, { state }),

  /** `merged` when the list already held the article (S9). */
  addArticle: (householdId: string | undefined, listId: string, item: ShoppingItemInput & { article_id: string }) =>
    request<{ id: string; merged: boolean }>("POST", `${shoppingPath(householdId)}/${enc(listId)}/items`, item),

  /** The scope's catalog, archived articles and products included. */
  articles: (householdId?: string) => request<Article[]>("GET", catalogPath(householdId, "articles")),
  /** A used name answers 409 with the existing `article_id` (C1). */
  createArticle: (householdId: string | undefined, article: ArticleInput) =>
    request<{ id: string; product_id?: string }>("POST", catalogPath(householdId, "articles"), article),
  updateArticle: (householdId: string | undefined, articleId: string, change: ArticleChange) =>
    request<void>("PATCH", catalogPath(householdId, `articles/${enc(articleId)}`), change),
  /** Deletes the article, or archives it while lists use it (C11). */
  removeArticle: (householdId: string | undefined, articleId: string) =>
    request<{ archived: boolean }>("DELETE", catalogPath(householdId, `articles/${enc(articleId)}`)),
  /** Copies into the user's catalog, or into `toHouseholdId`'s (C12); an article of that name is used instead. */
  copyArticle: (householdId: string | undefined, articleId: string, toHouseholdId?: string) =>
    request<{ id: string; created: boolean }>("POST", catalogPath(householdId, `articles/${enc(articleId)}/copy`), {
      household_id: toHouseholdId,
    }),
  createProduct: (householdId: string | undefined, articleId: string, product: ProductInput) =>
    request<{ id: string }>("POST", catalogPath(householdId, `articles/${enc(articleId)}/products`), product),
  updateProduct: (householdId: string | undefined, articleId: string, productId: string, change: ProductChange) =>
    request<void>("PATCH", catalogPath(householdId, `articles/${enc(articleId)}/products/${enc(productId)}`), change),
  removeProduct: (householdId: string | undefined, articleId: string, productId: string) =>
    request<{ archived: boolean }>(
      "DELETE",
      catalogPath(householdId, `articles/${enc(articleId)}/products/${enc(productId)}`),
    ),
  /** Oldest first (C9). */
  prices: (householdId: string | undefined, articleId: string, productId: string) =>
    request<PriceChange[]>(
      "GET",
      catalogPath(householdId, `articles/${enc(articleId)}/products/${enc(productId)}/prices`),
    ),

  shops: (householdId?: string) => request<Shop[]>("GET", catalogPath(householdId, "shops")),
  createShop: (householdId: string | undefined, name: string) =>
    request<{ id: string }>("POST", catalogPath(householdId, "shops"), { name }),
  updateShop: (householdId: string | undefined, shopId: string, change: { name?: string; archived?: false }) =>
    request<void>("PATCH", catalogPath(householdId, `shops/${enc(shopId)}`), change),
  /** Deletes the shop, or archives it while products or lists name it (C11). */
  removeShop: (householdId: string | undefined, shopId: string) =>
    request<{ archived: boolean }>("DELETE", catalogPath(householdId, `shops/${enc(shopId)}`)),

  /** Out first, then low, then stocked (I1). */
  pantry: (householdId?: string) => request<PantryItem[]>("GET", catalogPath(householdId, "pantry")),
  addToPantry: (householdId: string | undefined, articleId: string) =>
    request<void>("PUT", catalogPath(householdId, `pantry/${enc(articleId)}`)),
  /** `out` puts the article on a list, `stocked`/`low` take that request back (I3). */
  setPantryState: (householdId: string | undefined, articleId: string, state: PantryItem["state"]) =>
    request<void>("PATCH", catalogPath(householdId, `pantry/${enc(articleId)}`), { state }),
  removeFromPantry: (householdId: string | undefined, articleId: string) =>
    request<void>("DELETE", catalogPath(householdId, `pantry/${enc(articleId)}`)),

  /** The open trip; 404 without one. */
  /** Active recipes first, by name, without ingredients and steps. */
  recipes: (householdId?: string) => request<Recipe[]>("GET", catalogPath(householdId, "recipes")),
  /** With ingredients, steps and the price for `servings` (default the recipe's own, M5). */
  recipe: (householdId: string | undefined, recipeId: string, servings?: number) =>
    request<Recipe>(
      "GET",
      catalogPath(householdId, `recipes/${enc(recipeId)}${servings ? `?servings=${servings}` : ""}`),
    ),
  createRecipe: (householdId: string | undefined, recipe: RecipeInput) =>
    request<{ id: string }>("POST", catalogPath(householdId, "recipes"), recipe),
  /** Ingredients and steps, when given, replace the old ones (M1). */
  updateRecipe: (householdId: string | undefined, recipeId: string, change: Partial<RecipeInput>) =>
    request<void>("PATCH", catalogPath(householdId, `recipes/${enc(recipeId)}`), change),
  /** For good; only the author or the household owner (M1, M8). */
  removeRecipe: (householdId: string | undefined, recipeId: string) =>
    request<void>("DELETE", catalogPath(householdId, `recipes/${enc(recipeId)}`)),
  addRecipeToList: (householdId: string | undefined, listId: string, recipeId: string, servings: number) =>
    request<RecipeOnList>("POST", `${shoppingPath(householdId)}/${enc(listId)}/recipes`, {
      recipe_id: recipeId,
      servings,
    }),
  removeRecipeFromList: (householdId: string | undefined, listId: string, recipeId: string) =>
    request<void>("DELETE", `${shoppingPath(householdId)}/${enc(listId)}/recipes/${enc(recipeId)}`),
  recipeSuggestions: (householdId: string | undefined, listId: string) =>
    request<RecipeSuggestion[]>("GET", `${shoppingPath(householdId)}/${enc(listId)}/recipe-suggestions`),

  trip: () => request<ShoppingTrip>("GET", "/me/shopping-trip"),
  startTrip: (listIds: string[]) => request<{ id: string }>("POST", "/me/shopping-trip", { list_ids: listIds }),
  /** Puts the user's cart back on the lists and books nothing (B3). */
  cancelTrip: () => request<void>("DELETE", "/me/shopping-trip"),
  /** The user's cart with the checkout defaults (B4). */
  cart: () => request<CartItem[]>("GET", "/me/shopping-trip/cart"),
  /** Books the checkout and ends the trip (B9-B12). */
  finishTrip: (date: string, input: FinishTripInput) =>
    request<{ transaction_ids: string[] }>("POST", `/me/shopping-trip/finish?date=${enc(date)}`, input),
};

function shoppingPath(householdId?: string) {
  return catalogPath(householdId, "shopping-lists");
}

/** A path inside a shopping scope: the household's, or the user's own. */
function catalogPath(householdId: string | undefined, rest: string) {
  return `${householdId ? `/households/${enc(householdId)}` : "/me"}/${rest}`;
}

// IDs come from the API, but encoding keeps a malformed one from changing the path.
const enc = encodeURIComponent;
