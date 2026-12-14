import { auth, households, tasks } from "@/api/endpoints";
import type { Member, Task } from "@/api/types";
import { dayHeading, formatDate } from "@/lib/dates";
import { readDeviceValue, storeDeviceValue } from "@/lib/device-storage";

/**
 * The sizes of a quest as T-shirt sizes. The server stores the points
 * (Fibonacci, decided 19.11.2026); the app only ever shows the size.
 */
export const QUEST_SIZES = [
  { label: "XS", points: 1 },
  { label: "S", points: 2 },
  { label: "M", points: 3 },
  { label: "L", points: 5 },
  { label: "XL", points: 8 },
  { label: "XXL", points: 13 },
] as const;

/** Points of a quick quest: it never counts toward the main quests of a day (rule Q12). */
export const QUICK_POINTS = 1;

/** The size of a quest as shown, e.g. "M", or undefined without a size. */
export function sizeLabel(points: number | undefined): string | undefined {
  return QUEST_SIZES.find((s) => s.points === points)?.label;
}

/** Names of the user's quest categories and households by id, for questGroup. */
export async function loadQuestGroups(): Promise<Map<string, string>> {
  const [categories, mine] = await Promise.all([tasks.categories(), households.list()]);
  return new Map([...categories.map((c) => [c.id, c.name] as const), ...mine.map((h) => [h.id, h.name] as const)]);
}

/** A quest's category, or for a household quest its household, which has no categories yet (rule H1). */
export function questGroup(task: Task, names: Map<string, string> | undefined): string | undefined {
  const id = task.household_id ?? task.category_id;
  return id ? names?.get(id) : undefined;
}

/** Whether the user may confirm this reported household quest: someone else's, and with the right (rules H5, H6). */
export function mayConfirmQuest(quest: Task, members: Member[], userId: string): boolean {
  return (
    quest.reported_at !== null &&
    quest.done_at === null &&
    quest.assignee_id !== userId &&
    members.some((m) => m.user_id === userId && m.can_confirm)
  );
}

// shortcut: one page of open quests per household; page them once a board grows past 500.
export const BOARD_OPEN_LIMIT = 500;

/** How many reported household quests wait for the user to confirm them, over all their households. */
export async function countQuestsToConfirm(): Promise<number> {
  const [mine, me] = await Promise.all([households.list(), auth.me()]);
  const counts = await Promise.all(
    mine.map(async (h) => {
      const [members, open] = await Promise.all([
        households.members(h.id),
        households.quests.list(h.id, BOARD_OPEN_LIMIT, 0, "open"),
      ]);
      return open.filter((q) => mayConfirmQuest(q, members, me.user_id)).length;
    }),
  );
  return counts.reduce((sum, n) => sum + n, 0);
}

/**
 * The line under a quest's title: size, progress of its steps, category (or household) and
 * due date, whatever is set, "Waiting for confirmation" for a reported
 * household quest (rule H5), and "Today" for a quest on Today outside the
 * Today screen (`markToday`). The due date is neutral on purpose: no "overdue", no red (concept of
 * the task module: reward, never punish).
 */
export function questDetails(task: Task, categoryName: string | undefined, now: string, markToday = true): string {
  const parts: string[] = [];
  const size = sizeLabel(task.points);
  if (size) {
    parts.push(size);
  }
  if (task.subtask_count > 0) {
    parts.push(stepProgress(task));
  }
  if (categoryName) {
    parts.push(categoryName);
  }
  if (task.reported_at && !task.done_at) {
    parts.push("Waiting for confirmation");
  }
  if (markToday && task.focus_date === now && !task.done_at) {
    parts.push("Today");
  }
  if (task.due_on && !task.done_at) {
    parts.push(`Due ${dayText(task.due_on, now)}`);
  }
  if (task.done_at) {
    parts.push(`Done ${dayText(localDay(task.done_at), now)}`);
  }
  return parts.join(" · ");
}

/** How many of a quest's steps (subtasks) are done, e.g. "2/5 steps". */
export function stepProgress(task: Task): string {
  return `${task.subtasks_done}/${task.subtask_count} steps`;
}

/** The sizes a warden's step can get (rule Q18). */
export const STEP_SIZES = QUEST_SIZES.slice(0, 3);

/** The local day of a timestamp from the server (UTC), as YYYY-MM-DD. */
function localDay(timestamp: string): string {
  const d = new Date(timestamp);
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}-${String(d.getDate()).padStart(2, "0")}`;
}

function dayText(date: string, now: string): string {
  const heading = dayHeading(date, now);
  // "Today" and "Yesterday" read well in a sentence; other days as a date.
  return heading === "Today" || heading === "Yesterday" ? heading.toLowerCase() : formatDate(date);
}

/** What the "+" sheet captures. */
export type CaptureType = "expense" | "quest" | "item";

const CAPTURE_KEY = "capture-type";

/** The type captured last on this device; the "+" sheet starts with it outside a module. */
export function lastCaptureType(): CaptureType {
  const stored = readDeviceValue(CAPTURE_KEY);
  return stored === "quest" || stored === "item" ? stored : "expense";
}

export function storeCaptureType(type: CaptureType): void {
  storeDeviceValue(CAPTURE_KEY, type);
}
