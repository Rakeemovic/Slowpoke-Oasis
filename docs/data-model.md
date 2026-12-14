# Data Model

This document records the decisions behind the data model. The schema lives in the migrations under `backend/migrations/`, and the validation rules are in [validation-rules.md](validation-rules.md). API paths in these documents are relative to the API root `/api` (e.g. `GET /ledgers/{ledger}/balance` is `GET /api/ledgers/{ledger}/balance`).

## Principles

- **Transactions are private by default.** Shared expenses are tracked in a household ledger that all members can read.
- **Payday is a personal setting** on each ledger. The default is `1` (calendar month). Reports for a month cover the payday period that starts in that month.
- **Currency:** each ledger has one currency. The MVP only supports `EUR`. More currencies can be added later without conversion.
- **Amounts** are stored as integers in cents, never as floating-point numbers.
- **Deletion is a soft delete.** Deleted transactions stay for 30 days so household members can discuss them or restore them. After that they are removed permanently. Deleting an account removes all of its data immediately.

## Entities

### Users and households
- `user`: id, name, username, password_hash, recovery_hash, review_weekday, created_at. `review_weekday` is the day of the weekly review (rule W1). The username is unique, ignoring case. `recovery_hash` is the Argon2id hash of the recovery code (rule A4); it is empty for accounts created before migration `0011`. The placeholder user `former-member` has no username and no password and cannot log in. No email address is stored.
- `session`: token_hash, user_id, created_at, expires_at. A login is valid for 30 days. Only the SHA-256 hash of the token is stored.
- `rate_event`: kind, key, at. One failed login, failed recovery or registration attempt for the rate limits (A6, A11). `key` is the SHA-256 hash of the username or client network, so no readable name or address is stored. Events older than a day are removed by the cleanup job.
- `household`: id, name, created_at
- `household_member`: household_id, user_id (primary key: both fields), role (`owner` or `member`), joined_at, can_confirm (may confirm household quests, rule H6). The creator is the owner. A household has exactly one owner: the owner can hand the role to another member and becomes a regular member. When the owner leaves, the longest-standing member (earliest `joined_at`) becomes owner. When the last member leaves, the household and its ledger are deleted.

### Ledger
A container for categories, pots and transactions. It belongs to exactly one user (personal) or one household (shared). A household has exactly one ledger, so the household list can return it directly as `ledger_id`. Every account gets a personal ledger at registration; it is marked as primary and returned by `GET /me` (rule L6). Users may create more personal ledgers, which are not primary.

- `ledger`: id, name, user_id or household_id (exactly one is set), payday_day (default 1), currency (default `EUR`), is_primary (only for the personal ledger created at registration, at most one per user), created_at

### Categories
Categories belong to a ledger. The personal ledger has its own categories, and the household ledger has its own.

- `category`: id, ledger_id, name, is_income, archived, purpose (`need`, `want`, `saving` or NULL; expense categories only), is_fallback. Names are unique per ledger. The category list also contains archived categories, because older transactions still refer to them, and gives the number of transactions per category. New ledgers start with a set of default categories (rule K4). Deleting a category moves its transactions to the fallback category of the same kind (rules K2, K6).

### Pots
A pot groups planned amounts and collects transactions.

- `pot`: id, ledger_id, name, kind (`monthly` or `one_time`), is_default, target_cents (optional savings goal), target_date (optional), monthly_rate_cents (optional fixed rate per payday period, excludes target_date), is_separate_account (a real sub-account at the bank, rule T9), round_up_multiplier and round_up_from (the pot collects round-ups, rule T10), archived, reserve_for (the recurring payment this one-time pot is the reserve of, rule R10)
- Each ledger has **exactly one default pot** (`is_default = true`), called "Main" ("Monthly" before migration 0017). It holds the money of the account, is a monthly pot and can be renamed but never deleted.
- **One-time pots have no period.** They stay open until archived. Transactions are assigned to them explicitly through `pot_id`, regardless of the booking date. Example: a holiday pot can contain a flight booked in November 2027 and a balance payment from June 2028.
- The optional target date lets the frontend calculate the required monthly rate and show progress.
- A **reserve** is a one-time pot that saves for a recurring payment due every 3, 6 or 12 months (rules R10–R14). The payment books from it; the app suggests a rate each payday period and offers to top it up, because a reserve never goes below zero.

