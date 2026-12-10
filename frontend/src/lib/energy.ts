import { useState } from "react";

import { readDeviceValue, storeDeviceValue } from "@/lib/device-storage";

/**
 * The energy check-in of the day (decided 05.12.2026 in #51). The user picks
 * it on Today; nothing is inferred. It only sorts the backlog when picking
 * quests, it never hides one for good, and the limit of three open main
 * quests stays the same at every level.
 */
export type Energy = "low" | "normal" | "high";

export const ENERGY_LEVELS: { value: Energy; label: string }[] = [
  { value: "low", label: "Low" },
  { value: "normal", label: "Normal" },
  { value: "high", label: "High" },
];

/** The largest size (in points) suggested per level: Low XS–S, Normal up to L, High everything. */
const MAX_POINTS: Record<Energy, number> = { low: 2, normal: 5, high: Infinity };

/** Whether a quest of this size suits the energy. Without a level or a size, every quest does. */
export function fitsEnergy(points: number | undefined, energy: Energy | null): boolean {
  return energy === null || points === undefined || points <= MAX_POINTS[energy];
}

// Only today's answer is kept, on this device and with its date, so how the
// user feels never reaches the server and there is no history. A stored
// answer of another day counts as no answer: the choice resets at midnight.
const KEY = "energy";

function readEnergy(date: string): Energy | null {
  const [day, level] = (readDeviceValue(KEY) ?? "").split("|");
  return day === date && isEnergy(level) ? level : null;
}

function isEnergy(value: string | undefined): value is Energy {
  return ENERGY_LEVELS.some((l) => l.value === value);
}

/**
 * Today's energy for `date` (the app's today, YYYY-MM-DD) and a setter;
 * `null` clears the choice. A new date reads as no choice.
 */
export function useEnergy(date: string): [Energy | null, (energy: Energy | null) => void] {
  const [choice, setChoice] = useState(() => ({ date, energy: readEnergy(date) }));
  const energy = choice.date === date ? choice.energy : readEnergy(date);
  const set = (next: Energy | null) => {
    storeDeviceValue(KEY, next ? `${date}|${next}` : "");
    setChoice({ date, energy: next });
  };
  return [energy, set];
}
