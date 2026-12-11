import { router, Stack, useLocalSearchParams } from "expo-router";
import { useCallback, useState } from "react";
import { ActivityIndicator, View } from "react-native";
import { toast } from "sonner-native";

import { shopping } from "@/api/endpoints";
import type { Aisle, ShoppingItem } from "@/api/types";
import { ChoicePicker } from "@/components/choice-picker";
import { ErrorMessage } from "@/components/error-message";
import { FormField } from "@/components/form-field";
import { Screen } from "@/components/screen";
import { Button } from "@/components/ui/button";
import { Label } from "@/components/ui/label";
import { Text } from "@/components/ui/text";
import { useLoader } from "@/hooks/use-loader";
import { errorMessage } from "@/lib/errors";
import { AISLES } from "@/lib/shopping";

type Params = { itemId: string; listId: string; householdId?: string };

/** Edits or removes an item: its name, the amount to buy and the aisle (rule S7). */
export default function ShoppingItemScreen() {
  const { itemId, listId, householdId } = useLocalSearchParams<Params>();
  // There is no endpoint for one item; a list is short.
  const { data, error, loading, reload } = useLoader(
    useCallback(
      () => shopping.items(householdId, listId).then((all) => all.find((i) => i.id === itemId) ?? null),
      [householdId, listId, itemId],
    ),
  );

  return (
    <Screen>
      <Stack.Screen options={{ title: "Item" }} />
      {data ? (
        <ItemForm item={data} householdId={householdId} listId={listId} />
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

function ItemForm({ item, householdId, listId }: { item: ShoppingItem; householdId?: string; listId: string }) {
  const [text, setText] = useState(item.free_text ?? "");
  const [note, setNote] = useState(item.quantity_note ?? "");
  const [aisle, setAisle] = useState<Aisle | "">(item.aisle ?? "");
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

  const save = () =>
    run(
      () => shopping.updateItem(householdId, listId, item.id, { free_text: text.trim(), quantity_note: note.trim(), aisle }),
      "Item saved",
    );
  const remove = () => run(() => shopping.removeItem(householdId, listId, item.id), "Item removed");

  return (
    <View className="gap-4">
      <FormField label="Item" value={text} onChangeText={setText} maxLength={100} />
      <FormField label="Amount" value={note} onChangeText={setNote} placeholder="e.g. 2 l, 500 g, 6" maxLength={30} />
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
      <Button onPress={() => void save()} disabled={busy || !text.trim()}>
        <Text>Save</Text>
      </Button>
      <Button variant="outline" onPress={() => void remove()} disabled={busy}>
        <Text className="text-destructive">Remove item</Text>
      </Button>
    </View>
  );
}
