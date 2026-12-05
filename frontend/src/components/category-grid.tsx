import { Plus, type LucideIcon } from "lucide-react-native";
import { Pressable, View } from "react-native";

import { Icon } from "@/components/ui/icon";
import { Text } from "@/components/ui/text";
import type { Hue } from "@/lib/hues";
import { cn } from "@/lib/utils";

export interface CategoryTile {
  id: string;
  label: string;
  icon: LucideIcon;
  hue: Hue;
}

/**
 * The categories of a booking as a grid of icon tiles, four to a row, so the
 * usual ones are found by their face rather than read. The chosen tile gets a
 * ring and bold text, so the choice does not depend on colour alone.
 * `onAdd` adds a last tile "New category".
 */
export function CategoryGrid({
  tiles,
  selected,
  onSelect,
  onAdd,
  emptyText,
}: {
  tiles: CategoryTile[];
  selected?: string;
  onSelect: (id: string) => void;
  onAdd?: () => void;
  emptyText: string;
}) {
  return (
    <View className="gap-2">
      {tiles.length === 0 && <Text variant="muted">{emptyText}</Text>}
      <View className="-mx-1 flex-row flex-wrap">
        {tiles.map((tile) => (
          <Tile
            key={tile.id}
            label={tile.label}
            icon={tile.icon}
            hue={tile.hue}
            chosen={tile.id === selected}
            onPress={() => onSelect(tile.id)}
          />
        ))}
        {onAdd && <Tile label="New category" icon={Plus} onPress={onAdd} />}
      </View>
    </View>
  );
}

function Tile({
  label,
  icon,
  hue,
  chosen = false,
  onPress,
}: {
  label: string;
  icon: LucideIcon;
  hue?: Hue;
  chosen?: boolean;
  onPress: () => void;
}) {
  return (
    <Pressable
      role="button"
      aria-label={label}
      aria-selected={chosen}
      onPress={onPress}
      className="w-1/4 items-center gap-1 rounded-xl px-1 py-1.5 active:bg-accent web:hover:bg-accent/50">
      {/* The ring is there in both states (transparent when not chosen), see KindButton. */}
      <View
        className={cn(
          "h-12 w-12 items-center justify-center rounded-2xl border-2",
          hue ? hue.tile : "border-dashed border-border",
          hue && (chosen ? "border-foreground" : "border-transparent"),
        )}>
        <Icon as={icon} size={22} className={hue ? hue.icon : "text-muted-foreground"} />
      </View>
      <Text className={cn("text-center text-xs", chosen ? "font-semibold" : "text-muted-foreground")} numberOfLines={1}>
        {label}
      </Text>
    </Pressable>
  );
}
