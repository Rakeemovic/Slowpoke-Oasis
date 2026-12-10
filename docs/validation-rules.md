# Validation Rules

API paths are relative to the API root `/api` (see [self-hosting.md](self-hosting.md)).

Each rule is enforced either by the database (CHECK, UNIQUE, NOT NULL, foreign keys, triggers) or by the application. The database enforcement is in the migrations under `backend/migrations/`, starting with `0001_init.sql`. The data model is described in [data-model.md](data-model.md).

## Ledger

| ID | Rule | Enforced by |
|---|---|---|
| L1 | Exactly one of `user_id` and `household_id` is set. | DB |
| L2 | `payday_day` is an integer from 1 to 31. | DB |
| L3 | `currency` must be an ISO 4217 code from the allowed list. Only `EUR` is active in the MVP. | App (DB only checks length) |
| L4 | Each ledger has exactly one default pot, created together with the ledger. | DB (partial unique index) + App |
| L5 | A household has exactly one ledger, created together with the household. | DB (unique index) + App |
| L6 | Every account gets a personal ledger named "Personal" at registration, in the same transaction. It is the user's primary ledger (`is_primary`); `GET /me` returns it as `personal_ledger_id`. Further personal ledgers are allowed but never primary. | DB (partial unique index) + App |
| L7 | A ledger's balance is given as of one day (`date`, default: today on the server; the app sends its local today). `available_cents` is the default pot (named in `default_pot_name`), `total_cents` all pots including archived ones. Transactions after that day and deleted ones do not count. `separate_accounts` lists the pots that are real sub-accounts (T9) with their balance on that day, archived ones included (`separate_cents` is their sum). `estimated_cents` (estimated account balance) is `total_cents` minus `separate_cents` (that money is not on the main account) minus the recurring payments that are due or overdue on that day and neither booked nor skipped (`unbooked_count`, `unbooked_cents`); upcoming ones do not count. | App |
| L8 | Safe to spend (`GET /ledgers/{ledger}/safe-to-spend?date=`) is what the main pot can spend freely until the end of the current payday period (`period_end`): its balance on `date` (`main_pot_cents`) minus the open occurrences of monthly payments of the main pot up to `period_end`, overdue ones included (`recurring_cents`, `recurring_count`; payments due every few months are paid from their reserve, payments of other pots do not count), minus the unsaved parts of the reserve rates of the period (`reserve_rates_cents`, R14), minus the open parts of the rates of the savings goals (`savings_cents`, T8), minus the rest of the budget of the planned expense categories (`budget_left_cents`: per category max(0, planned − spent), bookings of recurring payments left out, P9). Income counts only once booked. `amount_cents` may be negative (over-planned); `per_day_cents` spreads it over `days_left` (today included), rounded down, and is 0 when nothing is left. `period_start` and `period_days` give the whole period, so the app can show how much of it is left. Nothing is stored. | App |
| L9 | Reconciling (`POST /ledgers/{ledger}/reconciliations?date=`, body `actual_cents`, optional `pot_id`, `correct`) compares the real balance of an account on `date` with the ledger: the bank account (no `pot_id`) with the estimated account balance (L7), a separate account (T9) with its pot balance; any other pot → 409. The answer has `expected_cents`, `actual_cents`, `difference_cents` (actual − expected) and, with `correct` and a difference, `correction_id` (X22). The last reconciliation of each account is kept and returned by the balance (`reconciled`, also per separate account). Only the owner of the ledger may reconcile (403). | App |
| L10 | The purpose report (`GET /ledgers/{ledger}/purpose-report?month=YYYY-MM&date=`) splits what a ledger spent in one payday period (`month` as in the budget, default the current one by `date`) into `need`, `want`, `saving` and `none` (expenses whose category has no purpose), in this order. Expenses of every pot count on their booking day, also those paid from a reserve; deleted ones, income and balance corrections do not. `saving` (K5) adds the money that moved into savings pots: all pots except the main pot and reserves (`reserve_for` set), summed over those pots as incoming minus outgoing transfers of the period, at least 0 (`transfer_cents`, part of `cents`); a transfer between two savings pots cancels out, and transfers into reserves or to other ledgers do not count. Per line: `cents`, `spontaneous_cents` (X20), `previous_cents` (the period before) and `share_percent` of the income of the period, rounded, `null` without income (`income_cents`). Nothing is stored. | App |

## Categories

