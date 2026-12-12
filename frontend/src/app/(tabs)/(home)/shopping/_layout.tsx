import { Stack, Tabs } from "expo-router";

import { HeaderActions } from "@/components/header-actions";
import { ModulePills } from "@/components/module-pills";
import { useLexicon } from "@/lib/lexicon";

/**
 * The Shopping module. Its parts are pills at the top like in Money: the
 * list (or shopping mode during a trip), the catalog of articles and
 * products, the pantry and the recipes. Items, articles and products open on top with a back button.
 */
export default function ShoppingLayout() {
  const { t } = useLexicon();
  return (
    <>
      <Stack.Screen options={{ title: t("market"), headerRight: () => <HeaderActions /> }} />
      <Tabs
        tabBar={(props) => <ModulePills module="shopping" {...props} />}
        screenOptions={{ headerShown: false, tabBarPosition: "top" }}>
        <Tabs.Screen name="index" options={{ title: "List" }} />
        <Tabs.Screen name="catalog" options={{ title: "Catalog" }} />
        <Tabs.Screen name="pantry" options={{ title: "Pantry" }} />
        <Tabs.Screen name="recipes" options={{ title: "Recipes" }} />
      </Tabs>
    </>
  );
}
