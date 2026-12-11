import { router, Stack, useLocalSearchParams } from "expo-router";
import { useCallback, useState } from "react";
import { ActivityIndicator, View } from "react-native";
import { toast } from "sonner-native";

import { shopping } from "@/api/endpoints";
import type { ShoppingList, ShoppingListChange } from "@/api/types";
import { ErrorMessage } from "@/components/error-message";
import { FormField } from "@/components/form-field";
import { Screen } from "@/components/screen";
import { Button } from "@/components/ui/button";
import { Text } from "@/components/ui/text";
import { useLoader } from "@/hooks/use-loader";
import { errorMessage } from "@/lib/errors";

/** Renames a list, makes it the default, or archives and restores it (rules S5, S6). */
export default function ListScreen() {
  const { listId, householdId } = useLocalSearchParams<{ listId: string; householdId?: string }>();
  const { data, error, loading, reload } = useLoader(
    useCallback(
      () => shopping.lists(householdId).then((all) => all.find((l) => l.id === listId) ?? null),
      [householdId, listId],
    ),
  );

  return (
    <Screen>
      <Stack.Screen options={{ title: "List" }} />
      {data ? (
        <ListForm list={data} householdId={householdId} />
      ) : (
        <>
          {loading && <ActivityIndicator />}
          {data === null && <Text variant="muted">This list no longer exists.</Text>}
          <ErrorMessage message={error} onRetry={reload} />
        </>
      )}
    </Screen>
  );
}

function ListForm({ list, householdId }: { list: ShoppingList; householdId?: string }) {
  const [name, setName] = useState(list.name);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string>();

  async function change(patch: ShoppingListChange, message: string) {
    setBusy(true);
    setError(undefined);
    try {
      await shopping.updateList(householdId, list.id, patch);
      toast.success(message);
      router.back();
    } catch (e) {
      setError(errorMessage(e));
      setBusy(false);
    }
  }

  return (
    <View className="gap-4">
      <FormField label="Name" value={name} onChangeText={setName} maxLength={50} />
      <ErrorMessage message={error} />
      <Button onPress={() => void change({ name: name.trim() }, "List saved")} disabled={busy || !name.trim()}>
        <Text>Save</Text>
      </Button>
      {list.is_default ? (
        <Text variant="muted">
          This is the default list. To archive it, make another list the default first.
        </Text>
      ) : list.archived ? (
        <Button variant="outline" onPress={() => void change({ archived: false }, "List restored")} disabled={busy}>
          <Text>Restore list</Text>
        </Button>
      ) : (
        <>
          <Button variant="outline" onPress={() => void change({ is_default: true }, "Default list changed")} disabled={busy}>
            <Text>Make default</Text>
          </Button>
          <Button variant="outline" onPress={() => void change({ archived: true }, "List archived")} disabled={busy}>
            <Text>Archive list</Text>
          </Button>
        </>
      )}
    </View>
  );
}