| ID | Rule | Enforced by |
|---|---|---|
| K1 | Name is not empty after trimming and has at most 50 characters. Names are unique per ledger, case-insensitive. | DB |
| K2 | Deleting a category moves all its transactions, soft-deleted ones included, to a target category, and adds its planned amounts to the target's planned amounts in the same pots (templates and monthly plans, month by month; P3 may reject the move with 409). The owner may choose the target (`move_to`): another active category of the same kind, otherwise the answer is 400. Without a choice, the target is the fallback category of the same kind (K6): expenses to "Other", income to "Other income". Its recurring payments switch to the target too (R8). The answer names the target (`moved_to`) and the number of moved transactions. | App |
| K3 | Expense categories have `is_income = false`, income categories `is_income = true`. The transaction type must match. | App |
| K4 | Every new ledger (personal or household) starts with 14 default categories (Salary, Other income, Groceries, Rent, Utilities, Transport, Insurance, Health, Eating out, Leisure, Clothing, Subscriptions, Household, Other). Expense categories come with a purpose (K5): need for Groceries, Rent, Utilities, Transport, Insurance, Health and Household; want for Eating out, Leisure, Clothing and Subscriptions; none for Other. Users rename, archive or delete them like any other category. Migration 0012 added the names, without purposes, to existing ledgers that had no category at all. | App |
| K5 | An expense category may have a `purpose`: `need`, `want` or `saving` (UI: Needs, Wants, Savings). It is optional. Income categories never have one. | DB + App |
| K6 | Each ledger has at most one fallback category per kind (`is_fallback`): "Other" for expenses, "Other income" for income. They are recognised by the flag, not by their name, so they may be renamed, but never archived or deleted. A ledger without a fallback gets one when it first deletes a category of that kind: an existing category with the fallback name becomes the fallback (and is restored if it was archived); otherwise a new one is created, even beyond the limit of K7. If the name is used by a category of the other kind, the deletion is refused until that category is renamed. Migration 0013 marked the existing active categories named like the fallbacks. | DB (partial unique index, CHECK) + App |
| K7 | A ledger has at most 50 categories, archived ones included. | App |
| K8 | An archived category accepts no new transactions, and no transaction can move into it. Existing transactions keep it and can still be corrected. | App |
| K9 | Every member may create categories; only the owner of the ledger may rename, archive or delete them or change their purpose (see Permissions). Others get 403. | App |

## Pots

