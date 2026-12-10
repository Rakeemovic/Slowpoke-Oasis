import { readDeviceValue, storeDeviceValue } from "@/lib/device-storage";

/**
 * The visual focus timer (decided 10.12.2026 in #58). One timer at a time,
 * kept on this device only: its end time is stored, so the timer survives
 * leaving or closing the app, and nothing reaches the server (no history,
 * no coins for the timer itself).
 */
export interface FocusTimer {
  questId: string;
  /** Milliseconds since the epoch, like Date.now(). */
  startedAt: number;
  endsAt: number;
}

/** The lengths the slider snaps to: every minute up to 10, then every 5 up to 120. */
export const FOCUS_STOPS: number[] = [
  ...Array.from({ length: 10 }, (_, i) => i + 1),
  ...Array.from({ length: 22 }, (_, i) => 15 + i * 5),
];

export const DEFAULT_FOCUS_MINUTES = 10;

const KEY = "focus-timer";

export function readFocus(): FocusTimer | null {
  const [questId, startedAt, endsAt] = (readDeviceValue(KEY) ?? "").split("|");
  const start = Number(startedAt);
  const end = Number(endsAt);
  return questId && start > 0 && end > start ? { questId, startedAt: start, endsAt: end } : null;
}

/** Starts a timer for the quest, replacing any other one. */
export function startFocus(questId: string, minutes: number): FocusTimer {
  const startedAt = Date.now();
  const timer = { questId, startedAt, endsAt: startedAt + minutes * 60_000 };
  storeDeviceValue(KEY, `${timer.questId}|${timer.startedAt}|${timer.endsAt}`);
  return timer;
}

export function stopFocus(): void {
  storeDeviceValue(KEY, "");
}

/** Whether a timer runs for this quest right now. */
export function isFocusing(questId: string): boolean {
  const timer = readFocus();
  return timer?.questId === questId && timer.endsAt > Date.now();
}

/** The timer's length in whole minutes. */
export function focusMinutes(timer: FocusTimer): number {
  return Math.round((timer.endsAt - timer.startedAt) / 60_000);
}

/** "1 min", "25 min". */
export function minutesText(minutes: number): string {
  return `${minutes} min`;
}
