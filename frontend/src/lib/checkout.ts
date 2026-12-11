import type { CartItem } from "@/api/types";

/**
 * The checkout computed in the app while the shopper types, mirroring the
 * backend's `settle` (rules B5, B6). The backend checks everything again when
 * the trip is finished.
 */

/** What the shopper set for an item; empty strings keep the default. */
export interface ItemChoice {
  paidCents: number | null;
  categoryId: string;
  spontaneous: boolean;
  priceFromNowOn: boolean;
  addToCatalog: boolean;
}

export type ReceiptMode = "single" | "split";

export interface ReceiptChoice {
  mode: ReceiptMode;
  /** single: the one total; null without a receipt total. */
  total: number | null;
  /** single: the difference per ledger instead of the proportional split; null = spread. */
  ledgerDifferences: Record<string, number> | null;
  /** split: the total per ledger. */
  totals: Record<string, number | null>;
  /** split: the booking key that takes the ledger's whole difference; absent = spread. */
  targets: Record<string, string>;
}

export interface Booking {
  key: string;
  ledgerId: string;
  categoryId: string;
  spontaneous: boolean;
  itemsCents: number;
  differenceCents: number;
}

export interface LedgerSum {
  ledgerId: string;
  itemsCents: number;
  /** null without a receipt total for this ledger. */
  totalCents: number | null;
  differenceCents: number;
}

export interface Settlement {
  bookings: Booking[];
  ledgers: LedgerSum[];
  itemsCents: number;
  /** The single receipt's difference, or the sum of the split ones. */
  differenceCents: number;
  /** Why it cannot be booked yet. */
  problem?: string;
}

export const bookingKey = (categoryId: string, spontaneous: boolean) => `${categoryId}|${spontaneous ? 1 : 0}`;

/** The shopper's choice for an item, starting from its defaults (B4). */
export function defaultChoice(item: CartItem): ItemChoice {
  return {
    paidCents: item.estimate_cents,
    categoryId: item.category_id ?? "",
    spontaneous: item.spontaneous,
    priceFromNowOn: false,
    addToCatalog: false,
  };
}

/** Groups the items into bookings and spreads each receipt difference over them (B5, B6). */
export function settle(items: CartItem[], choices: Record<string, ItemChoice>, receipt: ReceiptChoice): Settlement {
  const bookings: Booking[] = [];
  const ledgers: LedgerSum[] = [];
  let problem: string | undefined;
  for (const item of items) {
    const choice = choices[item.item_id];
    if (!choice.paidCents) {
      problem ??= `Enter what ${item.name} cost.`;
    }
    if (!choice.categoryId) {
      problem ??= `Choose a category for ${item.name}.`;
    }
    const paid = choice.paidCents ?? 0;
    const key = bookingKey(choice.categoryId, choice.spontaneous);
    let booking = bookings.find((b) => b.ledgerId === item.ledger_id && b.key === key);
    if (!booking) {
      booking = {
        key,
        ledgerId: item.ledger_id,
        categoryId: choice.categoryId,
        spontaneous: choice.spontaneous,
        itemsCents: 0,
        differenceCents: 0,
      };
      bookings.push(booking);
    }
    booking.itemsCents += paid;
    let ledger = ledgers.find((l) => l.ledgerId === item.ledger_id);
    if (!ledger) {
      ledger = { ledgerId: item.ledger_id, itemsCents: 0, totalCents: null, differenceCents: 0 };
      ledgers.push(ledger);
    }
    ledger.itemsCents += paid;
  }
  const itemsCents = ledgers.reduce((sum, l) => sum + l.itemsCents, 0);

  const spreadInLedger = (ledgerId: string, amount: number) => {
    const own = bookings.filter((b) => b.ledgerId === ledgerId);
    spread(
      amount,
      own.map((b) => b.itemsCents),
    ).forEach((share, i) => (own[i].differenceCents += share));
  };

  let differenceCents = 0;
  if (receipt.mode === "single") {
    if (receipt.total !== null) {
      differenceCents = receipt.total - itemsCents;
      const shares = receipt.ledgerDifferences
        ? ledgers.map((l) => receipt.ledgerDifferences?.[l.ledgerId] ?? 0)
        : spread(
            differenceCents,
            ledgers.map((l) => l.itemsCents),
          );
      if (shares.reduce((a, b) => a + b, 0) !== differenceCents) {
        problem ??= "The differences per ledger must add up to the receipt's difference.";
      }
      ledgers.forEach((l, i) => {
        l.differenceCents = shares[i];
        spreadInLedger(l.ledgerId, shares[i]);
      });
    }
  } else {
    for (const l of ledgers) {
      l.totalCents = receipt.totals[l.ledgerId] ?? null;
      if (l.totalCents === null) {
        continue;
      }
      l.differenceCents = l.totalCents - l.itemsCents;
      differenceCents += l.differenceCents;
      const target = bookings.find((b) => b.ledgerId === l.ledgerId && b.key === receipt.targets[l.ledgerId]);
      if (target) {
        target.differenceCents += l.differenceCents;
      } else {
        spreadInLedger(l.ledgerId, l.differenceCents);
      }
    }
  }
  if (!problem && bookings.some((b) => b.itemsCents + b.differenceCents <= 0)) {
    problem = "The receipt difference would leave a booking at zero or below.";
  }
  return { bookings, ledgers, itemsCents, differenceCents, problem };
}

/**
 * Divides amount over the weights in proportion, to the cent, by the largest
 * remainder; ties go to the larger weight, then the earlier one (B6). BigInt,
 * because amount × weight can pass 2^53.
 */
export function spread(amount: number, weights: number[]): number[] {
  const total = weights.reduce((a, b) => a + b, 0);
  if (amount === 0 || total === 0) {
    return weights.map(() => 0);
  }
  const sign = Math.sign(amount);
  const abs = BigInt(Math.abs(amount));
  const big = BigInt(total);
  const out = weights.map((w) => Number((abs * BigInt(w)) / big));
  const remainders = weights.map((w) => (abs * BigInt(w)) % big);
  let left = Math.abs(amount) - out.reduce((a, b) => a + b, 0);
  const order = weights
    .map((_, i) => i)
    .sort((a, b) =>
      remainders[b] > remainders[a] ? 1 : remainders[b] < remainders[a] ? -1 : weights[b] - weights[a] || a - b,
    );
  for (const i of order) {
    if (left-- <= 0) {
      break;
    }
    out[i]++;
  }
  return out.map((v) => v * sign);
}
