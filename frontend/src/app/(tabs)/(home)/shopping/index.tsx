import { CookingPot, ShoppingBasket, ShoppingCart } from "lucide-react-native";
import { useCallback, useState } from "react";
import { View } from "react-native";
import { toast } from "sonner-native";

import { shopping } from "@/api/endpoints";
import type { PantryItem, RecipeSuggestion, ShoppingItem } from "@/api/types";
import { EmptyState } from "@/components/empty-state";
import { ErrorMessage } from "@/components/error-message";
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
import { errorMessage } from "@/lib/errors";
import { moduleHue } from "@/lib/hues";
import {
  activeLists,
  aisleLabel,
  itemAisle,
  itemAmount,
  itemName,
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
 * The List pill of the Shopping module. Without a trip it shows one list at a time, the one
 * used last on this device, else a household's default list; the name on top
 * switches to another list of any scope. Items come in through the "+" below;
 * tapping one edits it. "Go shopping" starts a trip, and while one is open the
 * module shows shopping mode instead.
 */
export default function ShoppingScreen() {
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
      {content()}
    </Screen>
  );
}

/**
 * The items of the open list, in the order they were added. A default list
 * shows the scope's pantry items that run low above them (rule I4); recipes
 * that use up leftover amounts follow below (M6).
 */
function ListItems({ open }: { open: OpenList }) {
  const { householdId } = open;
  const listId = open.list.id;
  const isDefault = open.list.is_default;
  const items = useLoader(
    useCallback(
      () =>
        Promise.all([
          shopping.items(householdId, listId),
          isDefault ? shopping.pantry(householdId) : [],
          shopping.recipeSuggestions(householdId, listId),
        ]),
      [householdId, listId, isDefault],
    ),
  );

  if (!items.data) {
    return (
      <>
        {items.loading && <Skeleton className="h-40 rounded-2xl" />}
        <ErrorMessage message={items.error} onRetry={items.reload} />
      </>
    );
  }
  const [listItems, pantry, suggestions] = items.data;
  const low = pantry.filter((p) => p.state === "low");
  return (
    <>
      {low.length > 0 && <RunningLow items={low} householdId={householdId} onAdded={() => void items.reload()} />}
      {listItems.length === 0 ? (
        <EmptyState
          icon={ShoppingBasket}
          hue={HUE}
          title="Nothing on this list yet"
          text="Add an item with the + below. A name is enough; an amount like “2 l” is optional."
        />
      ) : (
        <ListSection>
          {listItems.map((item) => (
            <ListRow
              key={item.id}
              title={itemName(item)}
              subtitle={itemDetails(item)}
              chevron
              href={{ pathname: "/shopping/items/[itemId]", params: itemParams(open, item.id) }}
            />
          ))}
        </ListSection>
      )}
      {suggestions.length > 0 && <Leftovers suggestions={suggestions} items={listItems} householdId={householdId} />}
    </>
  );
}

/** Up to three recipes that use up what the packages leave over (rule M6). */
function Leftovers({
  suggestions,
  items,
  householdId,
}: {
  suggestions: RecipeSuggestion[];
  items: ShoppingItem[];
  householdId?: string;
}) {
  const name = (articleId: string) => items.find((i) => i.article_id === articleId)?.article_name ?? "";
  return (
    <ListSection title="Leftovers">
      {suggestions.slice(0, 3).map((s) => (
        <ListRow
          key={s.recipe_id}
          icon={CookingPot}
          hue={HUE}
          title={s.name}
          subtitle={`Uses up ${s.article_ids.map(name).join(", ")}`}
          chevron
          href={{
            pathname: "/shopping/recipes/[recipeId]",
            params: { recipeId: s.recipe_id, ...(householdId && { householdId }) },
          }}
        />
      ))}
    </ListSection>
  );
}

/** Pantry items marked low; "Add" marks one out, which puts it on the default list (I3). */
function RunningLow({ items, householdId, onAdded }: { items: PantryItem[]; householdId?: string; onAdded: () => void }) {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string>();

  async function add(item: PantryItem) {
    setBusy(true);
    setError(undefined);
    try {
      await shopping.setPantryState(householdId, item.article_id, "out");
      toast.success(`“${item.article_name}” is on the list`);
      onAdded();
    } catch (e) {
      setError(errorMessage(e));
    }
    setBusy(false);
  }

  return (
    <View className="gap-2">
      <ListSection title="Running low">
        {items.map((item) => (
          <ListRow
            key={item.article_id}
            title={item.article_name}
            trailing={
              <Button size="sm" variant="outline" disabled={busy} onPress={() => void add(item)} aria-label={`Add ${item.article_name}`}>
                <Text>Add</Text>
              </Button>
            }
          />
        ))}
      </ListSection>
      <ErrorMessage message={error} />
    </View>
  );
}

/** "2 l · Dairy", or nothing without quantity and aisle. */
function itemDetails(item: ShoppingItem): string | undefined {
  const aisle = itemAisle(item);
  const parts = [itemAmount(item), aisle && aisleLabel(aisle)].filter(Boolean);
  return parts.length ? parts.join(" · ") : undefined;
}

/** Route parameters for an item's edit screen; route params are strings, so a missing household is left out. */
function itemParams(open: OpenList, itemId: string) {
  return { itemId, listId: open.list.id, ...(open.householdId && { householdId: open.householdId }) };
}
