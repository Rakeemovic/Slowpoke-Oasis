import { toast } from "sonner-native";

import type { Attribute, Paid } from "@/api/types";
import type { TermKey } from "@/lib/lexicon";

type Translate = (key: TermKey) => string;

/**
 * The toast after checking something off: what is done, plus the coins it
 * paid, e.g. "Quest done · +3 coins", and the streak bonus within them
 * (rule Q30). Nothing is added when it paid nothing, e.g. because it had paid
 * before (rule G4).
 */
export function doneMessage(done: string, paid: Paid, t: Translate): string {
  if (paid.coins <= 0) {
    return done;
  }
  const bonus = paid.streak_bonus ? ` (incl. ${paid.streak_bonus} streak bonus)` : "";
  return `${done} · +${paid.coins} ${t("coins").toLowerCase()}${bonus}`;
}

/** Celebrates a new floor, if the coins just paid reached one (rule G6). */
export function celebrateLevel(paid: Paid, t: Translate): void {
  if (paid.level_reached) {
    toast.success(`${t("floor")} ${paid.level_reached} reached!`);
  }
}

/** The floor and its layer, e.g. "Floor 3 · Sand Vaults" ("Level 3 · Stage 1" in neutral mode). */
export function floorText(level: number, layer: number, t: Translate): string {
  return `${t("floor")} ${level} · ${t(layerKey(layer))}`;
}

/** The guild card of a layer: Copper, Silver, Gold, Mithril, Stars. */
export function cardName(layer: number, t: Translate): string {
  return t(`card${layerNumber(layer)}`);
}

/** The attributes in the order of the character sheet. */
export const ATTRIBUTES: Attribute[] = ["strength", "dexterity", "constitution", "intelligence", "wisdom", "charisma"];

function layerKey(layer: number): TermKey {
  return `layer${layerNumber(layer)}`;
}

function layerNumber(layer: number): 1 | 2 | 3 | 4 | 5 {
  return Math.min(5, Math.max(1, layer)) as 1 | 2 | 3 | 4 | 5;
}
