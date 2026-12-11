import { router, Stack } from "expo-router";
import { Search, ShoppingBasket, Swords, TreePalm, Wallet } from "lucide-react-native";
import { Pressable, View } from "react-native";

import { auth, ledgers, tasks } from "@/api/endpoints";
import { HeaderActions } from "@/components/header-actions";
import { ModuleTile } from "@/components/module-tile";
import { Screen } from "@/components/screen";
import { Icon } from "@/components/ui/icon";
import { Skeleton } from "@/components/ui/skeleton";
import { Text } from "@/components/ui/text";
import { useLoader } from "@/hooks/use-loader";
import { floorText } from "@/lib/coins";
import { today } from "@/lib/dates";
import { useLexicon } from "@/lib/lexicon";
import { formatCents } from "@/lib/money";

/**
 * Home is a hub: a search field and one tile per module. The tiles are the
 * way into each module, so the hub stays short and never turns into a feed.
 */
export default function HomeScreen() {
  const { t } = useLexicon();
  return (
    <Screen>
      <Stack.Screen options={{ headerRight: () => <HeaderActions /> }} />
      <SearchField />
      <View className="gap-3">
        <View className="flex-row gap-3">
          <MoneyTile />
          <QuestsTile />
        </View>
        <View className="flex-row gap-3">
          <ModuleTile module="shopping" icon={ShoppingBasket} name={t("market")} detail="Shared shopping lists" href="/shopping" />
          <ModuleTile module="oasis" icon={TreePalm} name={t("oasis")} detail={t("teahouse")} href="/oasis" />
        </View>
      </View>
    </Screen>
  );
}

/** The Quests tile shows the coins and the floor reached so far (rules G5, G6). */
function QuestsTile() {
  const { t } = useLexicon();
  const { data, loading } = useLoader(tasks.coins);
  const value =
    loading && data === undefined ? <Skeleton className="h-7 w-20" /> : data && `${data.balance} ${t("coins").toLowerCase()}`;
  const detail = data ? floorText(data.level, data.layer, t) : "Today and backlog";
  return <ModuleTile module="quests" icon={Swords} name={t("quests")} value={value} detail={detail} href="/quests" />;
}

/** Looks like a search field, but only leads to the Search tab, where the typing happens. */
function SearchField() {
  return (
    <Pressable
      role="button"
      aria-label="Search bookings"
      onPress={() => router.navigate("/search")}
      className="h-12 flex-row items-center gap-2.5 rounded-xl border border-border bg-card px-4 active:bg-accent web:hover:bg-accent/50">
      <Icon as={Search} size={18} className="text-muted-foreground" />
      <Text variant="muted">Search bookings…</Text>
    </Pressable>
  );
}

// Defined outside the component, so it is stable without useCallback.
async function loadSafeToSpend() {
  const me = await auth.me();
  return me.personal_ledger_id ? ledgers.safeToSpend(me.personal_ledger_id, today()) : null;
}

/** The Money tile glances at what the personal ledger can spend today (rule L8). */
function MoneyTile() {
  const { data, loading } = useLoader(loadSafeToSpend);
  let value;
  let detail = "Your ledgers and households";
  if (loading && data === undefined) {
    value = <Skeleton className="h-7 w-20" />;
  } else if (data && data.amount_cents < 0) {
    value = "Over-planned";
    detail = "Have a look at your budget";
  } else if (data) {
    value = formatCents(data.per_day_cents);
    detail = "safe to spend today";
  }
  return <ModuleTile module="money" icon={Wallet} name="Money" value={value} detail={detail} href="/money" />;
}
