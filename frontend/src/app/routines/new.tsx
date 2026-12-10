import { router, Stack } from "expo-router";
import { ActivityIndicator } from "react-native";
import { toast } from "sonner-native";

import { tasks } from "@/api/endpoints";
import type { RoutineInput } from "@/api/types";
import { ErrorMessage } from "@/components/error-message";
import { RoutineForm } from "@/components/routine-form";
import { Screen } from "@/components/screen";
import { useLoader } from "@/hooks/use-loader";
import { today } from "@/lib/dates";

// Loaded outside the component, so the loader stays stable without useCallback.
const loadCategories = () => tasks.categories();

/** Creates a routine; it starts today (rule Q24). */
export default function NewRoutineScreen() {
  const { data, error, loading, reload } = useLoader(loadCategories);

  async function create(values: RoutineInput) {
    await tasks.routines.create(values, today());
    toast.success("Routine added");
    router.back();
  }

  return (
    <Screen>
      <Stack.Screen options={{ title: "New routine" }} />
      {data ? (
        <RoutineForm categories={data} onSubmit={create} />
      ) : (
        <>
          {loading && <ActivityIndicator />}
          <ErrorMessage message={error} onRetry={reload} />
        </>
      )}
    </Screen>
  );
}
