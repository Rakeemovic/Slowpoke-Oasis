import { router } from "expo-router";
import { Check, ChevronDown, Settings2, User, Users } from "lucide-react-native";
import { useState } from "react";
import { Pressable } from "react-native";

import { BottomSheet } from "@/components/bottom-sheet";
import { ListRow, ListSection } from "@/components/list";
import { Icon } from "@/components/ui/icon";
import { Text } from "@/components/ui/text";
import { MAIN_HUE, hueFor, moduleHue } from "@/lib/hues";
import type { OpenList, ShoppingScope } from "@/lib/shopping";

/**
 * The open list's name as a button; it opens a sheet with the active lists of
 * every scope (households first, then the personal ones) to switch to another
 * one, and a way to manage them. Works like the ledger switch in Money.
 */
export function ShoppingListSwitch({
  open,
  scopes,
  onPick,
}: {
  open: OpenList;
  scopes: ShoppingScope[];
  onPick: (listId: string) => void;
}) {
  const [shown, setShown] = useState(false);
  const name = open.list.name;

  return (
    <>
      <Pressable
        role="button"
        aria-label={`${name}, ${open.scopeName}, switch list`}
        onPress={() => setShown(true)}
        className="h-11 flex-row items-center gap-1.5 self-start rounded-full px-2 active:bg-accent web:hover:bg-accent/50">
        <Text className="font-display text-xl" numberOfLines={1}>
          {name}
        </Text>
        <Text variant="muted" numberOfLines={1}>
          {open.scopeName}
        </Text>
        <Icon as={ChevronDown} size={20} className="text-muted-foreground" />
      </Pressable>
      <BottomSheet open={shown} onClose={() => setShown(false)} title="Switch list">
        {scopes.map((scope) => (
          <ListSection key={scope.householdId ?? "personal"} title={scope.name}>
            {scope.lists
              .filter((l) => !l.archived)
              .map((list) => (
                <ListRow
                  key={list.id}
                  icon={scope.householdId ? Users : User}
                  hue={scope.householdId ? hueFor(scope.householdId) : MAIN_HUE}
                  title={<Text className="font-heading text-base">{list.name}</Text>}
                  subtitle={list.is_default ? "Default list" : undefined}
                  label={`${list.name}, ${scope.name}`}
                  trailing={list.id === open.list.id ? <Icon as={Check} size={18} className="text-primary" /> : undefined}
                  onPress={() => {
                    setShown(false);
                    onPick(list.id);
                  }}
                />
              ))}
          </ListSection>
        ))}
        <ListSection>
          <ListRow
            icon={Settings2}
            hue={moduleHue("shopping")}
            title="Manage lists"
            role="link"
            chevron
            onPress={() => {
              setShown(false);
              router.push("/shopping/lists");
            }}
          />
        </ListSection>
      </BottomSheet>
    </>
  );
}
