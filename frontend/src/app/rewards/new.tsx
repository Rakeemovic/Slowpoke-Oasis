import { router, Stack } from "expo-router";
import { toast } from "sonner-native";

import { teahouse } from "@/api/endpoints";
import type { RewardInput } from "@/api/types";
import { RewardForm } from "@/components/reward-form";
import { Screen } from "@/components/screen";

/** Adds a reward to the teahouse menu (rule G8). */
export default function NewRewardScreen() {
  async function create(values: RewardInput) {
    await teahouse.create(values);
    toast.success("Reward added");
    router.back();
  }

  return (
    <Screen>
      <Stack.Screen options={{ title: "New reward" }} />
      <RewardForm onSubmit={create} />
    </Screen>
  );
}
