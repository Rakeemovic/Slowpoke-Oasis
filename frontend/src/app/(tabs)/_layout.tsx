import { Tabs, useSegments } from "expo-router";
import { CircleUser, House, ListChecks, Search } from "lucide-react-native";
import { useColorScheme } from "nativewind";
import { useState } from "react";

import { AddTabButton } from "@/components/add-tab-button";
import { CaptureSheet } from "@/components/capture-sheet";
import { showsHeader, tabBarOptions, tabIcon } from "@/components/tab-bar";
import { ThemeToggle } from "@/components/theme-toggle";
import { THEME } from "@/lib/theme";

/**
 * The frame of the signed-in app: one bottom bar for everything, with the
 * "+" in the middle and two places on each side. Screens of a module (a
 * ledger, a form) open on top of it with a back button.
 */
export default function AppTabsLayout() {
  const [capturing, setCapturing] = useState(false);
  const { colorScheme } = useColorScheme();
  const theme = THEME[colorScheme === "light" ? "light" : "dark"];
  // The open tab, from the address ("/me" → "me", "/" → "index"). Reading it
  // here re-renders the layout on every switch, so the header options follow.
  const segments: string[] = useSegments();
  const openTab = segments[1] ?? "index";

  return (
    <>
      <Tabs
        screenOptions={({ route }) => ({
          ...tabBarOptions(theme),
          headerShown: showsHeader(route.name === openTab),
          // The same flat header as the screens on top of the bar.
          headerShadowVisible: false,
          headerTitleStyle: { fontFamily: "Nunito_800ExtraBold" },
          headerRight: () => <ThemeToggle />,
        })}>
        <Tabs.Screen name="index" options={{ title: "Home", tabBarIcon: tabIcon(House) }} />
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
