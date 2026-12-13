import { Link, Stack, useLocalSearchParams } from "expo-router";
import { Archive, Package, Pencil } from "lucide-react-native";
import { useCallback } from "react";
import { ActivityIndicator, View } from "react-native";

import { shopping } from "@/api/endpoints";
import type { Article, Recipe, RecipePrice } from "@/api/types";
import { Amount } from "@/components/amount";
import { ErrorMessage } from "@/components/error-message";
import { ListRow, ListSection } from "@/components/list";
import { RecipeOnLists } from "@/components/recipe-on-lists";
import { Screen } from "@/components/screen";
import { Button } from "@/components/ui/button";
import { Icon } from "@/components/ui/icon";
import { Text } from "@/components/ui/text";
import { useLoader } from "@/hooks/use-loader";
import { moduleHue } from "@/lib/hues";
import { formatCents } from "@/lib/money";
import { ingredientAmount, servingsText } from "@/lib/recipes";

const HUE = moduleHue("shopping");

type Params = { recipeId: string; householdId?: string };

/** A recipe: what it costs, its ingredients with amounts, its steps and note. */
export default function RecipeScreen() {
  const { recipeId, householdId } = useLocalSearchParams<Params>();
  const { data, error, loading, reload } = useLoader(
    useCallback(
      () => Promise.all([shopping.recipe(householdId, recipeId), shopping.articles(householdId)]),
      [householdId, recipeId],
    ),
  );
  const [recipe, articles] = data ?? [];

  return (
    <Screen>
      <Stack.Screen options={{ title: "Recipe" }} />
      {recipe && articles ? (
        <>
          <RecipeView recipe={recipe} articles={articles} />
          <RecipeOnLists recipe={recipe} householdId={householdId} />
          <Link
            asChild
            href={{
              pathname: "/shopping/recipes/[recipeId]/edit",
              params: { recipeId, ...(householdId && { householdId }) },
            }}>
            <Button variant="outline">
              <Icon as={Pencil} size={18} />
              <Text>Edit recipe</Text>
            </Button>
          </Link>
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

function RecipeView({ recipe, articles }: { recipe: Recipe; articles: Article[] }) {
  const ingredients = recipe.ingredients ?? [];
  const steps = recipe.steps ?? [];
  return (
    <>
      <View className="gap-1 px-1">
        <Text variant="h3" role="heading" aria-level={1} className="font-heading">
          {recipe.name}
        </Text>
        <Text variant="muted">{servingsText(recipe.servings)}</Text>
      </View>
      {recipe.price && <PriceCard price={recipe.price} />}
      <ListSection title="Ingredients">
        {ingredients.map((ing) => (
          <ListRow
            key={ing.article_id}
            icon={ing.article_archived ? Archive : Package}
            hue={HUE}
            title={ing.article_name}
            subtitle={ing.article_archived ? "Archived product" : undefined}
            trailing={
              <Text>
                {ingredientAmount(
                  ing,
                  articles.find((a) => a.id === ing.article_id),
                )}
              </Text>
            }
          />
        ))}
      </ListSection>
      {ingredients.length === 0 && (
        <Text variant="muted" className="px-1">
          No ingredients yet.
        </Text>
      )}
      {steps.length > 0 && (
        <ListSection title="Steps">
          {steps.map((step, i) => (
            <View key={i} className="flex-row gap-3 p-4">
              <Text className="font-heading text-shopping">{i + 1}</Text>
              <Text className="flex-1">{step}</Text>
            </View>
          ))}
        </ListSection>
      )}
      {recipe.note && (
        <ListSection title="Note">
          <Text className="p-4">{recipe.note}</Text>
        </ListSection>
      )}
    </>
  );
}

/** Per serving what is used, and what buying it all for the recipe's servings costs (rule M5). */
function PriceCard({ price }: { price: RecipePrice }) {
  return (
    <View className="gap-2">
      <View className="flex-row gap-3">
        <View className="flex-1 gap-1 rounded-2xl border border-border bg-card p-4">
          <Text variant="muted">Per serving</Text>
          <Amount
            cents={price.per_serving_cents}
            size="lg"
            aria-label={`Per serving: ${formatCents(price.per_serving_cents)}`}
          />
        </View>
        <View className="flex-1 gap-1 rounded-2xl border border-border bg-card p-4">
          <Text variant="muted">To buy for {servingsText(price.servings)}</Text>
          <Amount cents={price.purchase_cents} size="lg" aria-label={`To buy: ${formatCents(price.purchase_cents)}`} />
        </View>
      </View>
      {price.incomplete && (
        <Text variant="muted" className="px-1">
          Some ingredients have no price yet, so the real price is higher.
        </Text>
      )}
    </View>
  );
}
