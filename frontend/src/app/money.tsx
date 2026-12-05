import { Redirect } from "expo-router";

import { ErrorMessage } from "@/components/error-message";
import { Screen } from "@/components/screen";
import { Skeleton } from "@/components/ui/skeleton";
import { useLoader } from "@/hooks/use-loader";
import { ledgerParams, ledgerToOpen } from "@/lib/last-ledger";
import { loadMyLedgers } from "@/lib/ledgers";

/**
 * The way into the Money module: it opens the ledger used last on this
 * device, else the personal ledger. The ledger replaces this screen, so
 * "back" leads home; the switch above the pills changes the ledger.
 */
export default function MoneyScreen() {
  // loadMyLedgers is defined outside the component, so it is stable without useCallback.
  const { data, error, reload } = useLoader(loadMyLedgers);
  const ledger = data && ledgerToOpen(data);
  if (ledger) {
    return <Redirect href={{ pathname: "/ledgers/[ledgerId]", params: ledgerParams(ledger) }} />;
  }
  return (
    <Screen>
      {!error && <Skeleton className="h-40 w-full rounded-2xl" />}
      <ErrorMessage message={error} onRetry={reload} />
    </Screen>
  );
}
