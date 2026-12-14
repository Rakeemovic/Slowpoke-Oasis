// Shapes of the JSON the API sends and receives. Field names match the backend.

export type Role = "owner" | "member";

/** The signed-in user (GET /me). The email address is never sent. */
export interface Me {
  user_id: string;
  username: string;
  display_name: string;
  /** Created at registration; null only for accounts older than that rule. */
  personal_ledger_id: string | null;
  /** The day of the weekly review, 1 = Monday to 7 = Sunday (rule W1). */
  review_weekday: number;
}

export interface Household {
  id: string;
  name: string;
  role: Role;
  ledger_id: string;
}

/** A household member. Other members only ever see the username, never the email. */
export interface Member {
  user_id: string;
  username: string;
  role: Role;
  /** Whether the member may confirm household quests; the owner can take it away (rule H6). */
  can_confirm: boolean;
}

/** What kind of spending an expense category stands for (rule K5). Income categories have none. */
export type Purpose = "need" | "want" | "saving";

export interface Category {
  id: string;
  name: string;
  is_income: boolean;
  /** Archived categories accept no new bookings (rule K8). */
  archived: boolean;
  purpose: Purpose | null;
  /** "Other" or "Other income": takes over the bookings of deleted categories and cannot be deleted (rule K6). */
  is_fallback: boolean;
  /** Bookings that are not deleted. */
  transaction_count: number;
}

export interface NewCategory {
  name: string;
  is_income: boolean;
  /** Only for expense categories; empty for none. */
  purpose?: Purpose | "";
}

/** Owner only. Fields left out stay unchanged; an empty purpose removes it. */
export interface CategoryChange {
  name?: string;
  purpose?: Purpose | "";
  archived?: boolean;
}

/** "correction" aligns the ledger with the bank after a reconciliation (rule L9); it can only be deleted. */
export type TransactionType = "expense" | "income" | "transfer" | "transfer_out" | "transfer_in" | "correction";

export interface Transaction {
  id: string;
  ledger_id: string;
  user_id: string;
  /** Who booked it; null for a member who has left or deleted their account (rule X18). */
  username: string | null;
  type: TransactionType;
  category_id?: string;
  pot_id: string;
  counterpart_pot_id?: string;
  /** Signed: income is positive, expenses are negative. */
  amount_cents: number;
  /** Date as YYYY-MM-DD. */
  booked_on: string;
  note?: string;
  /** An unplanned expense, marked by its author (rule X20). */
  is_spontaneous: boolean;
  /** The occurrence of a recurring payment this expense pays (rule R6). */
  recurring_payment_id?: string;
  recurring_due_on?: string;
  /** Set on the transfer that rounds up this expense (rule X21); it only changes together with the expense. */
  round_up_of?: string;
  /** On an expense: the amount of its round-up, which is deleted with it (rule X21). */
  round_up_cents?: number;
  /** Only for transfers between ledgers (rule X17). */
  counterpart?: Counterpart;
  /** What the signed-in user may do with it (rule X19). The server checks again. */
  can_edit: boolean;
  can_delete: boolean;
}

/** A soft-deleted transaction. It has no can_* flags: the server checks the right when restoring. */
/** A booking found by the search across all ledgers (rule X23), with the name of its ledger. */
export interface SearchResult extends Transaction {
  ledger_name: string;
}

export interface DeletedTransaction extends Omit<Transaction, "can_edit" | "can_delete"> {
  deleted_at: string;
  /** Who deleted it; null for a member who has left or deleted their account (rule X18). */
  deleted_by_username: string | null;
}

/**
 * The other ledger of a transfer. ledger_id and name are missing when the user
 * cannot open that ledger, e.g. another member's personal ledger.
 */
export interface Counterpart {
  kind: "personal" | "household";
  ledger_id?: string;
  name?: string;
}

/** A new income or expense. Without pot_id it goes into the default pot. */
export interface NewTransaction {
  type: "expense" | "income";
  category_id: string;
  pot_id?: string;
  /** Always positive; the type decides the direction. */
  amount_cents: number;
  booked_on: string;
  note?: string;
  /** Only for expenses (rule X20). */
  is_spontaneous?: boolean;
  /** Books one occurrence of a recurring payment; both or neither (rule R6). */
  recurring_payment_id?: string;
  recurring_due_on?: string;
  /**
   * For an expense from a reserve: moves what the reserve lacks from the
   * default pot first, in the same step (rule R13).
   */
  top_up?: boolean;
}

