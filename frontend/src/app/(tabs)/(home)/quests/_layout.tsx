import { Stack, Tabs } from "expo-router";

import { HeaderActions } from "@/components/header-actions";
import { ModulePills } from "@/components/module-pills";
import { useLexicon } from "@/lib/lexicon";

/**
 * The Quests module. Its parts are pills at the top like in Money: Today,
 * the quests picked for the day, the backlog with every quest, the routines
 * that bring quests back on fixed weekdays, the household board (guild), and the character sheet with floor, coins and attributes. Opening a
 * quest to edit it goes on top with a back button.
 */
export default function QuestsLayout() {
  const { t } = useLexicon();
  return (
    <>
      <Stack.Screen options={{ title: t("quests"), headerRight: () => <HeaderActions /> }} />
      <Tabs
        tabBar={(props) => <ModulePills module="quests" {...props} />}
        screenOptions={{ headerShown: false, tabBarPosition: "top" }}>
        <Tabs.Screen name="index" options={{ title: "Today" }} />
        <Tabs.Screen name="backlog" options={{ title: "Backlog" }} />
        <Tabs.Screen name="routines" options={{ title: "Routines" }} />
        <Tabs.Screen name="guild" options={{ title: t("guild") }} />
        <Tabs.Screen name="character" options={{ title: t("character") }} />
      </Tabs>
    </>
  );
}
