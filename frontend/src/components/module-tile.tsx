import { Link, type Href } from "expo-router";
import { ChevronRight, type LucideIcon } from "lucide-react-native";
import type { ReactNode } from "react";
import { Pressable, View } from "react-native";

import { Icon } from "@/components/ui/icon";
import { Text } from "@/components/ui/text";
import { moduleHue, type AppModule } from "@/lib/hues";
import { cn } from "@/lib/utils";

/**
 * A large tile on the home hub that opens a module. It wears the module's
 * colour ("colour = place"), so the module looks the same from the first tap
 * on. `value` is a short glance at the module, such as what is safe to spend
 * today; `detail` says what the value means, or what the module will hold.
 */
export function ModuleTile({
  module,
  icon,
  name,
  value,
  detail,
  href,
}: {
  module: AppModule;
  icon: LucideIcon;
  name: string;
  value?: ReactNode;
  detail: string;
  href: Href;
}) {
  const hue = moduleHue(module);
  return (
    <Link href={href} asChild>
      <Pressable
        role="link"
        className={cn(
          "min-h-36 flex-1 gap-1.5 rounded-2xl border p-3.5 active:opacity-80 web:hover:opacity-90",
          hue.tile,
          hue.border,
        )}>
        <View className="flex-row items-center justify-between">
          <View aria-hidden className="h-9 w-9 items-center justify-center rounded-xl bg-card">
            <Icon as={icon} size={20} className={hue.icon} />
          </View>
          <Icon as={ChevronRight} size={16} className={hue.icon} />
        </View>
        <Text className={cn("mt-auto text-sm font-semibold", hue.icon)}>{name}</Text>
        {typeof value === "string" ? <Text className={cn("font-display text-xl", hue.icon)}>{value}</Text> : value}
        <Text variant="muted" className="text-xs" numberOfLines={2}>
          {detail}
        </Text>
      </Pressable>
    </Link>
  );
}
