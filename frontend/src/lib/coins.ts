import type { TermKey } from "@/lib/lexicon";

/**
 * The toast after checking something off: what is done, plus the coins it
 * paid, e.g. "Quest done · +3 coins". Nothing is added when it paid nothing,
 * e.g. because it had paid before (rule G4).
 */
export function doneMessage(done: string, coins: number, t: (key: TermKey) => string): string {
  return coins > 0 ? `${done} · +${coins} ${t("coins").toLowerCase()}` : done;
}
