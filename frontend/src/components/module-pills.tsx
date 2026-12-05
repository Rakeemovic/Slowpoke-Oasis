import type { BottomTabBarProps } from "expo-router/js-tabs";
import { View } from "react-native";

import { KindButton, Segmented } from "@/components/kind-button";
import { moduleHue, type AppModule } from "@/lib/hues";

/**
 * The parts of a module as pills at the top, in place of a second tab bar:
 * the bar at the bottom belongs to the whole app. Pass it as the `tabBar` of
 * a Tabs navigator with `tabBarPosition: "top"`; the pills switch its tabs
 * the way the tab bar would, and the indicator slides to the open one.
 */
export function ModulePills({
  module,
  state,
  descriptors,
  emitter,
  navigateToTab,
}: BottomTabBarProps & { module: AppModule }) {
  return (
    <View className="bg-background px-4 pt-3">
      <Segmented hue={moduleHue(module)} tabs className="w-full max-w-xl self-center">
        {state.routes.map((route, index) => {
          const open = index === state.index;
          return (
            <KindButton
              key={route.key}
              label={descriptors[route.key].options.title ?? route.name}
              active={open}
              onPress={() => {
                // Like the tab bar: screens may react to the press, e.g. scroll to the top.
                const event = emitter.emit({ type: "tabPress", target: route.key, canPreventDefault: true });
                if (!open && !event.defaultPrevented) {
                  navigateToTab(route.key);
                }
              }}
            />
          );
        })}
      </Segmented>
    </View>
  );
}
