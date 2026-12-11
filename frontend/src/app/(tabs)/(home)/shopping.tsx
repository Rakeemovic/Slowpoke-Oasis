import { Stack } from "expo-router";
import { ShoppingBasket } from "lucide-react-native";
import { useCallback, useState } from "react";

import { shopping } from "@/api/endpoints";
import type { ShoppingItem } from "@/api/types";
import { EmptyState } from "@/components/empty-state";
import { ErrorMessage } from "@/components/error-message";
import { HeaderActions } from "@/components/header-actions";
import { ListRow, ListSection } from "@/components/list";
import { Screen } from "@/components/screen";
import { ShoppingListSwitch } from "@/components/shopping-list-switch";
import { Skeleton } from "@/components/ui/skeleton";
import { useLoader } from "@/hooks/use-loader";
import { moduleHue } from "@/lib/hues";
import { useLexicon } from "@/lib/lexicon";
import {
  activeLists,
  aisleLabel,
  listToOpen,
  loadShoppingScopes,
  storeLastShoppingList,
  type OpenList,
} from "@/lib/shopping";

const HUE = moduleHue("shopping");

/**
 * The Shopping module: one list at a time, the one used last on this device,
 * else a household's default list. The name on top switches to another list
 * of any scope. Items come in through the "+" below; tapping one edits it.
 */
export default function ShoppingScreen() {
  const { t } = useLexicon();
  const scopes = useLoader(loadShoppingScopes);
  const [picked, setPicked] = useState<string>();

  const open = scopes.data && (activeLists(scopes.data).find((l) => l.list.id === picked) ?? listToOpen(scopes.data));

  function pick(listId: string) {
    storeLastShoppingList(listId);
    setPicked(listId);
  }

  return (
    <Screen>
      <Stack.Screen options={{ title: t("market"), headerRight: () => <HeaderActions /> }} />
      {open && scopes.data ? (
        <>
          <ShoppingListSwitch open={open} scopes={scopes.data} onPick={pick} />
          <ListItems open={open} />
        </>
      ) : (
        <>
          {scopes.loading && <Skeleton className="h-40 rounded-2xl" />}
          <ErrorMessage message={scopes.error} onRetry={scopes.reload} />
        </>
      )}
    </Screen>
  );
}

/** The items of the open list, in the order they were added. */
function ListItems({ open }: { open: OpenList }) {
  const { householdId } = open;
  const listId = open.list.id;
  const items = useLoader(useCallback(() => shopping.items(householdId, listId), [householdId, listId]));

  if (!items.data) {
    return (
      <>
        {items.loading && <Skeleton className="h-40 rounded-2xl" />}
        <ErrorMessage message={items.error} onRetry={items.reload} />
      </>
    );
  }
  if (items.data.length === 0) {
    return (
      <EmptyState
        icon={ShoppingBasket}
        hue={HUE}
        title="Nothing on this list yet"
        text="Add an item with the + below. A name is enough; an amount like “2 l” is optional."
      />
    );
  }
  return (
    <ListSection>
      {items.data.map((item) => (
        <ListRow
          key={item.id}
          title={item.free_text}
          subtitle={itemDetails(item)}
          chevron
          href={{ pathname: "/shopping/items/[itemId]", params: itemParams(open, item.id) }}
        />
      ))}
    </ListSection>
  );
}

/** "2 l · Dairy", or nothing without quantity and aisle. */
function itemDetails(item: ShoppingItem): string | undefined {
  const parts = [item.quantity_note, item.aisle && aisleLabel(item.aisle)].filter(Boolean);
  return parts.length ? parts.join(" · ") : undefined;
}

/** Route parameters for an item's edit screen; route params are strings, so a missing household is left out. */
function itemParams(open: OpenList, itemId: string) {
  return { itemId, listId: open.list.id, ...(open.householdId && { householdId: open.householdId }) };
}