/**
 * The fields of an income or expense that can be changed. Every field is sent,
 * so an empty note removes the old one.
 */
export interface TransactionChange {
  type: "expense" | "income";
  category_id: string;
  pot_id: string;
  /** Always positive; the type decides the direction. */
  amount_cents: number;
  booked_on: string;
  note: string;
  /**
   * Only the author may send it (rule X20); left out, the mark stays. The
   * form leaves it out for bookings of others, so an owner can still edit them.
   */
  is_spontaneous?: boolean;
  /**
   * Which bookings of the same recurring payment get the new category too
   * (rule R9). Left out, only this booking changes.
   */
  category_scope?: CategoryScope;
}

/** "this_and_later" and "all" also change the recurring payment; owner only. */
export type CategoryScope = "this" | "this_and_earlier" | "this_and_later" | "all";

/** Balance of a ledger on one day (rule L7). Planned transactions after as_of do not count. */
export interface Balance {
  as_of: string;
  /** The default pot: money that is not set aside in another pot. */
  available_cents: number;
  /** All pots together. */
  total_cents: number;
  /** Name of the default pot, usually "Main". */
  default_pot_name: string;
  default_pot_id: string;
  /** The last reconciliation of the bank account, or null. */
  reconciled: Reconciliation | null;
  /** All pots minus the unbooked payments: what the bank account most likely shows. */
  estimated_cents: number;
  /** Recurring payments due or overdue on as_of that are neither booked nor skipped. */
  unbooked_count: number;
  unbooked_cents: number;
  /** Pots that are real sub-accounts at the bank (rule T9); their money is not in estimated_cents. */
  separate_accounts: { pot_id: string; name: string; balance_cents: number; reconciled: Reconciliation | null }[];
  separate_cents: number;
}

/** The last time the user compared an account with the bank (rule L9). */
export interface Reconciliation {
  reconciled_on: string;
  actual_cents: number;
}

/** Compares the real balance of the bank account (no pot_id) or of a separate account. */
export interface ReconcileInput {
  actual_cents: number;
  pot_id?: string;
  /** Books the difference as a correction. */
  correct: boolean;
}

export interface ReconcileResult {
  pot_id: string;
  expected_cents: number;
  actual_cents: number;
  difference_cents: number;
  correction_id?: string;
}

/** A transfer between two ledgers. Without pot IDs, both sides use the default pot. */
export interface NewLedgerTransfer {
  from_ledger_id: string;
  to_ledger_id: string;
  /** Always positive. */
  amount_cents: number;
  booked_on: string;
  note?: string;
}

export interface Pot {
  id: string;
  name: string;
  /** The default pot is "monthly"; pots created in the app are "one_time". */
  kind: "monthly" | "one_time";
  is_default: boolean;
  archived: boolean;
  /** Savings goal in cents; left out when the pot has none. */
  target_cents?: number;
  /** Goal date as YYYY-MM-DD; only present together with target_cents. */
  target_date?: string;
  /** Fixed amount the pot saves per payday period (rule T6); never together with target_date. */
  monthly_rate_cents?: number;
  /** A real sub-account at the bank (rule T9): its money is not part of the estimated account balance. */
  is_separate_account: boolean;
  /** 0 = off, else 1, 2, 3 or 5: the pot collects the round-ups of the main pot's expenses (rule T10). */
  round_up_multiplier: number;
  /** The first day that is rounded up, as YYYY-MM-DD; only while the pot collects. */
  round_up_from?: string;
  /** Calculated by the server from all bookings, never stored. */
  balance_cents: number;
  /** The recurring payment this pot is the reserve of (rule R10), or null. */
  reserve_for: string | null;
}

/**
 * Which months a change to the plan of a monthly pot affects (rule P5):
 * only the current month, or also the template for the months to come.
 */
export type PlanScope = "this_month" | "from_now_on";

/**
 * Where the planned amounts of a summary come from: "pot" (one-time pot),
 * "month" (stored plan of the month), "preview" (future month, from the
 * template) or "none" (past month without a plan).
 */
export type PlanSource = "pot" | "month" | "preview" | "none";

