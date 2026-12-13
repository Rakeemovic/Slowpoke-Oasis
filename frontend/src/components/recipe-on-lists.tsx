import { ListPlus, Minus, Plus } from "lucide-react-native";
import { useCallback, useState } from "react";
import { View } from "react-native";
import { toast } from "sonner-native";

import { shopping } from "@/api/endpoints";
import type { Recipe, RecipeOnList, ShoppingList } from "@/api/types";
import { BottomSheet } from "@/components/bottom-sheet";
import { ChoicePicker } from "@/components/choice-picker";
import { ErrorMessage } from "@/components/error-message";
import { Button } from "@/components/ui/button";
import { Icon } from "@/components/ui/icon";
import { Text } from "@/components/ui/text";
import { useLoader } from "@/hooks/use-loader";
import { errorMessage } from "@/lib/errors";
import { servingsText } from "@/lib/recipes";

/** The scope's active lists, each with whether the recipe has put something on it. */
async function loadLists(householdId: string | undefined, recipeId: string) {
  const lists = (await shopping.lists(householdId)).filter((l) => !l.archived);
  const items = await Promise.all(lists.map((l) => shopping.items(householdId, l.id)));
  return lists.map((list, i) => ({
    list,
    holdsRecipe: items[i].some((it) => it.sources.some((s) => s.recipe_id === recipeId)),
  }));
}

/**
 * Puts the recipe on a list of its scope for some servings (rule M4) and
 * names the ingredients left out: from the pantry (I5), to taste, archived.
 * While the recipe is on a list, it can be taken off again.
 */
export function RecipeOnLists({ recipe, householdId }: { recipe: Recipe; householdId?: string }) {
  const lists = useLoader(useCallback(() => loadLists(householdId, recipe.id), [householdId, recipe.id]));
  const [open, setOpen] = useState(false);
  const [result, setResult] = useState<RecipeOnList>();
  const [problem, setProblem] = useState<string>();

  async function remove(list: ShoppingList) {
    setProblem(undefined);
    try {
      await shopping.removeRecipeFromList(householdId, list.id, recipe.id);
      toast.success(`Removed from “${list.name}”`);
      setResult(undefined);
      lists.reload();
    } catch (e) {
      setProblem(errorMessage(e));
    }
  }

  const name = (articleId: string) => recipe.ingredients?.find((i) => i.article_id === articleId)?.article_name ?? "";
  return (
    <View className="gap-3">
      <Button onPress={() => setOpen(true)} disabled={!lists.data?.length}>
        <Icon as={ListPlus} size={18} className="text-primary-foreground" />
        <Text>Add to list</Text>
      </Button>
      {result && <LeftOut result={result} name={name} />}
      <ErrorMessage message={problem ?? lists.error} onRetry={lists.error ? lists.reload : undefined} />
      {lists.data
        ?.filter((l) => l.holdsRecipe)
        .map(({ list }) => (
          <Button key={list.id} variant="outline" onPress={() => void remove(list)}>
            <Text>Remove from {list.name}</Text>
          </Button>
        ))}
      {lists.data && (
        <AddSheet
          open={open}
          onClose={() => setOpen(false)}
          recipe={recipe}
          householdId={householdId}
          lists={lists.data.map((l) => l.list)}
          onAdded={(res) => {
            setOpen(false);
            setResult(res);
            lists.reload();
          }}
        />
      )}
    </View>
  );
}

function AddSheet({
  open,
  onClose,
  recipe,
  householdId,
  lists,
  onAdded,
}: {
  open: boolean;
  onClose: () => void;
  recipe: Recipe;
  householdId?: string;
  lists: ShoppingList[];
  onAdded: (result: RecipeOnList) => void;
}) {
  const [listId, setListId] = useState<string>();
  const [servings, setServings] = useState(recipe.servings);
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState<string>();
  const list = lists.find((l) => l.id === listId) ?? lists.find((l) => l.is_default) ?? lists[0];

  async function add() {
    setBusy(true);
    setProblem(undefined);
    try {
      const res = await shopping.addRecipeToList(householdId, list.id, recipe.id, servings);
      toast.success(`${recipe.name} is on “${list.name}”`);
      onAdded(res);
    } catch (e) {
      setProblem(errorMessage(e));
    } finally {
      setBusy(false);
    }
  }

  return (
    <BottomSheet open={open} onClose={onClose} title="Add to list">
      <View className="gap-4">
        {lists.length > 1 && (
          <ChoicePicker
            choices={lists.map((l) => ({ id: l.id, label: l.name }))}
            selected={list?.id}
            onSelect={setListId}
            emptyText=""
          />
        )}
        <View className="flex-row items-center justify-between gap-3">
          <Button
            variant="outline"
            size="icon"
            aria-label="Fewer servings"
            disabled={servings <= 1}
            onPress={() => setServings((n) => n - 1)}>
            <Icon as={Minus} size={18} />
          </Button>
          <Text className="font-heading text-lg" aria-live="polite">
            {servingsText(servings)}
          </Text>
          <Button
            variant="outline"
            size="icon"
            aria-label="More servings"
            disabled={servings >= 99}
            onPress={() => setServings((n) => n + 1)}>
            <Icon as={Plus} size={18} />
          </Button>
        </View>
        <ErrorMessage message={problem} />
        {list && (
          <Button onPress={() => void add()} disabled={busy}>
            <Text>Add to {list.name}</Text>
          </Button>
        )}
      </View>
    </BottomSheet>
  );
}

/** The ingredients adding the recipe left off the list, and why. */
function LeftOut({ result, name }: { result: RecipeOnList; name: (articleId: string) => string }) {
  const lines = [
    { label: "From the pantry", ids: result.from_pantry },
    { label: "To taste", ids: result.to_taste },
    { label: "Archived products, left out", ids: result.archived },
  ].filter((l) => l.ids.length > 0);
  if (lines.length === 0) {
    return null;
  }
  return (
    <View className="gap-1 rounded-2xl border border-border bg-card p-4" aria-label="Not added">
      {lines.map((l) => (
        <Text key={l.label}>
          <Text className="font-semibold">{l.label}: </Text>
          {l.ids.map(name).join(", ")}
        </Text>
      ))}
    </View>
  );
}
