import { router, Stack, useLocalSearchParams } from "expo-router";
import { useCallback, useState } from "react";
import { ActivityIndicator, View } from "react-native";
import { toast } from "sonner-native";

import { shopping } from "@/api/endpoints";
import type { Aisle, Article, Dimension, Shop, ShoppingItem, ShoppingItemInput } from "@/api/types";
import { ChoicePicker } from "@/components/choice-picker";
import { ErrorMessage } from "@/components/error-message";
import { FormField } from "@/components/form-field";
import { ListRow, ListSection } from "@/components/list";
import { Screen } from "@/components/screen";
import { Button } from "@/components/ui/button";
import { Label } from "@/components/ui/label";
import { Text } from "@/components/ui/text";
import { useLoader } from "@/hooks/use-loader";
import { BASE_UNIT, toBaseAmount, UNITS } from "@/lib/catalog";
import { errorMessage } from "@/lib/errors";
import { AISLES, itemAisle, productText } from "@/lib/shopping";

type Params = { itemId: string; listId: string; householdId?: string };

interface ItemData {
  item: ShoppingItem;
  /** The article of an article item, with the shops its packages name. */
  article?: Article;
  shops: Shop[];
}

/** Edits or removes an item: free text with its amount (S7), or an article's amount, packages and package (S8). */
export default function ShoppingItemScreen() {
  const { itemId, listId, householdId } = useLocalSearchParams<Params>();
  const { data, error, loading, reload } = useLoader(
    useCallback(async (): Promise<ItemData | null> => {
      // There is no endpoint for one item; a list is short.
      const item = (await shopping.items(householdId, listId)).find((i) => i.id === itemId);
      if (!item) {
        return null;
      }
      if (!item.article_id) {
        return { item, shops: [] };
      }
      const [articles, shops] = await Promise.all([shopping.articles(householdId), shopping.shops(householdId)]);
      return { item, article: articles.find((a) => a.id === item.article_id), shops };
    }, [householdId, listId, itemId]),
  );

  return (
    <Screen>
      <Stack.Screen options={{ title: "Item" }} />
      {data ? (
        <ItemForm data={data} householdId={householdId} listId={listId} />
      ) : (
        <>
          {loading && <ActivityIndicator />}
          {data === null && <Text variant="muted">This item is no longer on the list.</Text>}
          <ErrorMessage message={error} onRetry={reload} />
        </>
      )}
    </Screen>
  );
}

function ItemForm({ data, householdId, listId }: { data: ItemData; householdId?: string; listId: string }) {
  const { item } = data;
  const initialAisle = itemAisle(item) ?? "";
  const [text, setText] = useState(item.free_text ?? "");
  const [note, setNote] = useState(item.quantity_note ?? "");
  const [articleValues, setArticleValues] = useState(() => articleItemValues(item));
  const [aisle, setAisle] = useState<Aisle | "">(initialAisle);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string>();

  async function run(action: () => Promise<void>, message: string) {
    setBusy(true);
    setError(undefined);
    try {
      await action();
      toast.success(message);
      router.back();
    } catch (e) {
      setError(errorMessage(e));
      setBusy(false);
    }
  }

  function save() {
    const dimension = item.article_dimension;
    let change: ShoppingItemInput;
    if (dimension) {
      const read = readArticleItem(articleValues, dimension);
      if ("problem" in read) {
        setError(read.problem);
        return;
      }
      change = read.change;
    } else {
      change = { free_text: text.trim(), quantity_note: note.trim() };
    }
    // Only a changed aisle is stored, so an article item keeps following its article's.
    if (aisle !== initialAisle) {
      change.aisle = aisle;
    }
    void run(() => shopping.updateItem(householdId, listId, item.id, change), "Item saved");
  }
  const remove = () => run(() => shopping.removeItem(householdId, listId, item.id), "Item removed");

  return (
    <View className="gap-4">
      {item.article_dimension ? (
        <ArticleItemFields
          values={articleValues}
          onChange={setArticleValues}
          dimension={item.article_dimension}
          data={data}
          householdId={householdId}
        />
      ) : (
        <>
          <FormField label="Item" value={text} onChangeText={setText} maxLength={100} />
          <FormField label="Amount" value={note} onChangeText={setNote} placeholder="e.g. 2 l, 500 g, 6" maxLength={30} />
        </>
      )}
      <View className="gap-2">
        <Label>Aisle</Label>
        {/* Tapping the chosen aisle again removes it. */}
        <ChoicePicker
          choices={AISLES.map((a) => ({ id: a.value, label: a.label }))}
          selected={aisle}
          onSelect={(id) => setAisle(id === aisle ? "" : (id as Aisle))}
          emptyText=""
        />
      </View>
      <ErrorMessage message={error} />
      <Button onPress={save} disabled={busy || (!item.article_id && !text.trim())}>
        <Text>Save</Text>
      </Button>
      <Button variant="outline" onPress={() => void remove()} disabled={busy}>
        <Text className="text-destructive">Remove item</Text>
      </Button>
    </View>
  );
}