/** Plan versus actual of one category. Only categories with a plan or a booking appear. */
export interface PlanLine {
  category_id: string;
  name: string;
  is_income: boolean;
  /** 0 when the category is not planned. */
  planned_cents: number;
  /** Spent (expenses) or received (income), always positive. */
  actual_cents: number;
  /** What is left of the plan: planned − spent for expenses, received − planned for income. */
  difference_cents: number;
}

/**
 * What the main pot can spend freely until the end of the payday period
 * (rule L8): main_pot_cents minus the three deductions.
 */
export interface SafeToSpend {
  as_of: string;
  /** First and last day of the current payday period, and its length in days. */
  period_start: string;
  period_end: string;
  period_days: number;
  /** Days from as_of to period_end, both included. */
  days_left: number;
  main_pot_cents: number;
  /** Open monthly payments of the main pot up to period_end, overdue ones included. */
  recurring_cents: number;
  recurring_count: number;
  /** What the reserves still need to receive this period. */
  reserve_rates_cents: number;
  /** What the savings goals still need to receive this period. */
  savings_cents: number;
  /** Rest of the budget of planned expense categories. */
  budget_left_cents: number;
  /** Negative when the period is over-planned. */
  amount_cents: number;
  /** Rounded down; 0 when nothing is left. */
  per_day_cents: number;
}

/** A monthly recurring payment of the main pot, below its category (rule P9). */
export interface BudgetRecurringLine {
  payment_id: string;
  name: string;
  due_on: string;
  /** 0 when the occurrence is skipped or the booking belongs to another payment. */
  planned_cents: number;
  actual_cents: number;
  difference_cents: number;
  skipped: boolean;
}

/** The rate a reserve saves in this month (rule P10). */
export interface BudgetReserveLine {
  payment_id: string;
  name: string;
  pot_id: string;
  /** The due date the rate saves for; missing in past months. */
  due_on?: string;
  /** null in past months, whose rates were never stored. */
  planned_cents: number | null;
  /** Net transfers into the reserve in this month. */
  actual_cents: number;
  preview: boolean;
}

export interface BudgetCategory extends PlanLine {
  recurring: BudgetRecurringLine[];
  reserves: BudgetReserveLine[];
}

/** The rate of a savings goal in a month of the budget (rule P11). */
export interface BudgetSavingsLine {
  pot_id: string;
  name: string;
  /** null in past months, whose rates were never stored. */
  planned_cents: number | null;
  /** Net transfers into the pot in this month. */
  actual_cents: number;
  preview: boolean;
}

/** An occurrence paid from its reserve, so it does not weigh on the month. */
export interface ReserveDue {
  payment_id: string;
  name: string;
  category_id: string;
  pot_id: string;
  due_on: string;
  amount_cents: number;
  /** What the reserve holds today; the full amount once booked. */
  covered_cents: number;
  booked: boolean;
}

/** The budget of the main pot for one month. */
export interface Budget {
  pot_id: string;
  month: string;
  current_month: string;
  plan_source: PlanSource;
  from: string;
  to: string;
  categories: BudgetCategory[];
  reserve_dues: ReserveDue[];
  savings: BudgetSavingsLine[];
}

/** What a new pot needs. A target of 0 or a missing one means no goal. */
export interface NewPot {
  name: string;
  target_cents?: number;
  target_date?: string;
  monthly_rate_cents?: number;
  is_separate_account?: boolean;
  /** 1, 2, 3 or 5 makes the new pot collect round-ups from today on (rule T10). */
  round_up_multiplier?: number;
}

/**
 * Only the fields sent are changed. Sending target_cents: 0 removes the goal
 * and its date, monthly_rate_cents: 0 the fixed rate.
 */
export interface PotChange {
  name: string;
  target_cents: number;
  target_date: string;
  monthly_rate_cents: number;
  is_separate_account: boolean;
  /** 0 switches the round-up off; switching it on moves it from the pot that collected before (rule T10). */
  round_up_multiplier: number;
  archived: boolean;
}

/** What a pot with a savings goal should receive in the current period (rule T8). */
export interface SavingsGoal {
  pot_id: string;
  name: string;
  target_cents: number;
  target_date?: string;
  monthly_rate_cents: number;
  balance_cents: number;
  /** Payday periods until the target date, the current one included; 0 for a fixed rate. */
  periods: number;
  /** Moved into the pot in this period. */
  saved_cents: number;
  rate_cents: number;
  /** The part of the rate not saved yet. */
  open_cents: number;
  reached: boolean;
  /** The target date lies in the past: the rest is due now. */
  date_passed: boolean;
}

