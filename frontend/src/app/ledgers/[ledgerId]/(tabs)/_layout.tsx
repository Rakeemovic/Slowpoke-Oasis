import { router, Stack, Tabs, useLocalSearchParams } from "expo-router";
import { useEffect, useMemo } from "react";
import { View } from "react-native";

import { HeaderActions } from "@/components/header-actions";
import { LedgerSwitch } from "@/components/ledger-switch";
import { ModulePills } from "@/components/module-pills";
import { useLoader } from "@/hooks/use-loader";
import { ledgerParams, storeLastLedger } from "@/lib/last-ledger";
import { LedgerProvider, type OpenLedger } from "@/lib/ledger-context";
import { loadMyLedgers, type LedgerSummary } from "@/lib/ledgers";

/** The route of each part, to open the same part of another ledger. */
const PART_PATHS = {
  index: "/ledgers/[ledgerId]",
  budget: "/ledgers/[ledgerId]/budget",
  pots: "/ledgers/[ledgerId]/pots",
  more: "/ledgers/[ledgerId]/more",
} as const satisfies Record<string, string>;

/**
 * A ledger is split into four parts: what happens now (overview), the plan
 * (budget), the money set aside (pots) and everything else (more). Pills at
 * the top keep them one tap away; the bar at the bottom belongs to the whole
 * app. Screens below them (a form, a pot) open on top with a back button.
 * Above the pills, the ledger's name switches to another ledger; the open
 * part stays.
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

  // Money opens this ledger next time on this device.
  useEffect(() => storeLastLedger(ledger.ledgerId), [ledger.ledgerId]);

  function switchTo(other: LedgerSummary, part: string) {
    // Opens the same part of the other ledger in place of this one, so the
    // open pill stays and "back" still leads home. (router.setParams would
    // change the ledger of the open part only, not of the other parts.)
    router.replace({ pathname: PART_PATHS[part as keyof typeof PART_PATHS] ?? "/ledgers/[ledgerId]", params: ledgerParams(other) });
  }

  return (
    <LedgerProvider value={ledger}>
      <Stack.Screen options={{ title: "Money", headerRight: () => <HeaderActions /> }} />
      <Tabs
        tabBar={(props) => (
          <View className="bg-background">
            <View className="w-full max-w-xl self-center px-2 pt-2">
              <LedgerSwitch
                name={ledger.name}
                openId={ledger.ledgerId}
                ledgers={data}
                onPick={(other) => switchTo(other, props.state.routes[props.state.index].name)}
              />
            </View>
            <ModulePills module="money" {...props} />
          </View>
        )}
        screenOptions={{ headerShown: false, tabBarPosition: "top" }}>
        <Tabs.Screen name="index" options={{ title: "Overview" }} />
        <Tabs.Screen name="budget" options={{ title: "Budget" }} />
        <Tabs.Screen name="pots" options={{ title: "Pots" }} />
        <Tabs.Screen name="more" options={{ title: "More" }} />
      </Tabs>
    </LedgerProvider>
  );
}
