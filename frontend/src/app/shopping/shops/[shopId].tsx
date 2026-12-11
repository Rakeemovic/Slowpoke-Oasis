import { router, Stack, useLocalSearchParams } from "expo-router";
import { useCallback, useState } from "react";
import { ActivityIndicator, View } from "react-native";
import { toast } from "sonner-native";

import { shopping } from "@/api/endpoints";
import type { Shop } from "@/api/types";
import { ConfirmPanel } from "@/components/confirm-panel";
import { ErrorMessage } from "@/components/error-message";
import { FormField } from "@/components/form-field";
import { Screen } from "@/components/screen";
import { Button } from "@/components/ui/button";
import { Text } from "@/components/ui/text";
import { useLoader } from "@/hooks/use-loader";
import { errorMessage } from "@/lib/errors";

/** Renames a shop, removes it (archived while products or lists name it, rule C11) or restores it. */
export default function ShopScreen() {
  const { shopId, householdId } = useLocalSearchParams<{
    shopId: string;
    householdId?: string;
  }>();
  // There is no endpoint for one shop; a scope has at most 50.
  const { data, error, loading, reload } = useLoader(
    useCallback(
      () => shopping.shops(householdId).then((all) => all.find((s) => s.id === shopId) ?? null),
      [householdId, shopId],
    ),
  );

  return (
    <Screen>
      <Stack.Screen options={{ title: "Shop" }} />
      {data ? (
        <ShopForm key={data.id} shop={data} householdId={householdId} />
      ) : (
        <>
          {loading && <ActivityIndicator />}
          {data === null && <Text variant="muted">This shop no longer exists.</Text>}
          <ErrorMessage message={error} onRetry={reload} />
        </>
      )}
    </Screen>
  );
}

function ShopForm({ shop, householdId }: { shop: Shop; householdId?: string }) {
  const [name, setName] = useState(shop.name);
  const [confirming, setConfirming] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string>();

  async function run(action: () => Promise<string>) {
    setBusy(true);
    setError(undefined);
    try {
      toast.success(await action());
      router.back();
    } catch (e) {
      setError(errorMessage(e));
      setBusy(false);
    }
  }

  const save = () =>
    run(async () => {
      await shopping.updateShop(householdId, shop.id, { name: name.trim() });
      return "Shop saved";
    });
  const remove = () =>
    run(async () => {
      const { archived } = await shopping.removeShop(householdId, shop.id);
      return archived ? "Shop archived, products or lists still name it" : "Shop deleted";
    });
  const restore = () =>
    run(async () => {
      await shopping.updateShop(householdId, shop.id, { archived: false });
      return "Shop restored";
    });

  return (
    <View className="gap-4">
      <FormField label="Name" value={name} onChangeText={setName} maxLength={50} />
      <ErrorMessage message={error} />
      <Button onPress={() => void save()} disabled={busy || !name.trim()}>
        <Text>Save</Text>
      </Button>
      {shop.archived ? (
        <Button variant="outline" onPress={() => void restore()} disabled={busy}>
          <Text>Restore shop</Text>
        </Button>
      ) : confirming ? (
        <ConfirmPanel
          message={`Remove “${shop.name}”? If products or lists name it, it is archived instead.`}
          confirmLabel="Remove shop"
          busy={busy}
          onConfirm={() => void remove()}
          onCancel={() => setConfirming(false)}
        />
      ) : (
        <Button variant="outline" onPress={() => setConfirming(true)}>
          <Text className="text-destructive">Remove shop</Text>
        </Button>
      )}
    </View>
  );
}
