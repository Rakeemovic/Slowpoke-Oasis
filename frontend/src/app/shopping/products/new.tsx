import { router, Stack, useLocalSearchParams } from "expo-router";
import { useCallback, useState } from "react";
import { ActivityIndicator, View } from "react-native";
import { toast } from "sonner-native";

import { shopping } from "@/api/endpoints";
import type { Article } from "@/api/types";
import { ArticleFields, articleValues } from "@/components/article-fields";
import { ConfirmPanel } from "@/components/confirm-panel";
import { ErrorMessage } from "@/components/error-message";
import { PackageFields, packageValues, readPackage } from "@/components/package-fields";
import { Screen } from "@/components/screen";
import { Button } from "@/components/ui/button";
import { Text } from "@/components/ui/text";
import { useLoader } from "@/hooks/use-loader";
import { articleNamed, loadCatalog, type CatalogData } from "@/lib/catalog";
import { errorMessage } from "@/lib/errors";

type Params = { householdId?: string; articleId?: string };

/**
 * A new product in one form: the article (name, category, aisle) and its
 * first package. With `articleId` it adds another package to that article.
 */
export default function NewProductScreen() {
  const { householdId, articleId } = useLocalSearchParams<Params>();
  const { data, error, loading, reload } = useLoader(useCallback(() => loadCatalog(householdId), [householdId]));
  const article = articleId ? data?.articles.find((a) => a.id === articleId) : undefined;

  return (
    <Screen>
      <Stack.Screen options={{ title: articleId ? "New package" : "New product" }} />
      {data && (!articleId || article) ? (
        article ? (
          <PackageForm catalog={data} householdId={householdId} article={article} />
        ) : (
          <ProductForm catalog={data} householdId={householdId} />
        )
      ) : (
        <>
          {loading && <ActivityIndicator />}
          {data && <Text variant="muted">This article is no longer in the catalog.</Text>}
          <ErrorMessage message={error} onRetry={reload} />
        </>
      )}
    </Screen>
  );
}

function ProductForm({ catalog, householdId }: { catalog: CatalogData; householdId?: string }) {
  const [article, setArticle] = useState(articleValues());
  const [pack, setPack] = useState(packageValues());
  // An article of the typed name: the package can go to it instead (rule C1).
  const [existing, setExisting] = useState<Article>();
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState<string>();

  async function run(action: () => Promise<unknown>, message: string) {
    setBusy(true);
    setProblem(undefined);
    try {
      await action();
      toast.success(message);
      router.back();
    } catch (e) {
      setProblem(errorMessage(e));
      setBusy(false);
    }
  }

  function save() {
    const name = article.name.trim();
    const read = readPackage(pack);
    const invalid = !name ? "Enter a name." : "problem" in read ? read.problem : undefined;
    setProblem(invalid);
    if (invalid || "problem" in read) {
      return;
    }
    const named = articleNamed(catalog.articles, name);
    if (named) {
      setExisting(named);
      return;
    }
    void run(
      () =>
        shopping.createArticle(householdId, {
          name,
          dimension: read.dimension,
          aisle: article.aisle,
          category_id: article.categoryId,
          product: read.product,
        }),
      "Product added",
    );
  }

  function addToExisting(target: Article) {
    const read = readPackage(pack);
    if ("problem" in read) {
      return;
    }
    if (read.dimension !== target.dimension) {
      setExisting(undefined);
      setProblem(`“${target.name}” is measured in ${unitWord(target)}; pick a matching unit.`);
      return;
    }
    void run(async () => {
      if (target.archived) {
        await shopping.updateArticle(householdId, target.id, { archived: false });
      }
      await shopping.createProduct(householdId, target.id, read.product);
    }, `Package added to “${target.name}”`);
  }

  return (
    <View className="gap-4">
      <ArticleFields values={article} onChange={setArticle} categories={catalog.categories} />
      <PackageFields values={pack} onChange={setPack} shops={catalog.shops} />
      <ErrorMessage message={problem} />
      {existing ? (
        <ConfirmPanel
          tone="default"
          message={`“${existing.name}” is already in the catalog${existing.archived ? " (archived)" : ""}. Add this package to it?`}
          confirmLabel="Add package"
          busy={busy}
          onConfirm={() => addToExisting(existing)}
          onCancel={() => setExisting(undefined)}
        />
      ) : (
        <Button onPress={save} disabled={busy}>
          <Text>Save</Text>
        </Button>
      )}
    </View>
  );
}

function PackageForm({ catalog, householdId, article }: { catalog: CatalogData; householdId?: string; article: Article }) {
  const [pack, setPack] = useState(packageValues(undefined, article.dimension));
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState<string>();

  async function save() {
    const read = readPackage(pack);
    if ("problem" in read) {
      setProblem(read.problem);
      return;
    }
    setBusy(true);
    try {
      await shopping.createProduct(householdId, article.id, read.product);
      toast.success(`Package added to “${article.name}”`);
      router.back();
    } catch (e) {
      setProblem(errorMessage(e));
      setBusy(false);
    }
  }

  return (
    <View className="gap-4">
      <Text variant="muted">{`Another package of “${article.name}”, e.g. a bigger one or another brand.`}</Text>
      <PackageFields values={pack} onChange={setPack} shops={catalog.shops} dimension={article.dimension} withName />
      <ErrorMessage message={problem} />
      <Button onPress={() => void save()} disabled={busy}>
        <Text>Save</Text>
      </Button>
    </View>
  );
}

function unitWord(article: Article): string {
  return { mass: "grams", volume: "millilitres", count: "pieces" }[article.dimension];
}
