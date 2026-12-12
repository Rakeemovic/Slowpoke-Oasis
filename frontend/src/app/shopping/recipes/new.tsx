import { router, Stack, useLocalSearchParams } from "expo-router";
import { useCallback } from "react";
import { ActivityIndicator } from "react-native";
import { toast } from "sonner-native";

import { shopping } from "@/api/endpoints";
import { ErrorMessage } from "@/components/error-message";
import { RecipeForm } from "@/components/recipe-form";
import { Screen } from "@/components/screen";
import { useLoader } from "@/hooks/use-loader";

/** A new recipe of the scope in `householdId` (the user's own without one). */
export default function NewRecipeScreen() {
  const { householdId } = useLocalSearchParams<{ householdId?: string }>();
  const articles = useLoader(useCallback(() => shopping.articles(householdId), [householdId]));

  return (
    <Screen>
      <Stack.Screen options={{ title: "New recipe" }} />
      {articles.data ? (
        <RecipeForm
          householdId={householdId}
          articles={articles.data}
          submitLabel="Save recipe"
          onSubmit={async (input) => {
            const { id } = await shopping.createRecipe(householdId, input);
            toast.success("Recipe saved");
            router.replace({
              pathname: "/shopping/recipes/[recipeId]",
              params: { recipeId: id, ...(householdId && { householdId }) },
            });
          }}
        />
      ) : (
        <>
          {articles.loading && <ActivityIndicator />}
          <ErrorMessage message={articles.error} onRetry={articles.reload} />
        </>
      )}
    </Screen>
  );
}
