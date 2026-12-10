import { toast } from "sonner-native";

import type { Paid } from "@/api/types";
import type { TermKey } from "@/lib/lexicon";

type Translate = (key: TermKey) => string;

/**
 * The toast after checking something off: what is done, plus the coins it
 * paid, e.g. "Quest done · +3 coins". Nothing is added when it paid nothing,
 * e.g. because it had paid before (rule G4).
 */
export function doneMessage(done: string, paid: Paid, t: Translate): string {
  return paid.coins > 0 ? `${done} · +${paid.coins} ${t("coins").toLowerCase()}` : done;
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

function layerKey(layer: number): TermKey {
  return layer <= 1 ? "layer1" : layer === 2 ? "layer2" : layer === 3 ? "layer3" : layer === 4 ? "layer4" : "layer5";
}
