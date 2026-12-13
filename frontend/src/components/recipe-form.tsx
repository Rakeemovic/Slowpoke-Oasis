import { Plus, Trash2 } from "lucide-react-native";
import { useState } from "react";
import { View } from "react-native";

import { shopping } from "@/api/endpoints";
import type { Article, Dimension, Recipe, RecipeInput, RecipeUnit } from "@/api/types";
import { ChoicePicker } from "@/components/choice-picker";
import { ErrorMessage } from "@/components/error-message";
import { FormField } from "@/components/form-field";
import { ListRow, ListSection } from "@/components/list";
import { Button } from "@/components/ui/button";
import { Icon } from "@/components/ui/icon";
import { Input } from "@/components/ui/input";
import { Text } from "@/components/ui/text";
import { articleNamed } from "@/lib/catalog";
import { errorMessage } from "@/lib/errors";
import { baseUnit, factorOf, unitLabel, unitsFor } from "@/lib/recipes";

interface IngredientRow {
  article: Article;
  /** Whole number in `unit`; empty means "to taste". */
  amount: string;
  unit?: RecipeUnit;
}

const DIMENSIONS: { id: Dimension; label: string }[] = [
  { id: "mass", label: "Grams" },
  { id: "volume", label: "Millilitres" },
  { id: "count", label: "Pieces" },
];

const MAX_AMOUNT = 10_000_000;

/**
 * Name, servings, ingredients and steps of a recipe (rules M1–M3). Ingredients
 * come from the scope's catalog; a name it lacks creates the article there
 * right away, without a package. Amounts are whole numbers in a unit that
 * fits the article; empty means "to taste".
 */
export function RecipeForm({
  householdId,
  articles: loaded,
  recipe,
  submitLabel,
  onSubmit,
}: {
  householdId?: string;
  articles: Article[];
  recipe?: Recipe;
  submitLabel: string;
  onSubmit: (input: RecipeInput) => Promise<void>;
}) {
  const [articles, setArticles] = useState(loaded);
  const [name, setName] = useState(recipe?.name ?? "");
  const [servings, setServings] = useState(String(recipe?.servings ?? 2));
  const [note, setNote] = useState(recipe?.note ?? "");
  const [rows, setRows] = useState<IngredientRow[]>(() => initialRows(recipe, loaded));
  const [steps, setSteps] = useState<string[]>(recipe?.steps ?? []);
  const [step, setStep] = useState("");
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState<string>();

  function addRow(article: Article) {
    setRows((r) => [...r, { article, amount: "", unit: baseUnit(article) }]);
  }

  function changeRow(index: number, change: Partial<IngredientRow>) {
    setRows((r) => r.map((row, i) => (i === index ? { ...row, ...change } : row)));
  }

  function addStep() {
    if (step.trim()) {
      setSteps((s) => [...s, step.trim()]);
      setStep("");
    }
  }

  async function submit() {
    const input = readRecipe(name, servings, note, rows, step.trim() ? [...steps, step.trim()] : steps);
    if (typeof input === "string") {
      setProblem(input);
      return;
    }
    setBusy(true);
    setProblem(undefined);
    try {
      await onSubmit(input);
    } catch (e) {
      setProblem(errorMessage(e));
      setBusy(false);
    }
  }

  return (
    <View className="gap-6">
      <View className="gap-4">
        <FormField label="Name" value={name} onChangeText={setName} placeholder="e.g. Lasagne" maxLength={100} />
        <FormField
          label="Servings"
          value={servings}
          onChangeText={setServings}
          keyboardType="number-pad"
          maxLength={2}
        />
      </View>

      <View className="gap-3">
        <ListSection title="Ingredients">
          {rows.map((row, i) => (
            <IngredientEditor
              key={row.article.id}
              row={row}
              onChange={(change) => changeRow(i, change)}
              onRemove={() => setRows((r) => r.filter((_, j) => j !== i))}
            />
          ))}
        </ListSection>
        <IngredientPicker
          householdId={householdId}
          articles={articles.filter((a) => !rows.some((r) => r.article.id === a.id))}
          allArticles={articles}
          onPick={addRow}
          onCreated={(a) => {
            setArticles((list) => [...list, a]);
            addRow(a);
          }}
        />
      </View>

      <View className="gap-3">
        <ListSection title="Steps">
          {steps.map((s, i) => (
            <View key={i} className="flex-row items-center gap-3 py-2 pl-4 pr-2">
              <Text className="font-heading text-shopping">{i + 1}</Text>
              <Text className="flex-1">{s}</Text>
              <Button
                variant="ghost"
                size="icon"
                aria-label={`Remove step ${i + 1}`}
                onPress={() => setSteps((list) => list.filter((_, j) => j !== i))}>
                <Icon as={Trash2} size={18} className="text-muted-foreground" />
              </Button>
            </View>
          ))}
        </ListSection>
        <View className="flex-row gap-2">
          <Input
            className="flex-1"
            value={step}
            onChangeText={setStep}
            placeholder="Next step"
            aria-label="Next step"
            maxLength={1000}
            returnKeyType="done"
            onSubmitEditing={addStep}
          />
          <Button variant="outline" onPress={addStep} disabled={!step.trim()}>
            <Text>Add step</Text>
          </Button>
        </View>
      </View>

      <FormField label="Note (optional)" value={note} onChangeText={setNote} multiline maxLength={2000} />
      <ErrorMessage message={problem} />
      <Button onPress={() => void submit()} disabled={busy}>
        <Text>{submitLabel}</Text>
      </Button>
    </View>
  );
}

