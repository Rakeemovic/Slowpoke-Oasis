import { router, Stack, useLocalSearchParams } from "expo-router";
import { useCallback, useState } from "react";
import { ActivityIndicator, View } from "react-native";
import { toast } from "sonner-native";

import { teahouse } from "@/api/endpoints";
import type { RewardInput } from "@/api/types";
import { ConfirmPanel } from "@/components/confirm-panel";
import { ErrorMessage } from "@/components/error-message";
import { RewardForm } from "@/components/reward-form";
import { Screen } from "@/components/screen";
import { Button } from "@/components/ui/button";
import { Text } from "@/components/ui/text";
import { useLoader } from "@/hooks/use-loader";
import { errorMessage } from "@/lib/errors";

/** Edits or deletes a reward; redemptions keep the name they had (rule G10). */
export default function RewardScreen() {
  const { rewardId } = useLocalSearchParams<{ rewardId: string }>();
  // There is no endpoint for one reward; the menu is short.
  const { data, error, loading, reload } = useLoader(
    useCallback(() => teahouse.rewards().then((all) => all.find((r) => r.id === rewardId) ?? null), [rewardId]),
  );

  async function save(values: RewardInput) {
    await teahouse.update(rewardId, values);
    toast.success("Reward saved");
    router.back();
  }

  return (
    <Screen>
      <Stack.Screen options={{ title: "Reward" }} />
      {data ? (
        <>
          <RewardForm initial={data} onSubmit={save} />
          <DeleteSection rewardId={rewardId} />
        </>
      ) : (
        <>
          {loading && <ActivityIndicator />}
          {data === null && <Text variant="muted">This reward no longer exists.</Text>}
          <ErrorMessage message={error} onRetry={reload} />
        </>
      )}
    </Screen>
  );
}

function DeleteSection({ rewardId }: { rewardId: string }) {
  const [confirming, setConfirming] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string>();

  async function remove() {
    setBusy(true);
    try {
      await teahouse.remove(rewardId);
      toast.success("Reward deleted");
      router.back();
    } catch (e) {
      setError(errorMessage(e));
      setBusy(false);
    }
  }

  return (
    <View className="gap-2">
      {confirming ? (
        <ConfirmPanel
          message="Delete this reward for good? Times you enjoyed it stay in the history."
          confirmLabel="Delete reward"
          busy={busy}
          onConfirm={() => void remove()}
          onCancel={() => setConfirming(false)}
        />
      ) : (
        <Button variant="outline" onPress={() => setConfirming(true)}>
          <Text className="text-destructive">Delete reward</Text>
        </Button>
      )}
      <ErrorMessage message={error} />
    </View>
  );
}
