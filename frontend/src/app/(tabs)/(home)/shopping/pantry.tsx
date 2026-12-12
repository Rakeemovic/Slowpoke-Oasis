import { Warehouse } from "lucide-react-native";
import { useCallback, useState } from "react";
import { View } from "react-native";
import { toast } from "sonner-native";

import { shopping } from "@/api/endpoints";
import type { PantryItem } from "@/api/types";
import { EmptyState } from "@/components/empty-state";
import { ErrorMessage } from "@/components/error-message";
import { KindButton, Segmented } from "@/components/kind-button";
import { ListSection } from "@/components/list";
import { Screen } from "@/components/screen";
import { useScopeSwitch } from "@/components/scope-switch";
import { Skeleton } from "@/components/ui/skeleton";
import { Text } from "@/components/ui/text";
import { useLoader } from "@/hooks/use-loader";
import { errorMessage } from "@/lib/errors";
import { moduleHue } from "@/lib/hues";
import { loadShoppingScopes, type ShoppingScope } from "@/lib/shopping";

const HUE = moduleHue("shopping");
const STATES: { state: PantryItem["state"]; label: string }[] = [
  { state: "stocked", label: "Stocked" },
  { state: "low", label: "Low" },
  { state: "out", label: "Out" },
];

/**
 * The Pantry pill: the articles a scope keeps at home, each marked stocked,
 * low or out with one tap. "Out" puts the article on the scope's default list
 * (rule I3); "low" only shows up as a suggestion above that list.
 */
export default function PantryScreen() {
  const scopes = useLoader(loadShoppingScopes);
  if (!scopes.data) {
    return (
      <Screen>
        {scopes.loading && <Skeleton className="h-40 rounded-2xl" />}
        <ErrorMessage message={scopes.error} onRetry={scopes.reload} />
      </Screen>
    );
  }
  return <ScopedPantry scopes={scopes.data} />;
}

function ScopedPantry({ scopes }: { scopes: ShoppingScope[] }) {
  const { scope, key, view } = useScopeSwitch(scopes);
  return (
    <Screen>
      {view}
      <Pantry key={key} householdId={scope.householdId} />
    </Screen>
  );
}

function Pantry({ householdId }: { householdId?: string }) {
  const pantry = useLoader(useCallback(() => shopping.pantry(householdId), [householdId]));
  // Changed states stay in place until the next load, so rows do not jump away under the finger;
  // they belong to the loaded list and lapse when it is loaded again.
  const [overrides, setOverrides] = useState<{ of?: PantryItem[]; states: Record<string, PantryItem["state"]> }>({ states: {} });
  const changed = overrides.of === pantry.data ? overrides.states : {};
  const [error, setError] = useState<string>();

  function setState(articleId: string, state: PantryItem["state"]) {
    setOverrides((o) => ({ of: pantry.data, states: { ...(o.of === pantry.data ? o.states : {}), [articleId]: state } }));
  }

  async function mark(item: PantryItem, state: PantryItem["state"]) {
    const before = changed[item.article_id] ?? item.state;
    setState(item.article_id, state);
    setError(undefined);
    try {
      await shopping.setPantryState(householdId, item.article_id, state);
      if (state === "out") {
        toast.success(`“${item.article_name}” is on the list`);
      }
    } catch (e) {
      setState(item.article_id, before);
      setError(errorMessage(e));
    }
  }

  if (!pantry.data) {
    return (
      <>
        {pantry.loading && <Skeleton className="h-40 rounded-2xl" />}
        <ErrorMessage message={pantry.error} onRetry={pantry.reload} />
      </>
    );
  }
  if (pantry.data.length === 0) {
    return (
      <EmptyState
        icon={Warehouse}
        hue={HUE}
        title="Nothing in the pantry yet"
        text="Open a product in the catalog and switch on “Keep in the pantry”. Marking it out later puts it on the list."
      />
    );
  }
  return (
    <>
      <ErrorMessage message={error} />
      <ListSection>
        {pantry.data.map((item) => {
          const state = changed[item.article_id] ?? item.state;
          return (
            <View key={item.article_id} role="group" aria-label={item.article_name} className="gap-2 p-4">
              <Text className="font-semibold">{item.article_name}</Text>
              <Segmented hue={HUE}>
                {STATES.map((s) => (
                  <KindButton key={s.state} label={s.label} active={state === s.state} onPress={() => void mark(item, s.state)} />
                ))}
              </Segmented>
            </View>
          );
        })}
      </ListSection>
    </>
  );
}