/** Money moved from one pot to another pot of the same ledger. */
export interface NewPotTransfer {
  type: "transfer";
  /** The pot the money leaves. */
  pot_id: string;
  /** The pot the money arrives in. */
  counterpart_pot_id: string;
  /** Always positive. */
  amount_cents: number;
  booked_on: string;
  note?: string;
}

/** How often a recurring payment is due, in months (rule R3). */
export type IntervalMonths = 1 | 3 | 6 | 12;

/** A reminder of a fixed expense; it is never booked automatically. */
export interface RecurringPayment {
  id: string;
  name: string;
  /** Always positive. */
  amount_cents: number;
  category_id: string;
  pot_id: string;
  interval_months: IntervalMonths;
  /** 1–31; a month without that day uses its last day. */
  due_day: number;
  /** YYYY-MM */
  first_month: string;
  /** YYYY-MM, or null for no end. */
  last_month: string | null;
  archived: boolean;
  /** The next due date from today on, booked or not; null when it has ended. */
  next_due_on: string | null;
  /**
   * The reserve pot of a payment due every few months (rule R10). It stays
   * linked when the payment is archived or becomes monthly; null if none.
   */
  reserve_pot_id: string | null;
}

/** The fields of a recurring payment that the form edits. */
export interface RecurringPaymentInput {
  name: string;
  amount_cents: number;
  category_id: string;
  pot_id?: string;
  interval_months: IntervalMonths;
  due_day: number;
  first_month: string;
  /** Empty removes the end when editing. */
  last_month: string;
}

/** What the owner may change: the form fields and the archive flag. */
export type RecurringPaymentChange = Partial<RecurringPaymentInput> & { archived?: boolean };

/** One open due date of a recurring payment: neither booked nor skipped. */
export interface Occurrence {
  recurring_payment_id: string;
  name: string;
  amount_cents: number;
  category_id: string;
  pot_id: string;
  /** YYYY-MM-DD */
  due_on: string;
  status: "overdue" | "due" | "upcoming";
}

/** What a reserve should receive in the current payday period (rule R14). */
export interface ReserveRate {
  recurring_payment_id: string;
  name: string;
  /** The amount of the payment. */
  amount_cents: number;
  /** The reserve pot. */
  pot_id: string;
  /** The due date the reserve saves for, YYYY-MM-DD. */
  due_on: string;
  /** Payday periods until due_on, the current one included. */
  periods: number;
  balance_cents: number;
  rate_cents: number;
  /** Moved into the reserve in this period, as far as it is still there. */
  saved_cents: number;
  /** The part of the rate not saved yet; never below zero. */
  open_cents: number;
}

/** What a purpose line of the report stands for; "none" is expenses of categories without one (rule L10). */
export type PurposeKey = "need" | "want" | "saving" | "none";

export interface PurposeLine {
  purpose: PurposeKey;
  /** Always positive. For saving it includes transfer_cents. */
  cents: number;
  /** The part of cents booked as spontaneous (rule X20). */
  spontaneous_cents: number;
  /** For saving: the part that moved into savings pots, net of what came back. */
  transfer_cents: number;
  /** cents of the period before. */
  previous_cents: number;
  /** Share of the income of the period, whole percent; null when no income is booked. */
  share_percent: number | null;
}

/** What a ledger spent in one payday period, by purpose (rule L10). */
export interface PurposeReport {
  month: string;
  current_month: string;
  previous_month: string;
  from: string;
  to: string;
  income_cents: number;
  /** need, want, saving and none, in this order. */
  lines: PurposeLine[];
}

/**
 * The open weekly review of the signed-in user about one ledger (rule W2).
 * Only `due` is sent when none is open.
 */
export type WeeklyReview =
  | { due: false }
  | {
      due: true;
      covered_from: string;
      covered_until: string;
      previous_from: string;
      previous_until: string;
      /** Like a purpose report, but only the own bookings and without shares. */
      lines: PurposeLine[];
      /** The own expenses of the covered days in categories with the purpose want. */
      wants: Transaction[];
    };