function IngredientEditor({
  row,
  onChange,
  onRemove,
}: {
  row: IngredientRow;
  onChange: (change: Partial<IngredientRow>) => void;
  onRemove: () => void;
}) {
  const name = row.article.name;
  return (
    <View role="group" aria-label={name} className="gap-2 p-4">
      <View className="flex-row items-center gap-2">
        <Text className="flex-1 font-semibold">{name}</Text>
        <Button variant="ghost" size="icon" aria-label={`Remove ${name}`} onPress={onRemove}>
          <Icon as={Trash2} size={18} className="text-muted-foreground" />
        </Button>
      </View>
      <Input
        value={row.amount}
        onChangeText={(amount) => onChange({ amount })}
        keyboardType="number-pad"
        placeholder="To taste"
        aria-label={`Amount of ${name}`}
        maxLength={8}
      />
      <ChoicePicker
        choices={unitsFor(row.article).map((u) => ({ id: u, label: unitLabel(u) }))}
        selected={row.unit}
        onSelect={(u) => onChange({ unit: u as RecipeUnit })}
        emptyText=""
      />
    </View>
  );
}

/** Suggests the scope's articles by name; an unknown name can become a new article. */
function IngredientPicker({
  householdId,
  articles,
  allArticles,
  onPick,
  onCreated,
}: {
  householdId?: string;
  articles: Article[];
  allArticles: Article[];
  onPick: (article: Article) => void;
  onCreated: (article: Article) => void;
}) {
  const [text, setText] = useState("");
  const [creating, setCreating] = useState(false);
  const [problem, setProblem] = useState<string>();
  const wanted = text.trim().toLowerCase();
  const suggestions = wanted
    ? articles
        .filter((a) => !a.archived && a.name.toLowerCase().includes(wanted))
        .sort(
          (a, b) => Number(!a.name.toLowerCase().startsWith(wanted)) - Number(!b.name.toLowerCase().startsWith(wanted)),
        )
        .slice(0, 5)
    : [];
  // An archived article of that name blocks the name (C1), so it is not offered as new.
  const canCreate = wanted !== "" && !articleNamed(allArticles, text);

  function pick(article: Article) {
    onPick(article);
    setText("");
    setCreating(false);
  }

  async function create(dimension: Dimension) {
    setProblem(undefined);
    try {
      const { id } = await shopping.createArticle(householdId, { name: text.trim(), dimension });
      const article: Article = {
        id,
        name: text.trim(),
        dimension,
        piece_grams: null,
        aisle: null,
        category_id: null,
        archived: false,
        created_by: "",
        products: [],
      };
      onCreated(article);
      setText("");
      setCreating(false);
    } catch (e) {
      setProblem(errorMessage(e));
    }
  }

  return (
    <View className="gap-3">
      <Input
        value={text}
        onChangeText={(t) => {
          setText(t);
          setCreating(false);
        }}
        placeholder="Add an ingredient"
        aria-label="Add an ingredient"
        maxLength={100}
      />
      {(suggestions.length > 0 || canCreate) && (
        <ListSection title="From the catalog">
          {suggestions.map((a) => (
            <ListRow key={a.id} title={a.name} label={`Add ${a.name}`} onPress={() => pick(a)} />
          ))}
          {canCreate && (
            <ListRow
              icon={Plus}
              title={`New product “${text.trim()}”`}
              label={`New product ${text.trim()}`}
              onPress={() => setCreating(true)}
            />
          )}
        </ListSection>
      )}
      {creating && (
        <View className="gap-2">
          <Text variant="muted">Measured in</Text>
          <ChoicePicker choices={DIMENSIONS} onSelect={(d) => void create(d as Dimension)} emptyText="" />
        </View>
      )}
      <ErrorMessage message={problem} />
    </View>
  );
}

/** Rows of a saved recipe: amounts in their unit when they divide evenly, else in the base unit. */
function initialRows(recipe: Recipe | undefined, articles: Article[]): IngredientRow[] {
  return (recipe?.ingredients ?? []).flatMap((ing) => {
    const article = articles.find((a) => a.id === ing.article_id);
    if (!article) {
      return [];
    }
    if (ing.amount === 0) {
      return [{ article, amount: "", unit: baseUnit(article) }];
    }
    const factor = ing.unit && factorOf(ing.unit, article);
    if (ing.unit && factor && Number.isInteger(ing.amount / factor)) {
      return [{ article, amount: String(ing.amount / factor), unit: ing.unit }];
    }
    return [{ article, amount: String(ing.amount), unit: baseUnit(article) }];
  });
}

/** The recipe to send, or what is wrong with the input. */
function readRecipe(
  name: string,
  servings: string,
  note: string,
  rows: IngredientRow[],
  steps: string[],
): RecipeInput | string {
  if (!name.trim()) {
    return "Enter a name.";
  }
  const count = Number(servings);
  if (!Number.isInteger(count) || count < 1 || count > 99) {
    return "Servings must be a whole number from 1 to 99.";
  }
  const ingredients: RecipeInput["ingredients"] = [];
  for (const row of rows) {
    const amount = row.amount.trim() === "" ? 0 : Number(row.amount);
    if (!Number.isInteger(amount) || amount < 0 || amount > MAX_AMOUNT) {
      return `Enter a whole amount for ${row.article.name}, or leave it empty for “to taste”.`;
    }
    ingredients.push({ article_id: row.article.id, amount, ...(amount > 0 && row.unit && { unit: row.unit }) });
  }
  return { name: name.trim(), servings: count, note: note.trim(), ingredients, steps };
}