- `pot_line`: pot_id, ledger_id, category_id, amount_cents. Planned amount for a category within a pot. Primary key: pot_id and category_id. (`ledger_id` is included so the database can check that the pot and the category belong to the same ledger.) For the main pot it is the **template** that each new month's plan is copied from. Only the main pot has a budget (rule P7); lines of other pots are old data that is kept but no longer changed.
- `period_plan`: pot_id, ledger_id, category_id, month, amount_cents. The plan of the main pot for one month (older rows may belong to other monthly pots). `month` (`YYYY-MM`) is the month in which the payday period starts. Primary key: pot_id, category_id and month. Only monthly pots have rows here (rules P3, P4, P7).
- `period_plan_month`: ledger_id, month. Marks the months of a ledger whose plans were created from the templates, so that a month whose lines were removed is not filled again.

**Monthly plan:**
- The plan of the current month is copied from the templates of all active monthly pots of the ledger on first access (rule P4). Later changes to the template do not change it.
- The current month is the payday period that contains the app's local date (`?date=`), because the server may run in another time zone.
- Future months are not stored: they show the template as a preview.
- Past months are never filled in afterwards. A past month that was never opened has no plan.
- Only the current month can be changed (rule P5): "this month only" (`scope=this_month`) or "this month and the months to come" (`scope=from_now_on`, also changes the template).

### Recurring payments
- `recurring_payment`: id, ledger_id, name, amount_cents, category_id, pot_id, interval_months (1, 3, 6, 12), due_day (1–31), first_month, last_month (optional, `YYYY-MM`), tracked_from (date from which occurrences can be open), archived, created_at. Only expenses (rules R1–R5, R8). A payment due every few months books from its reserve (`pot_id` = the pot whose `reserve_for` is the payment, rule R10).
- `recurring_skip`: recurring_payment_id, due_on. Occurrences a member chose not to book (rule R7).
- `reconciliation`: pot_id (primary key), ledger_id, reconciled_on, actual_cents. The last reconciliation of an account (rule L9): the default pot stands for the bank account of the ledger, other pots are separate accounts. Only the last one is kept.

**Occurrences** are not stored. They are calculated from the schedule: one due date per `interval_months` months from `first_month` on. An occurrence is *open* if it is due on or after `tracked_from`, is neither booked nor skipped, and the payment is not archived. The app lists open occurrences up to the end of the current payday period and books one with a tap as a normal expense that remembers the occurrence (rule R6). Nothing is booked automatically.

### Transactions
- `transactions`: id, ledger_id, user_id (who booked it), type, category_id, pot_id, counterpart_pot_id, amount_cents, booked_on, note, created_at, updated_at, deleted_at, deleted_by (who deleted it), linked_transaction_id (the other leg of a transfer between ledgers), is_spontaneous (expenses only, set by the author, rule X20), recurring_payment_id and recurring_due_on (the occurrence of a recurring payment that the expense pays, rule R6), round_up_of (the expense that this transfer into the collecting pot rounds up, rule X21), shopping_trip_id (the shopping trip that booked this expense, rule B13; only expenses, enforced by triggers: inserting another type with it fails, an expense edited into another type loses it; set to null when the trip is removed)

**Types:**
- `expense`: negative amount, category required
- `income`: positive amount, category required
- `transfer`: positive amount moved between two pots of the same ledger. `pot_id` is the source pot and `counterpart_pot_id` the target pot. No category.
- `correction`: amount of either sign that evens out a difference found when reconciling an account (rules X22, L9). Booked into the main pot or into a pot that is a separate account. No category, so it counts in balances but not in the budget or the category reports.
- `transfer_out` and `transfer_in`: the two legs of a transfer between two ledgers, for example from a personal ledger into a household ledger. The outgoing leg is negative and sits in the source ledger, the incoming leg is positive and sits in the target ledger. Each leg points at the other with `linked_transaction_id`. No category.

