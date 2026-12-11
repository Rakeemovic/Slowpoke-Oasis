import { Stack } from "expo-router";
import { Plus, User, Users } from "lucide-react-native";
import { ActivityIndicator } from "react-native";

import { ErrorMessage } from "@/components/error-message";
import { ListRow, ListSection } from "@/components/list";
import { Screen } from "@/components/screen";
import { useLoader } from "@/hooks/use-loader";
import { MAIN_HUE, hueFor, moduleHue } from "@/lib/hues";
import { loadShoppingScopes, type ShoppingScope } from "@/lib/shopping";

/**
 * All shopping lists by scope, archived ones included, to rename, archive or
 * restore them, make one the default, or add a new one.
 */
export default function ManageListsScreen() {
  const { data, error, loading, reload } = useLoader(loadShoppingScopes);

  return (
    <Screen>
      <Stack.Screen options={{ title: "Shopping lists" }} />
      {data?.map((scope) => <ScopeSection key={scope.householdId ?? "personal"} scope={scope} />)}
      {!data && loading && <ActivityIndicator />}
      <ErrorMessage message={error} onRetry={reload} />
    </Screen>
  );
}

function ScopeSection({ scope }: { scope: ShoppingScope }) {
  const scopeParams = scope.householdId ? { householdId: scope.householdId } : {};
  return (
    <ListSection title={scope.name}>
      {scope.lists.map((list) => (
        <ListRow
          key={list.id}
          icon={scope.householdId ? Users : User}
          hue={scope.householdId ? hueFor(scope.householdId) : MAIN_HUE}
          title={list.name}
          subtitle={list.is_default ? "Default list" : list.archived ? "Archived" : undefined}
          label={`${list.name}, ${scope.name}`}
          chevron
          href={{ pathname: "/shopping/lists/[listId]", params: { listId: list.id, ...scopeParams } }}
        />
      ))}
      <ListRow
        icon={Plus}
        hue={moduleHue("shopping")}
        title="New list"
        label={`New list, ${scope.name}`}
        href={{ pathname: "/shopping/lists/new", params: scopeParams }}
      />
    </ListSection>
  );
}