| ID | Rule | Enforced by |
|---|---|---|
| T1 | Name is not empty and unique among the active pots of a ledger. | DB |
| T2 | The default pot is monthly, never archived, and cannot be deleted. | DB (CHECK + trigger) |
| T3 | `target_cents` is empty or greater than 0. | DB |
| T4 | `target_date` may only be set if `target_cents` is set. | DB |
| T5 | An archived pot accepts no new transactions. Existing transactions stay visible. | App |
| T6 | `monthly_rate_cents` (a fixed rate per payday period) is empty or greater than 0 and excludes `target_date`: with a date, the rate is calculated (T8). 0 in a request means none. | DB + App |
| T7 | The main pot and reserves (`reserve_for` set) cannot save a fixed rate (409), and neither ever counts as a savings goal. | App |
| T8 | A savings goal is an active pot with a target date or a fixed rate. Its rate for the current payday period: with a date, (`target_cents` − balance before this period's savings) ÷ periods until the period of `target_date` (current one included, at least 1), rounded up to the cent; a passed date makes the rest due now (`date_passed`). With a fixed rate, `monthly_rate_cents`, limited to what `target_cents` still lacks if set. Saved is the net transfers into the pot in the period, at most its balance; open = max(0, rate − saved). `reached` when the balance holds `target_cents`. | App |
| T9 | `is_separate_account` marks a pot as a real sub-account at the bank. It can be set when creating the pot and changed later. The main pot and reserves (`reserve_for` set) are never sub-accounts (409, also enforced by a CHECK in the database). Archiving a pot does not change the flag. | DB + App |
| T10 | `round_up_multiplier` (0 = off, else 1, 2, 3 or 5) makes a pot collect the spare change of expenses (X21). Only one pot per ledger collects: switching it on moves it from the pot that collected before. It works in personal ledgers only, never in a household, and never for the main pot or a reserve (409). `round_up_from` is the day it was switched on (the app's `date`); changing the multiplier of a collecting pot keeps it and does not change round-ups that exist. Archiving the pot switches it off; an archived pot cannot start it (409). Switching it off keeps existing round-ups. A new pot can start with it (`POST …/pots?date=` with `round_up_multiplier`), under the same rules and in the same database transaction: if it is not allowed, no pot is created. | DB + App |

## Planned amounts (`pot_line`, `period_plan`)

| ID | Rule | Enforced by |
|---|---|---|
| P1 | `amount_cents` is greater than or equal to 0. | DB |
| P2 | The category and the pot belong to the same ledger. | DB (composite foreign keys) |
| P3 | A category is planned in at most one monthly pot of a ledger per month. Since P7 only the main pot is planned, so the rule always holds; the index stays for old data (409). | DB (`period_plan`) |
| P4 | The plan of a month is copied from the template of the main pot once, on the first access in that month. Future months show the template without storing it; past months are never filled in afterwards. | App |
| P5 | Only the plan of the current month can be changed, with `scope` `this_month` or `from_now_on` (also changes the template). Otherwise the answer is 400. | App |
| P6 | Reports of a monthly pot cover one month (`month`, default the current one); `from`/`to` are rejected with 400. | App |
| P7 | Only the main pot (default pot) of a ledger has a budget. Planning a category in another pot is rejected with 400; old plans of other pots stay stored but are no longer copied or changed. | App |
| P8 | The budget (`GET /ledgers/{l}/budget`) shows per category the freely planned part and, below it, lines for monthly recurring payments and reserve rates. These lines are never part of the plan. The actual of the plan line counts only bookings in the main pot without `recurring_payment_id`. | App |
| P9 | A recurring line is one occurrence of a monthly recurring payment of the main pot that is due in the month (since tracking started, R5), or any occurrence of the month with bookings in the main pot. Bookings count in the month of their due date (`recurring_due_on`), not of their booking date. A skipped occurrence stays visible with `skipped` and no planned amount. | App |
| P10 | A reserve line shows the rate of an active reserve (R14) for the current month; future months show a preview (the current rate until the due date it saves for, afterwards the amount divided by the interval); past months show only the net transfers into the reserve (`planned_cents` null). Payments paid from a reserve do not weigh on the month: their occurrences appear in `reserve_dues` with their `category_id` and the part the reserve covers today (`covered_cents`), skipped ones left out. | App |
| P11 | The budget lists the savings goals of the month apart from the categories (`savings`): the current month shows their rate and what was saved (T8); future months a preview (a target date keeps the current rate until its month, a fixed rate continues until the target is reached, assuming each rate is saved); past months only the net transfers into goal pots (`planned_cents` null). | App |

## Recurring payments (`recurring_payment`, `recurring_skip`)

A recurring payment is a reminder. It is never booked automatically.

| ID | Rule | Enforced by |
|---|---|---|
| R1 | `amount_cents` is greater than 0 and at most 10,000,000,000. The name has 1 to 50 characters. | DB + App |
| R2 | Only expenses: the category is an active expense category of the same ledger, the pot an active pot of the same ledger (empty: the default pot). Otherwise 400 (income category) or 409 (archived). | DB (composite foreign keys) + App |
| R3 | Schedule: every `interval_months` months (1, 3, 6 or 12) on `due_day` (1–31), counted from `first_month`. A day that a month lacks falls back to the month's last day. | DB + App |
| R4 | `last_month` is optional (no end) and not before `first_month`. | DB + App |
| R5 | Occurrences due before `tracked_from` are never open. It is the app's date when the payment was created, and moves to the app's date when the due dates change (`interval_months`, `due_day`, `first_month`) or the payment leaves the archive. Changing the amount, name, category, pot or end keeps it. | App |
| R6 | An expense may pay one occurrence (`recurring_payment_id` and `recurring_due_on`, set together and only on creation). The date must be a due date of an active payment of the same ledger. At most one booking per occurrence that is not deleted (otherwise 409); deleting it opens the occurrence again, restoring it fails with 409 while another booking pays it. The booking cannot become income or a transfer. | DB (CHECK, unique index) + App |
| R7 | Every member may skip an occurrence that is not booked and undo the skip. A skipped occurrence cannot be booked (409). | App |
| R8 | Every member may create recurring payments; only the owner of the ledger may change or archive them (otherwise 403). They are not deleted, only archived. Deleting a category moves its recurring payments along with its bookings (K2). | App |
| R9 | Changing the category of a booking that pays a recurring payment may take `category_scope`: `this` (default), `this_and_earlier`, `this_and_later` or `all`. The other bookings of the same payment in that range (by the due date they pay, the edited one included) get the new category; deleted bookings keep theirs. The owner changes every booking, a member only their own. `this_and_later` and `all` also change the payment's category, so only the owner may use them (403). A scope other than `this` needs `category_id` and a booking of a recurring payment, otherwise 400. | App |
| R10 | A payment due every 3, 6 or 12 months that is not archived has its own reserve: a one-time pot linked by `pot.reserve_for`, created with the payment or when it changes to such an interval or leaves the archive (in the same database transaction). Its name is the payment's name, or `<name> (reserve)`, `<name> (reserve 2)` … if an active pot has it; its target follows the payment's amount. When the payment is renamed, the active reserve gets the new name by the same rule, but only if it still has the name made from the old one (so a name the user chose stays). The payment books from it (`pot_id`). At most one active reserve per payment; while the payment uses it, it cannot be archived (409). An archived or monthly payment keeps the link, so the reserve comes back with it; until then the reserve rules do not apply. | DB (unique index) + App |
| R11 | The pot of a payment with a reserve cannot be chosen (400). A monthly payment cannot book from the reserve of another payment (400). | App |
| R12 | No change to bookings (create, edit, delete, restore, transfer between ledgers) may take an active reserve below zero (409). A reserve that is already below zero may still rise. | App |
| R13 | `POST /transactions` with `top_up: true`: for an expense from an active reserve, the amount the reserve lacks is first moved from the default pot (a transfer on the same day by the same person, same database transaction). The answer contains `topped_up_cents`. For other bookings 400. | App |
| R14 | The rate of a reserve in the current payday period (`GET …/recurring-payments/reserves?date=`): it saves for the oldest occurrence that is neither booked nor skipped. Rate = (amount − (balance − saved)) ÷ periods until that due date (this one included, at least 1), rounded up to the cent, never below 0. *Saved* is the net of the transfers into and out of the reserve booked in this period, at most the balance (money saved and spent in the same period does not count). Open = rate − saved, never below 0. | App |

Open occurrences (`GET /ledgers/{ledger}/recurring-payments/due?date=`) are those of active payments from `tracked_from` to the end of the current payday period that are neither booked nor skipped, each with `status` `overdue`, `due` (today) or `upcoming`.

## Transactions

| ID | Rule | Enforced by |
|---|---|---|
| X1 | `amount_cents` is not 0. | DB |
| X2 | Sign by type: `expense` and `transfer_out` negative, `income`, `transfer` and `transfer_in` positive, `correction` either (X22). Input is always a positive amount, and the app sets the sign. | DB |
| X3 | `expense` and `income`: `category_id` is required, `counterpart_pot_id` and `linked_transaction_id` are empty. | DB |
| X4 | `transfer`: `category_id` and `linked_transaction_id` are empty, `counterpart_pot_id` is required and differs from `pot_id`. Both pots belong to the same ledger. | DB |
| X5 | `pot_id` is required. If none is given, the ledger's default pot is used. | DB (NOT NULL) + App |
| X6 | The category belongs to the same ledger as the transaction. | DB (composite foreign key) |
| X7 | Personal ledger: `user_id` is the owner. Household ledger: `user_id` is a member of the household. | App |
| X8 | `booked_on` is required and must be an ISO date. Future dates are allowed (planned transactions). | DB (format) |
| X9 | `note` has at most 500 characters. | DB |
| X10 | Deletion is a soft delete via `deleted_at`. A background job removes transactions permanently 30 days after deletion. Deleting an account removes all of its data immediately. | App (job) |
| X11 | The absolute value of `amount_cents` is at most 10,000,000,000 (100 million EUR). | DB |
| X12 | When a member leaves a household or deletes the account, the member's bookings and deletions in the household are handed over to the placeholder user `former-member`. They stay visible to the other members. | App |
| X13 | `deleted_by` records who deleted a transaction. It is only set while the transaction is soft-deleted. | DB (CHECK) + App |
| X14 | A transfer between two ledgers is booked as two legs: `transfer_out` (negative) in the source ledger and `transfer_in` (positive) in the target ledger. The legs have no category and no counterpart pot and point at each other with `linked_transaction_id`. They are created, deleted and restored together and cannot be edited. | DB (CHECK) + App |
| X15 | Accounts have no email address; the app collects none. A forgotten password is reset with the recovery code (A4) or by the server operator (A9). | App |
| X16 | When a ledger is deleted, the other leg of a transfer into or out of it stays in its own ledger and loses its link. From then on it is deleted and restored on its own. | DB (`ON DELETE SET NULL`) |
| X17 | Transaction lists name the other side of a transfer between ledgers as `counterpart`: `kind` (`personal` or `household`) always, `ledger_id` and `name` only if the viewer may access that ledger. A member therefore never learns the ID or name of another member's personal ledger. Legs that lost their link (X16) have no counterpart. | App |
| X18 | Transaction lists name the author of each booking by `username`, the same name the member list shows (never the display name). It is `null` for the `former-member` placeholder, so departed members stay anonymous. The list of deleted transactions names the deleting user the same way as `deleted_by_username`. | App |
| X19 | Transaction lists tell the viewer, per booking, whether they may change it: `can_edit` and `can_delete` follow the rules for editing and deleting below. A transfer between ledgers (X14) is never editable, a round-up (X21) neither editable nor deletable, and deleting one of its legs needs the right on both legs. The flags only let the app hide actions; the server still checks every change. | App |
| X20 | Only expenses can be marked as spontaneous (`is_spontaneous`, UI "⚡ Spontaneous"). Changing an expense into income or a transfer removes the mark. | DB + App |
| X21 | An expense is rounded up when it is in the main pot of a personal ledger, is booked on or after `round_up_from`, pays no recurring payment and has cents: a transfer from the main pot into the collecting pot on the same day, of (100 − cents) × multiplier cents, belongs to it (`round_up_of`, at most one per expense). It is created, changed or removed with every change of the expense's amount, day, pot or type (other changes, such as its note or the spontaneous mark, leave it as it is), deleted and restored with it, and removed for good with it. It is no entry of its own in the deleted list, and cannot be changed, deleted or restored on its own (409). Whole euro amounts have none. The main pot may go negative because of it. Transactions show the amount of the round-up that belongs to an expense as `round_up_cents` (left out when there is none), so the app can name it before the expense is deleted. | App |
| X22 | A `correction` evens out the difference found when reconciling (L9): booked on `date` into the account's pot (active, T5), without category, counterpart or link; amount = difference, at most X11. It is created only by reconciling (`POST /transactions` with this type → 400), cannot be edited (409), but can be deleted and restored like other bookings. It counts in every balance, not in the budget, category reports or the spending of safe to spend. | DB + App |
| X23 | `GET /transactions/search?q=&limit=&offset=` searches the bookings of every ledger the user may access (personal ledgers and the ledgers of their households). A booking matches when its note, category name, pot name (for a move between pots also the other pot), the username of its author, or, for a transfer between ledgers, the name of the other ledger contains the query anywhere, ignoring case (SQLite `LIKE`: ASCII letters only; `%` and `_` count literally). The other ledger only counts when the user may access it (X17). The name of the booking's own ledger is not searched. A query that reads as an amount in euros (`12`, `12,5`, `12.50`, optionally with `€`; no thousands separators) also finds bookings of exactly that amount, whatever their type: `12` finds 12.00 €, not 12.50 €. The query is trimmed and needs 2 to 100 characters, except that an amount may be one digit; otherwise 400. Deleted bookings and round-ups (X21) are left out. Results are the normal list entries (with `counterpart`, `can_edit`, `can_delete`) plus `ledger_name`, newest booking date first, paged like other lists (default 100, at most 500). | API |

## Weekly review (`weekly_review`)

| ID | Rule | Enforced by |
|---|---|---|
| W1 | Every user chooses one reflection day for all ledgers (`user.review_weekday`, 1 = Monday to 7 = Sunday, default 1; `PUT /me/review-weekday`, else 400; returned by `GET /me`). For each ledger and member, a review is open from the latest reflection day on until the day before it is covered (`covered_until` of the last review is earlier than that), if the member has at least one booking of their own, not deleted, in the days it would cover (W2). A missed day therefore stays open, and a review can be open before the first one was ever completed. | DB + App |
| W2 | An open review covers the days after the last `covered_until` up to yesterday (by the app's `date`), at most 7 days; older days are not caught up. `GET /ledgers/{ledger}/weekly-review?date=` returns `due` and, if open, `covered_from`, `covered_until`, the span of the same length before it (`previous_from`, `previous_until`), `lines` like the purpose report (L10) but only of the member's own bookings and without shares, and `wants`: the member's own expenses of the covered days in categories with purpose `want`, to mark as spontaneous (X20). | App |
| W3 | `POST /ledgers/{ledger}/weekly-review?date=` completes the open review (201 with the covered days, 409 if none is open). Only the covered days and the time are stored; there is no history to reopen. Reviews are removed with the ledger, when the member leaves the household, and with the account. | DB + App |

## Tasks (`task`, `task_category`, `subtask`)

Personal tasks ("quests" in game mode) and the Today view. Coins and XP build on them (rules G1–G5).

| ID | Rule | Enforced by |
|---|---|---|
| Q1 | A task belongs to exactly one user (`task.user_id`). Only that user sees or changes it, through `/me/tasks`; for everyone else it does not exist (404), so nobody learns that it exists. | DB + App |
| Q2 | `title` is required, trimmed and has 1 to 200 characters; `note` is optional, at most 2000 characters. A task can be created with a title only (quick capture); everything else can be added later. | DB + App |
| Q3 | `points` is the size: 1, 2, 3, 5, 8 or 13 (XS, S, M, L, XL, XXL, Fibonacci), or empty for no size (0 in the API removes it). Size XS is the quick quest (under two minutes) that does not count toward the main quests of the day (issue #48); there is no separate flag. | DB + App |
| Q4 | `due_on` is an optional date as YYYY-MM-DD. The app shows it neutrally; a passed date makes nothing red and the server knows no "overdue" state. | DB + App |
| Q5 | `category_id` is optional and must be one of the user's own task categories (404 otherwise). A newly chosen category must not be archived (409); a task may keep a category that was archived later, also when restored. | DB + App |
| Q6 | A task is open while `done_at` is empty. `POST /me/tasks/{task}/complete` sets it, `/reopen` clears it (and keeps the limit of Today, Q13); asking for the state the task already has answers 409, so a later reward cannot be paid twice. | App |
| Q7 | `DELETE /me/tasks/{task}` soft-deletes a task (`deleted_at`). Deleted tasks are hidden and cannot be changed, are listed under `GET /me/tasks/deleted` and can be restored with `POST /me/tasks/{task}/restore` within 30 days; the cleanup job then removes them for good, like bookings (X10). | App |
| Q8 | Every user has their own task categories: name 1 to 50 characters, unique per user ignoring case (409), at most 50 per user, archived ones included (409). The optional `attribute` is one of `strength`, `dexterity`, `constitution`, `intelligence`, `wisdom`, `charisma` (400 otherwise; empty removes it); it says which attribute the coins of the category's tasks feed (issue #61). Categories can be renamed, changed and archived, but not deleted. `GET /me/task-categories` lists them with `task_count` (tasks not deleted), active ones first. | DB + App |
| Q9 | A new account starts with 19 default task categories: Strength (Household, Heavy chores, Garden, Sport), Dexterity (Repairs, Cooking, Crafts), Constitution (Health, Self-care, Rest), Intelligence (Learning, Paperwork, Finance), Wisdom (Planning, Reflection), Charisma (Family, Friends, Caring) and Shopping without attribute. Migration 0023 gives them to existing accounts, except the former-member placeholder. | App |
| Q10 | `is_courage` marks a task the user keeps putting off. Its coins will also count toward Wisdom (issue #61); it gives no extra coins. | DB + App |
| Q11 | `GET /me/tasks?status=open|done` lists the user's tasks that are not deleted: open ones first, newest first, then done ones, most recently done first (400 for another status), paged like other lists. Deleting the account removes all tasks and task categories of the user. | App |
| Q12 | A task is on Today when `focus_date` is the app's current date (`?date=`, else the server's date). `PUT /me/today/{task}?date=` puts an open task there (a done task: 409; already there: no change), `DELETE /me/today/{task}` returns it to the backlog. Only the current day is possible; planning ahead uses `due_on` (Q4). An open task of an earlier day is simply no longer on Today, without any mark. Deleting a task takes it off Today, so a restored task is in the backlog. | DB + App |
| Q13 | Today holds at most 3 open main quests: tasks on the day that are not done and not of size XS (a task without a size is a main quest). Quick quests (XS) are not limited, and a done quest frees its place. Every change that would make a 4th open main quest answers 409: putting a task on Today, reopening a done task that is on Today (`POST /me/tasks/{task}/reopen?date=`), or changing the size of an open quick quest on Today to another size (`PATCH /me/tasks/{task}?date=`). The check runs in the same database transaction as the change. | App |
| Q14 | `GET /me/today?date=` returns `date`, `main` and `quick` (the tasks on the day, open ones first, then in the order they were created), `open_main` and `max_open_main` (3). Tasks carry `focus_date` when they are on a day. | App |
| Q15 | Today offers to pick up quests again instead of showing them as overdue: `GET /me/today` returns `carry_over` with `date` and `tasks`, the open quests of the most recent day before today that still has open quests on it (null if there is none). `POST /me/today/carry-over?date=` with `from` (the offered day) and `task_ids` (the picked quests of that day, possibly none) puts the picked ones on Today and every other open quest of earlier days back into the backlog, so only one day is ever offered and the offer is gone after the answer; nothing else is stored. All or nothing: 409 if `from` is no longer the offered day, if a picked task is not one of its open quests, or if the picked main quests do not fit into Today (Q13). The app preselects all quick quests and as many main quests as fit. | App |
| Q16 | `is_warden` marks a big task (a warden) and is set by the user, independent of the task's size. Only a warden's subtasks carry sizes (Q18). Coins are not built yet: later a normal task pays its own coins when it is done (subtasks give none), a warden pays 1 to 3 coins per subtask and no bonus when it is finished (decided 2026-12-04). | DB + App |
| Q17 | A task has at most 30 subtasks, done ones included (409). A subtask's `title` is trimmed and has 1 to 200 characters (400). Subtasks belong to the task's user: subtasks of another user's task or of a deleted task do not exist (404), and a subtask is only found under its own task. `DELETE /me/tasks/{task}/subtasks/{subtask}` removes it for good, without a trash. Subtasks go with their task when it is purged (Q7) or the account is deleted (Q11). Tasks carry `subtask_count`, `subtasks_done` and `next_subtask` (`id`, `title` of the first open subtask in order, left out without one). | DB + App |
| Q18 | A subtask's `points` is 1, 2 or 3 (XS, S, M) or empty (0 in the API; 400 for another value). Only a warden's subtasks may get a size (409 otherwise; removing a size is always allowed). On a warden a subtask without a size counts as XS. Switching the warden flag off keeps the stored sizes; they only count while the task is a warden. | DB + App |
| Q19 | `GET /me/tasks/{task}/subtasks` lists the subtasks by `position`. A new subtask is appended at the end. `PUT /me/tasks/{task}/subtasks/order` with `ids` sets a new order; the list must name every subtask of the task exactly once (400 otherwise, nothing changes). | DB + App |
| Q20 | `POST …/subtasks/{subtask}/complete` checks off an open subtask (409 if already done) and answers `task_done`: checking off the last open subtask completes the task in the same transaction. `POST …/subtasks/{subtask}/reopen?date=` opens a done subtask again (409 if open); if the task is done, it is reopened too, within the limit of Today (Q13, 409 if full, then nothing changes). Completing the task directly leaves open subtasks as they are. While the task is done, its subtasks cannot be added, changed, reordered, deleted or checked off (409); only reopening one is possible. | App |
| Q21 | `first_step` is an optional small step under two minutes, set with `PATCH /me/tasks/{task}`: trimmed, at most 200 characters (400), empty removes it. It is independent of subtasks (Q17). A different text is a new step and starts unchecked; clearing it clears the check too. | DB + App |
| Q22 | `PATCH /me/tasks/{task}` with `first_step_done: true` checks the first step off (`first_step_done_at`, no coins), `false` clears the check; without a first step 409. Checking off an already checked step keeps its time. While an open task on Today has an unchecked first step, Today shows that step large and the quest title small; afterwards the next open subtask (`next_subtask`) the same way, its check box checking off only that subtask (Q20); without either, the quest as usual. | DB + App |

## Coins (`coin_entry`)

Coins reward finished quests (issue #62); the XP they add up to make the level (issue #63). They are a game currency, kept apart from money and never exchanged for euros.

| ID | Rule | Enforced by |
|---|---|---|
| G1 | Every coin earned or spent is one entry in `coin_entry` with an owner: a user or a household, never both (CHECK). The amount is never 0. A user's coins are removed when the account is deleted; household coins come with the household board (#71). | DB |
| G2 | Personal tasks credit coins at once when they are checked off, without a confirmation (decided 2026-12-10). A normal task pays its size in points (XS 1, S 2, M 3, L 5, XL 8, XXL 13), without a size 1; its subtasks pay nothing. A warden's subtask pays its size (XS 1, S 2, M 3, without a size 1) when it is checked off while the task is a warden. When all subtasks of a warden are done, it pays a bonus of 21 coins; a warden completed with open subtasks pays no bonus, a warden without subtasks pays nothing. Sizes count as they are when the coins are credited. | App |
| G3 | Each entry names its reason (`task`, `subtask`, `warden_bonus`) and its cause (`task_id`, `subtask_id`). The cause is cleared when the task or subtask is removed for good; the entry and its coins stay. | DB + App |
| G4 | A cause pays once: a task its coins and its bonus once each, a subtask once (unique indexes). Reopening, checking off again, deleting or purging never pays again and never takes coins back. `POST /me/tasks/{task}/complete` answers `coins` (what it paid now, 0 if it had paid before), `POST …/subtasks/{subtask}/complete` answers `coins` next to `task_done`. | DB + App |
| G5 | `GET /me/coins` answers `balance` (sum of all entries) and `xp` (sum of all coins ever earned, positive entries only). Both are computed, never stored; XP never drops. | App |
| G6 | The level (floor) follows from XP: level n starts at 5 × (n − 1) × (n + 2) XP for levels 2 to 20 (20, 50, 90, … 2,090), every further level costs 200 XP more (21 at 2,290); level 1 starts at 0 and there is no highest level (decided 2026-12-05). Layers: 1 Sand Vaults (levels 1–4), 2 Crystal Grottos (5–10), 3 Sunken City (11–16), 4 Star Maw (17–20), 5 The Deep (21 and up); the app names them through the lexicon ("Stage 1" to "Stage 5" in neutral mode). `GET /me/coins` adds `level`, `layer`, `level_xp` (where the level starts) and `next_level_xp`. A completion that reaches a new level answers `level_reached` next to `coins`. | App |

## Permissions

Every member of a household may read its ledger and book in it. Changing an existing transaction is restricted. In a household the owner is the household owner; a personal ledger is always owned by its user.

| Action | Allowed for |
|---|---|
| Edit a transaction | The author and the owner of the ledger. |
| Delete or restore a transaction | The author. The owner may also delete or restore bookings of a departed member (X12), because nobody else could. For a leg of a transfer between ledgers (X14), the user must be allowed to change both legs, so a household owner cannot change a leg in someone else's personal ledger. |
| Mark a transaction as spontaneous or remove the mark (X20) | Only the author, not even the owner, because the mark describes the author's own decision. |
| Create a category | Every member of the ledger. |
| Rename, archive, delete a category or change its purpose | The owner of the ledger (in a household the household owner). |
| Create a recurring payment, book or skip an occurrence, undo a skip | Every member of the ledger (R7, R8). |
| Change or archive a recurring payment | The owner of the ledger (R8). |
| Reconcile an account and book a correction (L9, X22) | The owner of the ledger (in a household the household owner). |
| Give earlier bookings of a recurring payment the new category (R9) | The owner for all bookings; a member for their own. |
| Give later or all bookings the new category, which also changes the payment (R9) | The owner of the ledger. |
| See the members of a household | Every member. Only the user ID, username and role are shown; the display name and other personal data stay hidden. |
| Add a household member | The household owner. |
| Remove a household member | The household owner. Every member may leave by removing themselves. |
| Hand over the owner role | The household owner, to another member. The previous owner becomes a regular member, so a household always has exactly one owner. The handover takes effect immediately. |

## Accounts and logins

| ID | Rule | Enforcement |
|---|---|---|
| A1 | Username: 3 to 32 characters, lowercase letters, digits and underscore. Unique, ignoring case. | DB (unique index) + App |
| A2 | Password: 8 to 256 characters. Only the Argon2id hash is stored. | App |
| A3 | Session tokens: only the SHA-256 hash is stored. Valid for 30 days. | App |
| A4 | Recovery code: six words from the EFF Large Wordlist (7776 words, about 77 bits), created at registration and shown only in that answer. Only its Argon2id hash is stored. With username, code and a new password (`POST /auth/recover`) the password is reset; the code is used up and the answer carries a new one. All sessions of the account end. Case and separators (spaces, commas) do not matter when typing the code. A new code is only issued after the code was used (or by A9), not on request. | App |
| A5 | Recovery answers the same way (401, "wrong username or recovery code") for an unknown username and a wrong code; for unknown names a dummy hash is checked, so the response time matches. | App |
| A6 | Rate limits: 10 failed logins per username within 15 minutes, 5 failed recoveries per username within an hour. Both count unknown names too. A wrong current password when changing the password or deleting the account counts as a failed login. A successful recovery clears both counters of the name. Above the limit the API answers 429. The counters are kept in memory and start again after a restart. | App |
| A7 | The login token reaches the API as `Authorization: Bearer` (native apps) or as the `session` cookie (web app, login with `"cookie": true`; the token is then not in the response body). The cookie is HttpOnly, Secure and SameSite=Strict and lives as long as the session. `COOKIE_SECURE=false` drops only the Secure flag, for a home network without HTTPS; the server then logs a warning at startup. Any value other than a boolean stops the server. A bearer token takes precedence. Logout and account deletion clear the cookie. | App |
| A8 | Requests authenticated by cookie must send the `X-Requested-With` header, otherwise 403 (CSRF protection). CORS is off unless `CORS_ORIGINS` lists exact origins; only those may send credentials and that header. | App |
| A9 | Password change (`PUT /auth/password`) needs the current password. All other sessions of the account end; the one making the request stays. The recovery code stays the same. The server operator can run `server reset-password <username>` on the server: it sets a temporary password (four words) and a new recovery code, ends all sessions and prints both. It is not reachable over the network. | App |
| A10 | With `REGISTRATION_OPEN=false`, `POST /auth/register` answers 403 for every request, before the body is read, so it does not tell whether a username exists. All other endpoints, including login and recovery, work as before. Registration is open by default; `compose.https.yaml` closes it by default. Any value other than a boolean stops the server. | App |

## Notes

- One-time pots have no period. Transactions are assigned only through `pot_id`, so no date-range check exists for them.
- Soft-deleted transactions (`deleted_at` set) are excluded from all calculations and lists.
- A category or active pot name that is already taken answers 409.
- The transaction list and the list of deleted transactions return at most 100 entries per request by default (`limit` up to 500, `offset` to page).