/** A personal task ("quest"). Optional fields are left out when not set. */
export interface Task {
  id: string;
  title: string;
  note?: string;
  /** The size as points: 1, 2, 3, 5, 8 or 13 (XS to XXL). Left out when not set. */
  points?: number;
  category_id?: string;
  due_on?: string;
  is_courage: boolean;
  /** A big task (warden) whose subtasks carry sizes (rule Q16). */
  is_warden: boolean;
  /** A step under two minutes that Today shows first (rule Q21). */
  first_step?: string;
  /** Set once the first step is checked off (rule Q22). */
  first_step_done_at: string | null;
  subtask_count: number;
  subtasks_done: number;
  /** The first open subtask in order, which Today shows after the first step (rule Q22). */
  next_subtask?: { id: string; title: string };
  /** The day the task is on Today, as YYYY-MM-DD. */
  focus_date?: string;
  /** Set on the quest of a routine, with its day as YYYY-MM-DD (rule Q24). */
  routine_id?: string;
  routine_on?: string;
  /** Set on a household quest, with the member who added it (rule H1). */
  household_id?: string;
  created_by?: string;
  /** The member holding a household quest; null while it waits in the household backlog (rule H2). */
  assignee_id: string | null;
  /** Set once the holder reported a household quest done; it waits for another member (rule H5). */
  reported_at: string | null;
  /** null while the task is open. */
  done_at: string | null;
  created_at: string;
  updated_at: string;
}

export interface NewTask {
  title: string;
  note?: string;
  points?: number;
  category_id?: string;
  due_on?: string;
  is_courage?: boolean;
  is_warden?: boolean;
}

/** A quest that comes back on fixed weekdays (rules Q23–Q27). */
export interface Routine {
  id: string;
  title: string;
  points?: number;
  category_id?: string;
  is_courage: boolean;
  /** 1 Monday to 7 Sunday. */
  weekdays: number[];
  every_other_week: boolean;
  starts_on: string;
  archived: boolean;
}

export interface RoutineInput {
  title: string;
  /** 0 or "" removes the value when changing. */
  points: number;
  category_id: string;
  is_courage: boolean;
  weekdays: number[];
  every_other_week: boolean;
}

/** Fields left out stay unchanged; "" or 0 removes an optional value. */
export type TaskChange = Partial<{
  title: string;
  note: string;
  points: number;
  category_id: string;
  due_on: string;
  is_courage: boolean;
  is_warden: boolean;
  /** "" removes the first step; another text starts unchecked (rule Q21). */
  first_step: string;
  first_step_done: boolean;
}>;

/** What checking something off paid (rules G2, G4, G6). */
export interface Paid {
  /** 0 when it had paid before. */
  coins: number;
  /** Set only when these coins reached a new level (floor). */
  level_reached?: number;
  /** The part of coins that is the weekly streak bonus (rule Q30); left out without one. */
  streak_bonus?: number;
}

/** What checking off a quest paid; a household quest may instead wait for confirmation (rule H5). */
export interface Completion extends Paid {
  awaiting_confirmation: boolean;
}

/** The user's coins and level (rules G5, G6). */
export interface Coins {
  balance: number;
  xp: number;
  level: number;
  /** 1 to 5, see the lexicon terms layer1 to layer5. */
  layer: number;
  /** XP where the current level starts and the next one begins. */
  level_xp: number;
  next_level_xp: number;
  /** Points of each of the six attributes; never drop (rule G7). */
  attributes: Record<Attribute, number>;
}

/** The three courses of the teahouse; they only group the menu (rule G8). */
export type Course = "tea" | "meal" | "sweets";

/** A reward of the teahouse with its price in coins (rule G8). */
export interface Reward {
  id: string;
  name: string;
  course: Course;
  price: number;
}

export type RewardInput = Omit<Reward, "id">;

/** A redeemed reward; it can be undone on its own day (rule G11). */
export interface Redemption {
  id: string;
  name: string;
  price: number;
  redeemed_on: string;
  can_undo: boolean;
}

/** The six character attributes (decided in #61). */
export type Attribute = "strength" | "dexterity" | "constitution" | "intelligence" | "wisdom" | "charisma";

/** A step of a quest (rules Q17–Q20). */
export interface Subtask {
  id: string;
  title: string;
  /** 1, 2 or 3 (XS, S, M), only on wardens; left out without a size. */
  points?: number;
  position: number;
  /** null while open. */
  done_at: string | null;
  created_at: string;
  updated_at: string;
}

