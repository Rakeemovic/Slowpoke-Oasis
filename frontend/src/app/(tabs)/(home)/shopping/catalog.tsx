import { Archive, Package, Store } from "lucide-react-native";
import { useCallback, useState } from "react";
import { View } from "react-native";

import { shopping } from "@/api/endpoints";
import type { Article } from "@/api/types";
import { EmptyState } from "@/components/empty-state";
import { ErrorMessage } from "@/components/error-message";
import { FloatingAction } from "@/components/floating-action";
import { ListRow, ListSection } from "@/components/list";
import { Screen } from "@/components/screen";
import { useScopeSwitch } from "@/components/scope-switch";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Skeleton } from "@/components/ui/skeleton";
import { Text } from "@/components/ui/text";
import { useLoader } from "@/hooks/use-loader";
import { moduleHue } from "@/lib/hues";
import { loadShoppingScopes, productText, type ShoppingScope } from "@/lib/shopping";

const HUE = moduleHue("shopping");

/**
 * The catalog of one scope: its articles, each with its default product, and
 * a search over their names. The scopes are switched on top, households
 * first; archived articles are shown on request.
 */
export default function CatalogScreen() {
  const scopes = useLoader(loadShoppingScopes);
  if (!scopes.data) {
    return (
      <Screen>
        {scopes.loading && <Skeleton className="h-40 rounded-2xl" />}
        <ErrorMessage message={scopes.error} onRetry={scopes.reload} />
      </Screen>
    );
  }
  return <ScopedCatalog scopes={scopes.data} />;
}

function ScopedCatalog({ scopes }: { scopes: ShoppingScope[] }) {
  const { scope, key, view } = useScopeSwitch(scopes);
  const params = scope.householdId ? { householdId: scope.householdId } : {};
  return (
    <Screen floating={<FloatingAction label="New product" href={{ pathname: "/shopping/products/new", params }} />}>
      {view}
      <Catalog key={key} householdId={scope.householdId} />
      <ListSection>
        <ListRow icon={Store} hue={HUE} title="Shops" chevron href={{ pathname: "/shopping/shops", params }} />
      </ListSection>
    </Screen>
  );
}

function Catalog({ householdId }: { householdId?: string }) {
  const articles = useLoader(useCallback(() => shopping.articles(householdId), [householdId]));
  const [query, setQuery] = useState("");
  const [showArchived, setShowArchived] = useState(false);

  if (!articles.data) {
    return (
      <>
        {articles.loading && <Skeleton className="h-40 rounded-2xl" />}
        <ErrorMessage message={articles.error} onRetry={articles.reload} />
      </>
    );
  }
  if (articles.data.length === 0) {
    return (
      <EmptyState
        icon={Package}
        hue={HUE}
        title="No products yet"
        text="Add a product with “New product”. With its package size and price, the lists can estimate what shopping costs."
      />
    );
  }
  const needle = query.trim().toLowerCase();
  const found = articles.data
    .filter((a) => a.name.toLowerCase().includes(needle))
    .sort((a, b) => a.name.localeCompare(b.name));
  const active = found.filter((a) => !a.archived);
  const archived = found.filter((a) => a.archived);

  return (
    <>
      <Input value={query} onChangeText={setQuery} placeholder="Search the catalog" aria-label="Search the catalog" />
      {active.length > 0 ? (
        <ListSection>{active.map((a) => <ArticleRow key={a.id} article={a} householdId={householdId} />)}</ListSection>
      ) : (
        <Text variant="muted" className="px-1">
          No product matches “{query.trim()}”.
        </Text>
      )}
      {archived.length > 0 && (
        <View className="gap-3">
          <Button variant="ghost" className="self-start" onPress={() => setShowArchived((s) => !s)}>
            <Text>{showArchived ? "Hide archived" : `Show archived (${archived.length})`}</Text>
          </Button>
          {showArchived && (
            <ListSection title="Archived">{archived.map((a) => <ArticleRow key={a.id} article={a} householdId={householdId} />)}</ListSection>
          )}
        </View>
      )}
    </>
  );
}

function ArticleRow({ article, householdId }: { article: Article; householdId?: string }) {
  return (
    <ListRow
      icon={article.archived ? Archive : Package}
      hue={HUE}
      title={article.name}
      subtitle={defaultProductText(article)}
      chevron
      href={{ pathname: "/shopping/articles/[articleId]", params: { articleId: article.id, ...(householdId && { householdId }) } }}
    />
  );
}

/** Size and price of the default package, or nothing without one. */
function defaultProductText(article: Article): string | undefined {
  const product = article.products.find((p) => p.is_default && !p.archived);
  return product && productText(product, article.dimension);
}
