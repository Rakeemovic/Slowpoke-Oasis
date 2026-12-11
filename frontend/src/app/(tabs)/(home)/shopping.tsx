import { Stack } from "expo-router";
import { ShoppingBasket, ShoppingCart } from "lucide-react-native";
import { useCallback, useState } from "react";

import { shopping } from "@/api/endpoints";
import type { ShoppingItem } from "@/api/types";
import { EmptyState } from "@/components/empty-state";
import { ErrorMessage } from "@/components/error-message";
import { HeaderActions } from "@/components/header-actions";
import { ListRow, ListSection } from "@/components/list";
import { Screen } from "@/components/screen";
import { ShoppingListSwitch } from "@/components/shopping-list-switch";
import { ShoppingTripView } from "@/components/shopping-trip-view";
import { StartTripSheet } from "@/components/start-trip-sheet";
import { Button } from "@/components/ui/button";
import { Icon } from "@/components/ui/icon";
import { Skeleton } from "@/components/ui/skeleton";
import { Text } from "@/components/ui/text";
import { useLoader } from "@/hooks/use-loader";
import { moduleHue } from "@/lib/hues";
import { useLexicon } from "@/lib/lexicon";
import {
  activeLists,
  aisleLabel,
  listToOpen,
  loadShoppingScopes,
  loadTrip,
  storeLastShoppingList,
  type OpenList,
} from "@/lib/shopping";

const HUE = moduleHue("shopping");

// Loaded outside the component, so the loader stays stable without useCallback.
const loadModule = () => Promise.all([loadShoppingScopes(), loadTrip()]);

/**
 * The Shopping module. Without a trip it shows one list at a time, the one
 * used last on this device, else a household's default list; the name on top
 * switches to another list of any scope. Items come in through the "+" below;
 * tapping one edits it. "Go shopping" starts a trip, and while one is open the
 * module shows shopping mode instead.
 */
export default function ShoppingScreen() {
  const { t } = useLexicon();
  const { data, error, loading, reload } = useLoader(loadModule);
  const [picked, setPicked] = useState<string>();
  const [starting, setStarting] = useState(false);

  function pick(listId: string) {
    storeLastShoppingList(listId);
    setPicked(listId);
  }

  function content() {
    if (!data) {
      return (
        <>
          {loading && <Skeleton className="h-40 rounded-2xl" />}
          <ErrorMessage message={error} onRetry={reload} />
        </>
      );
    }
    const [scopes, trip] = data;
    if (trip) {
      return <ShoppingTripView trip={trip} scopes={scopes} onEnded={() => void reload()} />;
    }
    const open = activeLists(scopes).find((l) => l.list.id === picked) ?? listToOpen(scopes);
    return (
      <>
        {open && <ShoppingListSwitch open={open} scopes={scopes} onPick={pick} />}
        <Button onPress={() => setStarting(true)}>
          <Icon as={ShoppingCart} size={18} className="text-primary-foreground" />
          <Text>Go shopping</Text>
        </Button>
        {open && <ListItems open={open} />}
        <StartTripSheet
          open={starting}
          scopes={scopes}
          onClose={() => setStarting(false)}
          onStarted={() => {
            setStarting(false);
            void reload();
          }}
        />
      </>
    );
  }

  return (
    <Screen>
      <Stack.Screen options={{ title: t("market"), headerRight: () => <HeaderActions /> }} />
      {content()}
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