export interface TaskCategory {
  id: string;
  name: string;
  attribute?: string;
  archived: boolean;
  task_count: number;
}

/** The open quests of an earlier day, offered to be picked up again (rule Q15). */
export interface CarryOver {
  date: string;
  tasks: Task[];
}

/** The quests on Today (rule Q14): open ones first, then done ones. */
export interface TodayView {
  date: string;
  /** Main quests: every size but XS, also without a size. */
  main: Task[];
  /** Quick quests (XS). */
  quick: Task[];
  open_main: number;
  max_open_main: number;
  carry_over: CarryOver | null;
  /** Quests of routines this week up to today: open ones and today's (rule Q25). */
  routines: Task[];
  streak: Streak;
  /** Whether the weekly rest is open, and this week's path (rules Q31, Q33). */
  weekly_rest: { due: boolean; path: string[] };
}

/** The weekly rest of today with the campfire report of the 7 days before the rest day (rules Q31-Q33). */
export interface WeeklyRest {
  rest_on: string;
  from: string;
  until: string;
  due: boolean;
  /** Quests completed between from and until, oldest first. */
  quests: Task[];
  coins: number;
  streak_weeks: number;
  level: number;
  layer: number;
  path: string[];
}

/** Weeks with every routine quest done in a row; a rest week pauses it (rules Q28, Q29). */
export interface Streak {
  weeks: number;
  resting: boolean;
  week_done: boolean;
}

/** A shopping list of the user or of one of their households (rules S1–S6). */
export interface ShoppingList {
  id: string;
  name: string;
  is_default: boolean;
  archived: boolean;
  shop_id: string | null;
}

export interface ShoppingListChange {
  name?: string;
  archived?: boolean;
  /** Only true: the default moves to this list. */
  is_default?: true;
  /** Empty removes the shop (rule C10). */
  shop_id?: string;
}

/** An article kept at home (rules I1–I3); `out` puts it on a list of its scope. */
export interface PantryItem {
  article_id: string;
  article_name: string;
  state: "stocked" | "low" | "out";
  updated_by: string;
  updated_at: string;
}

/** The fixed shop aisles in walking order (rule C4). */
export type Aisle =
  | "produce"
  | "bakery"
  | "dairy"
  | "meat_fish"
  | "pantry_goods"
  | "snacks"
  | "drinks"
  | "frozen"
  | "drugstore"
  | "household"
  | "pets"
  | "other";

/** An item on a shopping list: free text (S7) or an article (S8–S10), with its state (S11). */
export interface ShoppingItem {
  id: string;
  /** Null for an article item. */
  free_text: string | null;
  article_id: string | null;
  article_name: string | null;
  article_dimension: Dimension | null;
  /** The article's aisle; the item's own `aisle` wins. */
  article_aisle: Aisle | null;
  /** Sum of the sources' amounts in the article's base unit (S10). */
  amount_needed: number | null;
  packages: number | null;
  product_id: string | null;
  sources: { kind: "manual" | "recipe" | "pantry"; amount: number | null; recipe_id: string | null; servings: number | null }[];
  quantity_note: string | null;
  aisle: Aisle | null;
  state: "open" | "in_cart" | "unavailable";
  in_cart_by: string | null;
  added_by: string;
  added_during_trip: boolean;
}

/**
 * An item to add or a change to one; an empty note or aisle removes it.
 * Text and note are for free text, the rest for article items (S8).
 */
export interface ShoppingItemInput {
  free_text?: string;
  quantity_note?: string;
  aisle?: Aisle | "";
  article_id?: string;
  /** In the article's base unit, or in `unit`; 0 removes it. */
  amount?: number;
  unit?: string;
  /** 0 removes them. */
  packages?: number;
  /** Empty removes it. */
  product_id?: string;
}

/** An article's base unit: grams, millilitres or pieces (rule C2). */
export type Dimension = "mass" | "volume" | "count";

/** An article of a scope's catalog with its products (rules C1–C8). */
export interface Article {
  id: string;
  name: string;
  dimension: Dimension;
  piece_grams: number | null;
  aisle: Aisle | null;
  category_id: string | null;
  archived: boolean;
  created_by: string;
  products: Product[];
}