**Assignment:**
- `pot_id` is **always set**. If none is given, the ledger's default pot is used.
- Assignment to a pot is **explicit**, not derived from the date.
- A transaction belongs to a monthly pot's period based on `booked_on`. The period is derived from `payday_day`.

**Deletion:**
- Deleted transactions have `deleted_at` set and are excluded from all calculations and lists.
- A background job permanently removes transactions once `deleted_at` is more than 30 days old. Until then they can be restored.
- The two legs of a transfer between ledgers are deleted and restored together.
- If a whole ledger is deleted, the leg in the other ledger stays, because the money did arrive there or leave from there. It loses its link.

### Weekly reviews
- `weekly_review`: ledger_id, user_id, covered_from, covered_until, completed_at (primary key: ledger_id, user_id, covered_until). One row per completed review of a member about a ledger; it only records which days are done (rules W1 to W3). What a review shows is calculated, never stored.

### Tasks
- `task_category`: id, user_id, name, attribute (`strength`, `dexterity`, `constitution`, `intelligence`, `wisdom`, `charisma` or empty), archived, created_at. Each user has their own; new users start with 19 defaults (rules Q8, Q9).
- `task`: id, user_id, title, note, points (size 1, 2, 3, 5, 8, 13 = XS to XXL, or empty), category_id, due_on, is_courage, is_warden, first_step, first_step_done_at, focus_date, routine_id, routine_on, done_at, created_at, updated_at, deleted_at. A personal task of one user ("quest" in game mode); `done_at` is empty while it is open, `deleted_at` marks the soft delete, `focus_date` the day the task is on Today (rules Q1 to Q7, Q10, Q12 to Q14); `first_step` with its check `first_step_done_at` is the step Today shows first (rules Q21, Q22). There is no history of earlier days. `routine_id` and `routine_on` mark the quest of a routine for one day, unique per routine and day (rules Q24 to Q26).
- `routine`: id, user_id, title, points, category_id, is_courage, weekdays (bits, bit 0 = Monday … bit 6 = Sunday), every_other_week, starts_on, archived_at, created_at, updated_at. A personal quest that comes back on fixed weekdays; its quests are created when Today is loaded (rules Q23 to Q27).
- `rest_week`: user_id, week_of (the Monday). A week the user rests at the oasis; it pauses the weekly streak (rule Q29).
- `weekly_rest`: user_id, rest_on, path (JSON array of up to 3 intentions), completed_at. One row per completed weekly rest; the key makes it pay only once (rules Q31-Q33).
- `subtask`: id, task_id, title, points (1, 2, 3 = XS to M, or empty; only on wardens), position, done_at, created_at, updated_at. A step of a task, at most 30 per task, removed for good when deleted and together with its task (`ON DELETE CASCADE`). `is_warden` on the task marks a big task whose subtasks carry sizes (rules Q16 to Q20).
- A task's category must belong to the same user (composite foreign key on `(user_id, category_id)`). Both tables are removed with the account (rule Q11).
- Household quests are `task` rows with `household_id` (rules H1 to H7); `user_id` is then the creator. `assignee_id` is the holder (empty in the backlog), `reported_at` when the holder reported it done, `confirmed_by` who confirmed it (empty if nobody else could). The virtual column `holder_id` is the user whose personal views show the task: `user_id` for a personal task, `assignee_id` for a household quest. Triggers keep household quests without category and routine, their holder a member, and a task personal or household for good; a member who leaves hands created quests to `former-member` and gives back open held ones. Household quests stay when the creator deletes the account.

