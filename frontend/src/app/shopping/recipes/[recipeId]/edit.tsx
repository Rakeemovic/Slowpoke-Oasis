import { router, Stack, useLocalSearchParams } from "expo-router";
import { useCallback, useState } from "react";
import { ActivityIndicator, View } from "react-native";
import { toast } from "sonner-native";

import { shopping } from "@/api/endpoints";
import { ConfirmPanel } from "@/components/confirm-panel";
import { ErrorMessage } from "@/components/error-message";
import { RecipeForm } from "@/components/recipe-form";
import { Screen } from "@/components/screen";
import { Button } from "@/components/ui/button";
import { Text } from "@/components/ui/text";
import { useLoader } from "@/hooks/use-loader";
import { errorMessage } from "@/lib/errors";

type Params = { recipeId: string; householdId?: string };

/** Changes a whole recipe or deletes it for good (only its author or the household owner, M1). */
export default function EditRecipeScreen() {
  const { recipeId, householdId } = useLocalSearchParams<Params>();
  const { data, error, loading, reload } = useLoader(
    useCallback(
      () => Promise.all([shopping.recipe(householdId, recipeId), shopping.articles(householdId)]),
      [householdId, recipeId],
    ),
  );

  return (
    <Screen>
      <Stack.Screen options={{ title: "Edit recipe" }} />
      {data ? (
        <>
          <RecipeForm
            householdId={householdId}
            recipe={data[0]}
            articles={data[1]}
            submitLabel="Save recipe"
            onSubmit={async (input) => {
              await shopping.updateRecipe(householdId, recipeId, input);
              toast.success("Recipe saved");
              router.back();
            }}
          />
          <DeleteRecipe householdId={householdId} recipeId={recipeId} name={data[0].name} />
        </>
      ) : (
        <>
          {loading && <ActivityIndicator />}
          <ErrorMessage message={error} onRetry={reload} />
        </>
      )}
    </Screen>
  );
}

function DeleteRecipe({ householdId, recipeId, name }: { householdId?: string; recipeId: string; name: string }) {
  const [confirming, setConfirming] = useState(false);
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState<string>();

  async function remove() {
    setBusy(true);
    setProblem(undefined);
    try {
      await shopping.removeRecipe(householdId, recipeId);
      toast.success("Recipe deleted");
      router.dismissTo("/shopping/recipes");
    } catch (e) {
      setProblem(errorMessage(e));
      setBusy(false);
    }
  }

  return (
    <View className="gap-3">
      <ErrorMessage message={problem} />
      {confirming ? (
        <ConfirmPanel
          message={`Delete “${name}” for good? Items it put on lists stay there.`}
          confirmLabel="Delete recipe"
          busy={busy}
          onConfirm={() => void remove()}
          onCancel={() => setConfirming(false)}
        />
      ) : (
        <Button variant="outline" onPress={() => setConfirming(true)}>
          <Text className="text-destructive">Delete recipe</Text>
        </Button>
      )}
    </View>
  );
}