/** A package of an article; a null name means the article's, a null price an unknown one. */
export interface Product {
  id: string;
  name: string | null;
  /** In the article's base unit. */
  package_amount: number;
  price_cents: number | null;
  shop_id: string | null;
  is_default: boolean;
  archived: boolean;
  created_by: string;
}

export interface ProductInput {
  name?: string;
  package_amount: number;
  price_cents?: number | null;
  shop_id?: string;
}

export interface ArticleInput {
  name: string;
  dimension: Dimension;
  piece_grams?: number;
  aisle?: Aisle | "";
  category_id?: string;
  product?: ProductInput;
}

/** Empty strings and 0 remove a value. */
export interface ArticleChange {
  name?: string;
  dimension?: Dimension;
  piece_grams?: number;
  aisle?: Aisle | "";
  category_id?: string;
  /** Only false: restores the article. */
  archived?: false;
}

/** `price_cents: null` makes the price unknown; empty name or shop removes it. */
export interface ProductChange {
  name?: string;
  package_amount?: number;
  price_cents?: number | null;
  shop_id?: string;
  /** Only true. */
  is_default?: true;
  /** Only false: restores the product. */
  archived?: false;
}

/** One change of a product's price, oldest first; null = became unknown (C9). */
export interface PriceChange {
  price_cents: number | null;
  changed_at: string;
  changed_by: string;
}

export interface Shop {
  id: string;
  name: string;
  archived: boolean;
  created_by: string;
}

/** An item in the user's cart before corrections (B4); category and estimate may be missing. */
export interface CartItem {
  item_id: string;
  list_id: string;
  ledger_id: string;
  name: string;
  /** Null for free text. */
  article_id: string | null;
  category_id: string | null;
  spontaneous: boolean;
  estimate_cents: number | null;
  /** All packages are of one product, so a price from now on is possible (B7). */
  one_product: boolean;
}

/** What finishing a trip books (B4-B12); omitted fields keep the defaults. */
export interface FinishTripInput {
  receipt_mode: "single" | "split";
  items: {
    item_id: string;
    paid_cents?: number;
    category_id?: string;
    spontaneous?: boolean;
    price_from_now_on?: boolean;
    add_to_catalog?: boolean;
  }[];
  receipts: { ledger_id?: string; total_cents: number; category_id?: string; spontaneous?: boolean }[];
  ledger_differences?: { ledger_id: string; cents: number }[];
  household_payments: { ledger_id: string; mode: "household_pot" | "personal" }[];
}

/** The user's open shopping trip (rule B1). */
export interface ShoppingTrip {
  id: string;
  started_at: string;
  /** Household lists first; household_id is null for a personal list. */
  lists: { id: string; name: string; household_id: string | null }[];
}

/** The units a recipe amount is typed in (rules O1, O2, M2). */
export type RecipeUnit = "g" | "kg" | "ml" | "l" | "tbsp" | "tsp" | "pc";

/** An ingredient: an article of the recipe's scope; amount 0 means "to taste" (M2). */
export interface RecipeIngredient {
  article_id: string;
  /** In the article's base unit. */
  amount: number;
  /** How the amount was typed, only for showing. */
  unit?: RecipeUnit;
  article_name: string;
  article_archived: boolean;
}

/** What a recipe costs (M5); only in the detail. */
export interface RecipePrice {
  servings: number;
  per_serving_cents: number;
  purchase_cents: number;
  /** An ingredient has no known price. */
  incomplete: boolean;
}

/** A recipe of a scope (M1–M3); the list carries no ingredients, steps or price. */
export interface Recipe {
  id: string;
  name: string;
  servings: number;
  note?: string;
  archived: boolean;
  created_by: string;
  ingredients?: RecipeIngredient[];
  steps?: string[];
  price?: RecipePrice;
}

/** A whole recipe as saved; the amount is in `unit`, or the base unit without one. */
export interface RecipeInput {
  name: string;
  servings: number;
  note?: string;
  ingredients: { article_id: string; amount: number; unit?: RecipeUnit }[];
  steps: string[];
}

/** What adding a recipe to a list did, by article ID (M4, I5). */
export interface RecipeOnList {
  added: string[];
  from_pantry: string[];
  to_taste: string[];
  archived: string[];
}

/** A recipe that uses up rests of a list (M6). */
export interface RecipeSuggestion {
  recipe_id: string;
  name: string;
  servings: number;
  article_ids: string[];
}
