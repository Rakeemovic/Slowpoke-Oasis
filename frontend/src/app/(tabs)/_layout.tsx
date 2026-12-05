import { Tabs, useSegments } from "expo-router";
import { CircleUser, House, ListChecks, Search } from "lucide-react-native";
import { useColorScheme } from "nativewind";
import { useState } from "react";

import { AddTabButton } from "@/components/add-tab-button";
import { CaptureSheet } from "@/components/capture-sheet";
import { showsHeader, tabBarOptions, tabIcon } from "@/components/tab-bar";
import { HEADER_OPTIONS } from "@/components/header-options";
import { THEME } from "@/lib/theme";

/**
 * The frame of the signed-in app: one bottom bar for everything, with the
 * "+" in the middle and two places on each side. Home holds the modules in
 * its own stack, so the bar stays in view there; forms and details open on
 * top of it with a back button.
 */
export default function AppTabsLayout() {
  const [capturing, setCapturing] = useState(false);
  const { colorScheme } = useColorScheme();
  const theme = THEME[colorScheme === "light" ? "light" : "dark"];
  // The open tab, from the address ("/me" → "me", "/" or "/ledgers/…" →
  // "(home)"). Reading it here re-renders the layout on every switch, so the
  // header options follow.
  const segments: string[] = useSegments();
  const openTab = segments[1] ?? "(home)";

  return (
    <>
      <Tabs
        screenOptions={({ route }) => ({
          ...tabBarOptions(theme),
          ...HEADER_OPTIONS,
          headerShown: showsHeader(route.name === openTab),
        })}>
        {/* Home brings its own stack and headers. */}
        <Tabs.Screen name="(home)" options={{ title: "Home", tabBarIcon: tabIcon(House), headerShown: false }} />
        <Tabs.Screen name="lists" options={{ title: "Lists", tabBarIcon: tabIcon(ListChecks) }} />
        <Tabs.Screen
          name="add"
          options={{ title: "Add", tabBarButton: () => <AddTabButton onPress={() => setCapturing(true)} /> }}
        />
        <Tabs.Screen name="search" options={{ title: "Search", tabBarIcon: tabIcon(Search) }} />
        <Tabs.Screen name="me" options={{ title: "Me", tabBarIcon: tabIcon(CircleUser) }} />
      </Tabs>
      <CaptureSheet open={capturing} onClose={() => setCapturing(false)} />
    </>
  );
}