interface ArticleItemValues {
  amount: string;
  unit: string;
  packages: string;
  /** Empty: the estimate picks (O4). */
  productId: string;
}

function articleItemValues(item: ShoppingItem): ArticleItemValues {
  // Only the manual source is edited here (S8); recipes bring their own.
  const manual = item.sources.find((s) => s.kind === "manual")?.amount;
  return {
    amount: manual != null ? String(manual) : "",
    unit: item.article_dimension ? BASE_UNIT[item.article_dimension] : "",
    packages: item.packages != null ? String(item.packages) : "",
    productId: item.product_id ?? "",
  };
}

/** The change to send; empty fields remove the amount, packages or package (S8). */
function readArticleItem(
  values: ArticleItemValues,
  dimension: Dimension,
): { change: ShoppingItemInput } | { problem: string } {
  const amount = values.amount.trim() ? toBaseAmount(values.amount, values.unit) : 0;
  if (amount === null) {
    return { problem: `Enter an amount like 500 or 1.5 (whole ${BASE_UNIT[dimension]}), or leave it empty.` };
  }
  const typed = values.packages.trim();
  const packages = typed ? Number(typed) : 0;
  if (typed && !(/^\d+$/.test(typed) && packages >= 1 && packages <= 99)) {
    return { problem: "Packages are a whole number from 1 to 99, or empty." };
  }
  return { change: { amount, packages, product_id: values.productId } };
}

/** Amount with unit, packages and the package to buy of an article item. */
function ArticleItemFields({
  values,
  onChange,
  dimension,
  data,
  householdId,
}: {
  values: ArticleItemValues;
  onChange: (values: ArticleItemValues) => void;
  dimension: Dimension;
  data: ItemData;
  householdId?: string;
}) {
  const units = UNITS.filter((u) => u.dimension === dimension);
  const products = data.article?.products.filter((p) => !p.archived || p.id === values.productId) ?? [];

  return (
    <>
      <ListSection>
        <ListRow
          title={data.item.article_name}
          subtitle="Product in the catalog"
          chevron
          href={{
            pathname: "/shopping/articles/[articleId]",
            params: { articleId: data.item.article_id ?? "", ...(householdId && { householdId }) },
          }}
        />
      </ListSection>
      <FormField
        label="Amount needed (optional)"
        value={values.amount}
        onChangeText={(amount) => onChange({ ...values, amount })}
        keyboardType="decimal-pad"
        placeholder="e.g. 500"
      />
      {units.length > 1 && (
        <View className="gap-2">
          <Label>Unit</Label>
          <ChoicePicker
            choices={units.map((u) => ({ id: u.unit, label: u.unit }))}
            selected={values.unit}
            onSelect={(unit) => onChange({ ...values, unit })}
            emptyText=""
          />
        </View>
      )}
      <FormField
        label="Packages (optional)"
        hint="Leave empty to buy as many as the amount needs."
        value={values.packages}
        onChangeText={(packages) => onChange({ ...values, packages })}
        keyboardType="number-pad"
        placeholder="e.g. 2"
      />
      {products.length > 0 && (
        <View className="gap-2">
          <Label>Package</Label>
          {/* Tapping the chosen package again lets the estimate pick. */}
          <ChoicePicker
            choices={products.map((p) => ({ id: p.id, label: productText(p, dimension, data.shops) }))}
            selected={values.productId}
            onSelect={(id) => onChange({ ...values, productId: id === values.productId ? "" : id })}
            emptyText=""
          />
        </View>
      )}
    </>
  );
}
