import { Stack, useLocalSearchParams } from "expo-router";
import { Archive, Store } from "lucide-react-native";
import { useCallback, useState } from "react";
import { ActivityIndicator, View } from "react-native";
import { toast } from "sonner-native";

import { shopping } from "@/api/endpoints";
import { ErrorMessage } from "@/components/error-message";
import { FormField } from "@/components/form-field";
import { ListRow, ListSection } from "@/components/list";
import { Screen } from "@/components/screen";
import { Button } from "@/components/ui/button";
import { Text } from "@/components/ui/text";
import { useLoader } from "@/hooks/use-loader";
import { errorMessage } from "@/lib/errors";
import { moduleHue } from "@/lib/hues";

/** The shops of a scope (rule C10): add one, or open one to rename, remove or restore it. */
export default function ShopsScreen() {
  const { householdId } = useLocalSearchParams<{ householdId?: string }>();
  const shops = useLoader(useCallback(() => shopping.shops(householdId), [householdId]));
  const [name, setName] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string>();

  async function create() {
    setBusy(true);
    setError(undefined);
    try {
      await shopping.createShop(householdId, name.trim());
      toast.success("Shop added");
      setName("");
      shops.reload();
    } catch (e) {
      setError(errorMessage(e));
    }
    setBusy(false);
  }

  const sorted = [...(shops.data ?? [])].sort(
    (a, b) => Number(a.archived) - Number(b.archived) || a.name.localeCompare(b.name),
  );
  return (
    <Screen>
      <Stack.Screen options={{ title: "Shops" }} />
      <View className="gap-3">
        <FormField label="New shop" value={name} onChangeText={setName} maxLength={50} placeholder="e.g. Market hall" />
        <ErrorMessage message={error} />
        <Button onPress={() => void create()} disabled={busy || !name.trim()}>
          <Text>Add shop</Text>
        </Button>
      </View>
      {sorted.length > 0 && (
        <ListSection title="Shops">
          {sorted.map((shop) => (
            <ListRow
              key={shop.id}
              icon={shop.archived ? Archive : Store}
              hue={moduleHue("shopping")}
              title={shop.name}
              subtitle={shop.archived ? "Archived" : undefined}
              chevron
              href={{
                pathname: "/shopping/shops/[shopId]",
                params: {
                  shopId: shop.id,
                  ...(householdId && { householdId }),
                },
              }}
            />
          ))}
        </ListSection>
      )}
      {!shops.data && shops.loading && <ActivityIndicator />}
      <ErrorMessage message={shops.error} onRetry={shops.reload} />
    </Screen>
  );
}
