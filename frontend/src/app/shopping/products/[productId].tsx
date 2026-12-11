import { router, Stack, useLocalSearchParams } from "expo-router";
import { Minus, TrendingDown, TrendingUp } from "lucide-react-native";
import { useCallback, useState } from "react";
import { ActivityIndicator, View } from "react-native";
import { toast } from "sonner-native";

import { shopping } from "@/api/endpoints";
import type { Article, PriceChange, Product } from "@/api/types";
import { ConfirmPanel } from "@/components/confirm-panel";
import { ErrorMessage } from "@/components/error-message";
import { ListRow, ListSection } from "@/components/list";
import { PackageFields, packageValues, readPackage } from "@/components/package-fields";
import { Screen } from "@/components/screen";
import { SwitchRow } from "@/components/switch-row";
import { Button } from "@/components/ui/button";
import { Icon } from "@/components/ui/icon";
import { Text } from "@/components/ui/text";
import { useLoader } from "@/hooks/use-loader";
import { loadCatalog, type CatalogData } from "@/lib/catalog";
import { formatDate } from "@/lib/dates";
import { errorMessage } from "@/lib/errors";
import { formatCents } from "@/lib/money";

type Params = { productId: string; articleId: string; householdId?: string };

/** A package of an article: edit it, make it the default, see its price trend, remove it. */
export default function ProductScreen() {
  const { productId, articleId, householdId } = useLocalSearchParams<Params>();
  const { data, error, loading, reload } = useLoader(useCallback(() => loadCatalog(householdId), [householdId]));
  const article = data?.articles.find((a) => a.id === articleId);
  const product = article?.products.find((p) => p.id === productId);

  return (
    <Screen>
      <Stack.Screen options={{ title: "Package" }} />
      {data && article && product ? (
        <>
          <ProductForm key={product.id} catalog={data} article={article} product={product} householdId={householdId} />
          <PriceTrend article={article} product={product} householdId={householdId} />
          <RemoveSection article={article} product={product} householdId={householdId} onRestored={reload} />
        </>
      ) : (
        <>
          {loading && <ActivityIndicator />}
          {data && <Text variant="muted">This package is no longer in the catalog.</Text>}
          <ErrorMessage message={error} onRetry={reload} />
        </>
      )}
    </Screen>
  );
}

function ProductForm({
  catalog,
  article,
  product,
  householdId,
}: {
  catalog: CatalogData;
  article: Article;
  product: Product;
  householdId?: string;
}) {
  const [values, setValues] = useState(packageValues(product, article.dimension));
  const [makeDefault, setMakeDefault] = useState(false);
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState<string>();

  async function save() {
    const read = readPackage(values);
    if ("problem" in read) {
      setProblem(read.problem);
      return;
    }
    setBusy(true);
    setProblem(undefined);
    try {
      // The shop only when changed: the API refuses a kept archived one (C11).
      const { shop_id, ...rest } = read.product;
      await shopping.updateProduct(householdId, article.id, product.id, {
        ...rest,
        ...(shop_id !== (product.shop_id ?? "") && { shop_id }),
        ...(makeDefault && { is_default: true }),
      });
      toast.success("Package saved");
      router.back();
    } catch (e) {
      setProblem(errorMessage(e));
      setBusy(false);
    }
  }

  return (
    <View className="gap-4">
      <PackageFields values={values} onChange={setValues} shops={catalog.shops} dimension={article.dimension} withName />
      {/* The default can only move to another package (rule C8). */}
      {!product.is_default && !product.archived && (
        <SwitchRow
          label="Default package"
          description="Used when a list names only the product."
          checked={makeDefault}
          onCheckedChange={setMakeDefault}
        />
      )}
      <ErrorMessage message={problem} />
      <Button onPress={() => void save()} disabled={busy}>
        <Text>Save</Text>
      </Button>
    </View>
  );
}

/** Every price change, newest first, with its direction against the one before (rule C9). */
function PriceTrend({ article, product, householdId }: { article: Article; product: Product; householdId?: string }) {
  const prices = useLoader(
    useCallback(() => shopping.prices(householdId, article.id, product.id), [householdId, article.id, product.id]),
  );
  if (!prices.data) {
    return <ErrorMessage message={prices.error} onRetry={prices.reload} />;
  }
  if (prices.data.length === 0) {
    return null;
  }
  const rows = prices.data.map((change, i) => ({ change, before: prices.data?.[i - 1] })).reverse();
  return (
    <ListSection title="Price trend">
      {rows.map(({ change, before }, i) => (
        <ListRow
          key={i}
          title={priceText(change)}
          subtitle={formatDate(change.changed_at.slice(0, 10))}
          trailing={<Trend change={change} before={before} />}
        />
      ))}
    </ListSection>
  );
}

function Trend({ change, before }: { change: PriceChange; before?: PriceChange }) {
  if (!before || before.price_cents === null || change.price_cents === null) {
    return null;
  }
  const up = change.price_cents > before.price_cents;
  const same = change.price_cents === before.price_cents;
  const label = same ? "Same as before" : `${up ? "Up" : "Down"} from ${formatCents(before.price_cents)}`;
  return (
    <View className="flex-row items-center gap-1" aria-label={label} role="img">
      <Icon
        as={same ? Minus : up ? TrendingUp : TrendingDown}
        size={18}
        className={same ? "text-muted-foreground" : up ? "text-destructive" : "text-positive"}
      />
      <Text variant="muted" className="text-sm">
        {same ? "" : formatCents(Math.abs(change.price_cents - before.price_cents))}
      </Text>
    </View>
  );
}

function priceText(change: PriceChange): string {
  return change.price_cents === null ? "Unknown" : formatCents(change.price_cents);
}

/** Deleted when no list uses it, archived otherwise (rule C11); restores an archived one. */
function RemoveSection({
  article,
  product,
  householdId,
  onRestored,
}: {
  article: Article;
  product: Product;
  householdId?: string;
  onRestored: () => void;
}) {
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
      const { archived } = await shopping.removeProduct(householdId, article.id, product.id);
      toast.success(archived ? "Package archived, a list still uses it" : "Package deleted");
      router.back();
    });
  const restore = () =>
    run(async () => {
      await shopping.updateProduct(householdId, article.id, product.id, { archived: false });
      toast.success("Package restored");
      onRestored();
    });

  if (article.archived) {
    return null;
  }
  return (
    <View className="gap-2">
      {product.archived ? (
        <Button variant="outline" onPress={() => void restore()} disabled={busy}>
          <Text>Restore package</Text>
        </Button>
      ) : confirming ? (
        <ConfirmPanel
          message="Remove this package? If a list uses it, it is archived instead."
          confirmLabel="Remove package"
          busy={busy}
          onConfirm={() => void remove()}
          onCancel={() => setConfirming(false)}
        />
      ) : (
        <Button variant="outline" onPress={() => setConfirming(true)}>
          <Text className="text-destructive">Remove package</Text>
        </Button>
      )}
      <ErrorMessage message={error} />
    </View>
  );
}
