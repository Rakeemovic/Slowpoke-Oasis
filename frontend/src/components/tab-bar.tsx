import type { BottomTabNavigationOptions } from "expo-router/js-tabs";
import type { LucideIcon } from "lucide-react-native";
import { Platform, type ColorValue } from "react-native";

import type { THEME } from "@/lib/theme";

type Theme = (typeof THEME)["light"];

/** The look of every tab bar in the app, so they all match. */
export function tabBarOptions(theme: Theme): BottomTabNavigationOptions {
  return {
    tabBarActiveTintColor: theme.primary,
    tabBarInactiveTintColor: theme.mutedForeground,
    tabBarStyle: {
      backgroundColor: theme.card,
      borderTopColor: theme.border,
      // On the web there is no safe area below the bar, so it gets room of its own.
      ...Platform.select({ web: { height: 64, paddingTop: 6, paddingBottom: 8 } }),
    },
    tabBarLabelStyle: { fontSize: 12, fontWeight: "600" },
  };
}

/** A tab icon that gets a little bolder when its tab is the open one. */
export function tabIcon(IconComponent: LucideIcon) {
  function TabIcon({ color, focused }: { color: ColorValue; focused: boolean }) {
    return <IconComponent color={String(color)} size={22} strokeWidth={focused ? 2.4 : 2} />;
  }
  return TabIcon;
}

/**
 * On the web, tabs that are not open stay in the page and are only marked
 * `inert`, so their header would still count as visible (to the browser tests
 * and to tools that ignore inert). Their content already hides itself through
 * `Screen`; this hides their header, so exactly one header is on view. Native
 * apps need nothing.
 */
export function showsHeader(focused: boolean): boolean {
  return Platform.OS !== "web" || focused;
}
