import type { Routine } from "@/api/types";

/** Monday first, numbered like the API (1 Monday to 7 Sunday). */
export const WEEKDAYS = ["Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun"].map((label, index) => ({
  day: index + 1,
  label,
}));

/** When a routine comes back, e.g. "Every day" or "Mon, Thu · every other week". */
export function describeRhythm(routine: Pick<Routine, "weekdays" | "every_other_week">): string {
  const days =
    routine.weekdays.length === 7
      ? "Every day"
      : WEEKDAYS.filter((w) => routine.weekdays.includes(w.day))
          .map((w) => w.label)
          .join(", ");
  return routine.every_other_week ? `${days} · every other week` : days;
}

/** The short weekday of a YYYY-MM-DD date, e.g. "Tue". */
export function weekdayLabel(date: string): string {
  const [year, month, day] = date.split("-").map(Number);
  // getDay counts from Sunday (0); WEEKDAYS from Monday.
  return WEEKDAYS[(new Date(year, month - 1, day).getDay() + 6) % 7].label;
}
