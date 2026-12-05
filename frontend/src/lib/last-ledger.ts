import { readDeviceValue, storeDeviceValue } from "@/lib/device-storage";
import type { LedgerSummary } from "@/lib/ledgers";

// Money opens the ledger used last on this device. It is a convenience of the
// device, like the colour scheme, so it is not stored on the server.
const KEY = "last-ledger";

export function storeLastLedger(ledgerId: string): void {
  storeDeviceValue(KEY, ledgerId);
}

/**
 * The ledger Money opens: the one used last on this device, as long as the
 * user still has it (it may be a household they left, or another account's),
 * else the personal ledger, which the list puts first.
 */
export function ledgerToOpen(ledgers: LedgerSummary[]): LedgerSummary | undefined {
  const last = readDeviceValue(KEY);
  return ledgers.find((l) => l.id === last) ?? ledgers[0];
}

/** Route parameters that open a ledger with its name shown at once. */
export function ledgerParams(ledger: LedgerSummary) {
  return {
    ledgerId: ledger.id,
    name: ledger.name,
    kind: ledger.kind,
    // Route params are strings, so a missing household ID is left out entirely.
    ...(ledger.householdId && { householdId: ledger.householdId }),
  };
}
