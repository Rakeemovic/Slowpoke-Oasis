import { Link, router, Stack, useLocalSearchParams } from "expo-router";
import { Archive, Package, Plus } from "lucide-react-native";
import { useCallback, useState } from "react";
import { ActivityIndicator, View } from "react-native";
import { toast } from "sonner-native";

import { shopping } from "@/api/endpoints";
import type { Article } from "@/api/types";
import { ArticleFields, articleValues } from "@/components/article-fields";
import { ConfirmPanel } from "@/components/confirm-panel";
import { ErrorMessage } from "@/components/error-message";
import { ListRow, ListSection } from "@/components/list";
import { Screen } from "@/components/screen";
import { SwitchRow } from "@/components/switch-row";
import { Button } from "@/components/ui/button";
import { Icon } from "@/components/ui/icon";
import { Text } from "@/components/ui/text";
import { useLoader } from "@/hooks/use-loader";
import { loadCatalog, type CatalogData } from "@/lib/catalog";
import { errorMessage } from "@/lib/errors";
import { moduleHue } from "@/lib/hues";
import { productText } from "@/lib/shopping";

type Params = { articleId: string; householdId?: string };

/** An article of the catalog: its name, category and aisle, its packages, and removing it. */
export default function ArticleScreen() {
  const { articleId, householdId } = useLocalSearchParams<Params>();
  const { data, error, loading, reload } = useLoader(useCallback(() => loadCatalog(householdId), [householdId]));
  const article = data?.articles.find((a) => a.id === articleId);

  return (
    <Screen>
      <Stack.Screen options={{ title: "Product" }} />
      {data && article ? (
        <>
          <ArticleForm key={article.id} catalog={data} article={article} householdId={householdId} />
          {!article.archived && <PantrySwitch article={article} householdId={householdId} />}
          <Packages catalog={data} article={article} householdId={householdId} />
          <RemoveSection article={article} householdId={householdId} onRestored={reload} />
        </>
      ) : (
        <>
          {loading && <ActivityIndicator />}
          {data && <Text variant="muted">This product is no longer in the catalog.</Text>}
          <ErrorMessage message={error} onRetry={reload} />
        </>
      )}
    </Screen>
  );
}

function ArticleForm({ catalog, article, householdId }: { catalog: CatalogData; article: Article; householdId?: string }) {
  const [values, setValues] = useState(articleValues(article));
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState<string>();

  async function save() {
    if (!values.name.trim()) {
      setProblem("Enter a name.");
      return;
    }
    setBusy(true);
    setProblem(undefined);
    try {
      await shopping.updateArticle(householdId, article.id, {
        name: values.name.trim(),
        category_id: values.categoryId,
        aisle: values.aisle,
      });
      toast.success("Product saved");
      router.back();
    } catch (e) {
      setProblem(errorMessage(e));
      setBusy(false);
    }
  }

  return (
    <View className="gap-4">
      <ArticleFields values={values} onChange={setValues} categories={catalog.categories} />
      <ErrorMessage message={problem} />
      <Button onPress={() => void save()} disabled={busy}>
        <Text>Save</Text>
      </Button>
    </View>
  );
}

/** Keeps the article in the scope's pantry (rule I1); switching off drops its pantry requests too. */
function PantrySwitch({ article, householdId }: { article: Article; householdId?: string }) {
  const pantry = useLoader(useCallback(() => shopping.pantry(householdId), [householdId]));
  const [kept, setKept] = useState<boolean>();
  const [error, setError] = useState<string>();
  const loaded = pantry.data?.some((p) => p.article_id === article.id);
  const on = kept ?? loaded;

  async function change(next: boolean) {
    setKept(next);
    setError(undefined);
    try {
      await (next ? shopping.addToPantry(householdId, article.id) : shopping.removeFromPantry(householdId, article.id));
      toast.success(next ? "Kept in the pantry" : "Removed from the pantry");
    } catch (e) {
      setKept(!next);
      setError(errorMessage(e));
    }
  }

  if (on === undefined) {
    return <ErrorMessage message={pantry.error} onRetry={pantry.reload} />;
  }
  return (
    <View className="gap-2">
      <SwitchRow
        label="Keep in the pantry"
        description="Mark it low or out in the Pantry; out puts it on the default list."
        checked={on}
        onCheckedChange={(next) => void change(next)}
      />
      <ErrorMessage message={error} />
    </View>
  );
}

/** The article's packages, active ones first; each opens to edit, with its price trend. */
function Packages({ catalog, article, householdId }: { catalog: CatalogData; article: Article; householdId?: string }) {
  const products = [...article.products].sort((a, b) => Number(a.archived) - Number(b.archived));
  return (
    <View className="gap-3">
      <ListSection title="Packages">
        {products.map((p) => (
          <ListRow
            key={p.id}
            icon={p.archived ? Archive : Package}
            hue={moduleHue("shopping")}
            title={p.name ?? article.name}
            subtitle={productText(p, article.dimension, catalog.shops, true)}
            chevron
            href={{
              pathname: "/shopping/products/[productId]",
              params: { productId: p.id, articleId: article.id, ...(householdId && { householdId }) },
            }}
          />
        ))}
      </ListSection>
      {!article.archived && (
        <Link
          href={{ pathname: "/shopping/products/new", params: { articleId: article.id, ...(householdId && { householdId }) } }}
          asChild>
          <Button variant="outline">
            <Icon as={Plus} size={18} />
            <Text>Add package</Text>
          </Button>
        </Link>
      )}
    </View>
  );
}

/** Removes the article: deleted when no list uses it, archived otherwise (rule C11); restores an archived one. */
function RemoveSection({ article, householdId, onRestored }: { article: Article; householdId?: string; onRestored: () => void }) {
  const [confirming, setConfirming] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string>();

  async function run(action: () => Promise<void>) {
    setBusy(true);
    setError(undefined);
    try {
      await action();
    } catch (e) {
      setError(errorMessage(e));
    }
    setBusy(false);
  }

  const remove = () =>
    run(async () => {
      const { archived } = await shopping.removeArticle(householdId, article.id);
      toast.success(archived ? "Product archived, a list still uses it" : "Product deleted");
      router.back();
    });
  const restore = () =>
    run(async () => {
      await shopping.updateArticle(householdId, article.id, { archived: false });
      toast.success("Product restored");
      onRestored();
    });

  return (
    <View className="gap-2">
      {article.archived ? (
        <Button variant="outline" onPress={() => void restore()} disabled={busy}>
          <Text>Restore product</Text>
        </Button>
      ) : confirming ? (
        <ConfirmPanel
          message={`Remove “${article.name}” and its packages from the catalog? If a list uses it, it is archived instead.`}
          confirmLabel="Remove product"
          busy={busy}
          onConfirm={() => void remove()}
          onCancel={() => setConfirming(false)}
        />
      ) : (
        <Button variant="outline" onPress={() => setConfirming(true)}>
          <Text className="text-destructive">Remove product</Text>
        </Button>
      )}
      <ErrorMessage message={error} />
    </View>
  );
}
