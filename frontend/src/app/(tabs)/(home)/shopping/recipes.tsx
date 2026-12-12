import { CookingPot } from "lucide-react-native";
import { useCallback, useState } from "react";

import { shopping } from "@/api/endpoints";
import { EmptyState } from "@/components/empty-state";
import { ErrorMessage } from "@/components/error-message";
import { FloatingAction } from "@/components/floating-action";
import { ListRow, ListSection } from "@/components/list";
import { Screen } from "@/components/screen";
import { useScopeSwitch } from "@/components/scope-switch";
import { Input } from "@/components/ui/input";
import { Skeleton } from "@/components/ui/skeleton";
import { Text } from "@/components/ui/text";
import { useLoader } from "@/hooks/use-loader";
import { moduleHue } from "@/lib/hues";
import { servingsText } from "@/lib/recipes";
import { loadShoppingScopes, type ShoppingScope } from "@/lib/shopping";

const HUE = moduleHue("shopping");

/** The Recipes pill: the active recipes of one scope with a search over their names. */
export default function RecipesScreen() {
  const scopes = useLoader(loadShoppingScopes);
  if (!scopes.data) {
    return (
      <Screen>
        {scopes.loading && <Skeleton className="h-40 rounded-2xl" />}
        <ErrorMessage message={scopes.error} onRetry={scopes.reload} />
      </Screen>
    );
  }
  return <ScopedRecipes scopes={scopes.data} />;
}

function ScopedRecipes({ scopes }: { scopes: ShoppingScope[] }) {
  const { scope, key, view } = useScopeSwitch(scopes);
  const params = scope.householdId ? { householdId: scope.householdId } : {};
  return (
    <Screen floating={<FloatingAction label="New recipe" href={{ pathname: "/shopping/recipes/new", params }} />}>
      {view}
      <Recipes key={key} householdId={scope.householdId} />
    </Screen>
  );
}

function Recipes({ householdId }: { householdId?: string }) {
  const recipes = useLoader(useCallback(() => shopping.recipes(householdId), [householdId]));
  const [query, setQuery] = useState("");

  if (!recipes.data) {
    return (
      <>
        {recipes.loading && <Skeleton className="h-40 rounded-2xl" />}
        <ErrorMessage message={recipes.error} onRetry={recipes.reload} />
      </>
    );
  }
  // shortcut: archived recipes are hidden, as the app cannot archive yet; add a section when it can.
  const active = recipes.data.filter((r) => !r.archived);
  if (active.length === 0) {
    return (
      <EmptyState
        icon={CookingPot}
        hue={HUE}
        title="No recipes yet"
        text="Add one with “New recipe”. Its ingredients go on a list with one tap, scaled to the servings you cook."
      />
    );
  }
  const needle = query.trim().toLowerCase();
  const found = active.filter((r) => r.name.toLowerCase().includes(needle));
  return (
    <>
      <Input value={query} onChangeText={setQuery} placeholder="Search recipes" aria-label="Search recipes" />
      {found.length > 0 ? (
        <ListSection>
          {found.map((r) => (
            <ListRow
              key={r.id}
              icon={CookingPot}
              hue={HUE}
              title={r.name}
              subtitle={servingsText(r.servings)}
              chevron
              href={{
                pathname: "/shopping/recipes/[recipeId]",
                params: { recipeId: r.id, ...(householdId && { householdId }) },
              }}
            />
          ))}
        </ListSection>
      ) : (
        <Text variant="muted" className="px-1">
          No recipe matches “{query.trim()}”.
        </Text>
      )}
    </>
  );
}