### Coins
- `coin_entry`: id, user_id or household_id (exactly one), amount (never 0), reason (`task`, `subtask`, `warden_bonus`, `streak_bonus`, `weekly_rest`, `reward`, `household_quest`, `household_share`), task_id, subtask_id, week_of (Monday of the week a streak bonus is for), attribute, is_courage, created_at. One entry per coin booking; balance and XP are sums over the entries and never stored (rules G1 to G5). Household entries (`household_share`) are in tenths of a coin (rule H7). `task_id`/`subtask_id` name the cause, are set to empty when it is removed for good, and make each cause pay once (unique indexes). A redemption in the teahouse is an entry with reason `reward` and a negative amount; it keeps `reward_id` (empty once the reward is deleted), `reward_name` and `redeemed_on` (the app's date, rules G10, G11).
- `reward`: id, user_id, name (1–100), course (`tea`, `meal`, `sweets`), price (1–9,999 coins), created_at. The teahouse menu of one user (rules G8, G9).

### Shopping
- `shopping_list`: id, user_id or household_id (exactly one), name (1–50), is_default, archived_at, created_at. A shopping list of a user or a household (rules S1–S6). Names are unique per scope among active lists, ignoring case; one default list per scope (unique partial indexes). Removed with its user or household (`ON DELETE CASCADE`). `shop_id`: the shop the list is shopped at (C10), kept in the list's scope by triggers.
- `shopping_item`: id, list_id, article_id or free_text (exactly one), quantity_note (≤ 30, free text only), aisle (fixed list), amount_needed (sum of the sources' amounts), packages (1–99, manual), product_id (manual), state (`open`/`in_cart`/`unavailable`), in_cart_by (set exactly when `in_cart`), price_override_cents, added_during_trip, added_by, created_at. An item on a shopping list (rules S7–S12). Removed with its list. An article at most once per list (unique partial index); triggers keep article and product in the list's scope (S3). The price column stays empty until trips are finished (#144). A trigger on `household_member` hands a leaving member's items to `former-member` and empties their cart.
- `shopping_item_source`: id, item_id (`ON DELETE CASCADE`), kind (`manual`/`recipe`/`pantry`), amount (base unit), recipe_id (recipe only, `ON DELETE SET NULL`: a deleted recipe leaves the source, M8) and servings (recipe only). Why an article item is needed (S10); at most one `manual` per item.
- `shopping_trip`: id, user_id, started_at, finished_at, paid_from (unused: who paid is chosen per household, B8, and shows as a transfer), split_receipts, reconciled. One shopping trip of a user (rules B1–B3); at most one open trip (`finished_at` null) per user (unique partial index). `split_receipts` and `reconciled` (every receipt had a total, B12) are set when a trip is finished. A cancelled trip is deleted. Removed with its user.
- `shopping_trip_item`: id, trip_id, article_id (null for free text or a removed article), name (as bought), product_id and packages (when all packages were of one product), bought_amount (in the article's base unit), paid_cents, ledger_id, category_id, is_spontaneous. What a finished trip bought (B11); removed with the trip, references to removed rows become null.
- `shopping_trip_list`: trip_id, list_id. The lists a trip covers. Removed with the trip or the list; a trigger on `household_member` removes a leaving member's household lists from their open trip.
- `shop`: id, user_id or household_id (exactly one), name (1–50, unique per scope ignoring case), created_by, archived_at, created_at. A shop products and lists may name (rules C10, C11). `UNIQUE (id, user_id)` and `UNIQUE (id, household_id)` are the targets of the composite foreign keys (S3).
- `article`: id, user_id or household_id, name (1–50, unique per scope ignoring case, archived included), dimension (`mass`/`volume`/`count`), piece_grams, aisle, category_id, created_by, archived_at, created_at. A generic thing to buy (rules C1–C5, C11); same `UNIQUE` pairs as `shop`. `category_id` is the expense category a trip books it to (C5); its foreign key only clears it when a whole ledger is deleted (`ON DELETE SET NULL`).
- `product`: id, article_id, user_id or household_id, name (null = the article's name), package_amount (base unit), price_cents (null = unknown), shop_id, is_default (one per article, never archived), created_by, archived_at, created_at. A concrete package of an article (rules C6–C8). Composite foreign keys to `article` (`ON DELETE CASCADE`) and `shop` keep it in its scope (S3).
- `pantry_item`: article_id (primary key, `ON DELETE CASCADE`), state (`stocked`/`low`/`out`), quantity (base unit, empty for now), updated_by, updated_at. An article the article's scope keeps at home (rules I1–I6). A trigger on `household_member` hands a leaving member's last change to `former-member`.
- `recipe`: id, user_id or household_id (S1), name (1–100), servings (1–99), note, created_by, archived_at, created_at. Rules M1, M8; a trigger on `household_member` hands a leaving member's recipes to `former-member`.
- `recipe_ingredient`: recipe_id and article_id (primary key, so an article once per recipe), the scope columns for composite foreign keys to `recipe` (`ON DELETE CASCADE`) and `article` (S3, no `ON DELETE`: such an article is archived, C11), position, amount (base unit, 0 = to taste), unit (only for showing). Rule M2.
- `recipe_step`: recipe_id (`ON DELETE CASCADE`), position (primary key with it), text (1–1000). Rule M3.
- `product_price`: product_id, price_cents (null = became unknown), changed_at, changed_by. The price history of a product (rule C9). Rows cannot be changed except for handing the author to `former-member` when they leave a household; removed with the product (`ON DELETE CASCADE`).

## Calculations

- **Period of a monthly pot:** starts on `payday_day` of a month and ends the day before `payday_day` of the next month. If the day does not exist in a month (for example the 30th in February), the last day of the month is used.
- **Plan versus actual of a pot** (`GET /ledgers/{ledger}/pots/{pot}/summary`): planned and booked amounts per category, plus transfers in and out. A monthly pot is always reported for one month (`?month=`, default the current month); `plan_source` says whether the planned amounts are the stored plan of the month (`month`), a preview of the template (`preview`) or missing (`none`). A one-time pot uses its own plan (`pot`) and any date range.
- **Coins and XP** (`GET /me/coins`, rule G5): the balance is the sum of a user's entries, XP the sum of the positive ones. The level and its layer follow from XP through a table in code (`internal/rewards/levels.go`, rule G6). Each entry also keeps `attribute` and `is_courage` of its task at the time of the credit (migration `0028`, rule G7); the attributes are sums over them.
- **Weekly streak** (rules Q28 to Q30): computed on request from the routines (their weekdays, start and archive day), their done quests and the rest weeks; nothing is stored but the rest weeks and the bonus entries.
- **Balance of a pot:** incoming transfers and income, minus expenses and outgoing transfers. Transfers between ledgers count like transfers between pots. Deleted transactions are excluded.
- **Round-up** (rules T10, X21): an expense of the main pot with cents is rounded up to the next whole euro, times the multiplier of the collecting pot, by a transfer into that pot. The transfer is stored like any transfer between pots, with `round_up_of` pointing at the expense, and follows it.
- **Balance of a ledger** (`GET /ledgers/{ledger}/balance`, rule L7): *available* is the balance of the default pot, *total* the sum of all pots, *separate* the sum of the pots that are real sub-accounts at the bank (listed one by one), *estimated* what the main account most likely shows: total minus separate minus unbooked payments. Only transactions booked on or before the given day count, so planned transactions do not lower it early.
- **Safe to spend** (`GET /ledgers/{ledger}/safe-to-spend`, rule L8): computed on request from the main pot's balance, the open monthly payments, the open reserve rates and the rest of the budget; nothing is stored.
- **Progress toward a savings goal:** the pot balance relative to `target_cents`. Balances are calculated on demand and not stored.
- **Rate of a savings goal** (rule T8, `GET /ledgers/{ledger}/savings-goals`): with a target date the same formula as a reserve's rate, with `target_cents` as the amount and the payday period of `target_date` as the due month (a passed date makes the rest due now); with a fixed rate `monthly_rate_cents`, but never more than the target still lacks. A pot with only a target amount has no rate.
- **Rate of a reserve** (rule R14): what is missing up to the payment's amount without this period's savings, divided by the payday periods until the next open occurrence, rounded up to the cent. It corrects itself: too little or too much this period changes the next rates.

## Deferred

- Tracking savings rates for stocks or ETFs. Price histories will not be tracked, and the approach is still open.
- Gamification and rewards: coins, XP and attributes of tasks (issues #61, #62).
