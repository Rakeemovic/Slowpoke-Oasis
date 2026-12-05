import { Stack } from "expo-router";
import type { LucideIcon } from "lucide-react-native";

import { EmptyState } from "@/components/empty-state";
import { Screen } from "@/components/screen";
import { moduleHue, type AppModule } from "@/lib/hues";

/**
 * The screen of a module that is not built yet: its name as the title and a
 * short note on what it will hold, so a tile on the hub never leads nowhere.
 */
export function ModulePlaceholder({
  module,
  icon,
  title,
  text,
}: {
  module: AppModule;
  icon: LucideIcon;
  title: string;
  text: string;
}) {
  return (
    <Screen>
      <Stack.Screen options={{ title }} />
      <EmptyState icon={icon} hue={moduleHue(module)} title="Coming soon" text={text} />
    </Screen>
  );
}
