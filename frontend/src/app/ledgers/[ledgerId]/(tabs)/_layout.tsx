import { Stack, Tabs, useLocalSearchParams } from "expo-router";
import { useMemo } from "react";

import { HeaderActions } from "@/components/header-actions";
import { ModulePills } from "@/components/module-pills";
import { useLoader } from "@/hooks/use-loader";
import { LedgerProvider, type OpenLedger } from "@/lib/ledger-context";
import { loadMyLedgers } from "@/lib/ledgers";

/**
 * A ledger is split into four parts: what happens now (overview), the plan
 * (budget), the money set aside (pots) and everything else (more). Pills at
 * the top keep them one tap away; the bar at the bottom belongs to the whole
 * app. Screens below them (a form, a pot) open on top with a back button.
 */
export default function LedgerTabsLayout() {
  const params = useLocalSearchParams<{ ledgerId: string; name?: string; kind?: string; householdId?: string }>();
  const { data } = useLoader(loadMyLedgers);
  const found = data?.find((l) => l.id === params.ledgerId);

  const ledger = useMemo<OpenLedger>(
    () => ({
      ledgerId: params.ledgerId,
      // The parameters show the name at once; the loaded list fills in what they lack after a reload.
      name: found?.name ?? params.name ?? "Ledger",
      kind: found?.kind ?? (params.kind === "personal" || params.kind === "household" ? params.kind : undefined),
      householdId: found?.householdId ?? params.householdId,
      isOwner: found?.isOwner,
    }),
    [found, params.ledgerId, params.name, params.kind, params.householdId],
  );

  return (
    <LedgerProvider value={ledger}>
      <Stack.Screen options={{ title: ledger.name, headerRight: () => <HeaderActions /> }} />
      <Tabs
        tabBar={(props) => <ModulePills module="money" {...props} />}
        screenOptions={{ headerShown: false, tabBarPosition: "top" }}>
        <Tabs.Screen name="index" options={{ title: "Overview" }} />
        <Tabs.Screen name="budget" options={{ title: "Budget" }} />
        <Tabs.Screen name="pots" options={{ title: "Pots" }} />
        <Tabs.Screen name="more" options={{ title: "More" }} />
      </Tabs>
    </LedgerProvider>
  );
}
