import { router, Stack, useLocalSearchParams } from "expo-router";
import { useState } from "react";
import { View } from "react-native";
import { toast } from "sonner-native";

import { shopping } from "@/api/endpoints";
import { ErrorMessage } from "@/components/error-message";
import { FormField } from "@/components/form-field";
import { Screen } from "@/components/screen";
import { Button } from "@/components/ui/button";
import { Text } from "@/components/ui/text";
import { errorMessage } from "@/lib/errors";

/** Adds a list to the user's own lists or, with a household ID, to the household's. */
export default function NewListScreen() {
  const { householdId } = useLocalSearchParams<{ householdId?: string }>();
  const [name, setName] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string>();

  async function create() {
    setBusy(true);
    setError(undefined);
    try {
      await shopping.createList(householdId, name.trim());
      toast.success("List created");
      router.back();
    } catch (e) {
      setError(errorMessage(e));
      setBusy(false);
    }
  }

  return (
    <Screen>
      <Stack.Screen options={{ title: "New list" }} />
      <View className="gap-4">
        <FormField label="Name" value={name} onChangeText={setName} autoFocus maxLength={50} />
        <ErrorMessage message={error} />
        <Button onPress={() => void create()} disabled={busy || !name.trim()}>
          <Text>Create list</Text>
        </Button>
      </View>
    </Screen>
  );
}
