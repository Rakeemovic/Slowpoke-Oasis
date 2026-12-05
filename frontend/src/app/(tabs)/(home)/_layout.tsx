import { Stack } from "expo-router";

import { HEADER_OPTIONS } from "@/components/header-options";

/**
 * The Home tab is a stack: the hub, and the modules opened from it (Money with
 * its ledgers, Quests, …). They stay inside the tab, so the bottom bar with
 * "+" stays in view; forms and details open on top of the bar instead.
 */
export default function HomeStackLayout() {
  return (
    <Stack screenOptions={HEADER_OPTIONS}>
      <Stack.Screen name="index" options={{ title: "Home" }} />
      <Stack.Screen name="money" options={{ title: "Money" }} />
      <Stack.Screen name="ledgers/[ledgerId]/(tabs)" options={{ title: "Money" }} />
    </Stack>
  );
}
