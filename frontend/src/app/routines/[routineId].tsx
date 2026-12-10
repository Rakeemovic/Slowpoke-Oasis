import { router, Stack, useLocalSearchParams } from "expo-router";
import { useCallback, useState } from "react";
import { ActivityIndicator, View } from "react-native";
import { toast } from "sonner-native";

import { tasks } from "@/api/endpoints";
import type { Routine, RoutineInput } from "@/api/types";
import { ErrorMessage } from "@/components/error-message";
import { RoutineForm } from "@/components/routine-form";
import { Screen } from "@/components/screen";
import { Button } from "@/components/ui/button";
import { Text } from "@/components/ui/text";
import { useLoader } from "@/hooks/use-loader";
import { today } from "@/lib/dates";
import { errorMessage } from "@/lib/errors";
import { useLexicon } from "@/lib/lexicon";

/**
 * Edits a routine, archives it or brings it back (rule Q27). Changes count
 * for quests still to come; the ones already on Today stay as they are.
 */
export default function RoutineScreen() {
  const { routineId } = useLocalSearchParams<{ routineId: string }>();
  const { data, error, loading, reload } = useLoader(
    useCallback(() => Promise.all([tasks.routines.get(routineId), tasks.categories()]), [routineId]),
  );

  async function save(values: RoutineInput) {
    await tasks.routines.update(routineId, values, today());
    toast.success("Routine saved");
    router.back();
  }

  return (
    <Screen>
      <Stack.Screen options={{ title: "Routine" }} />
      {data ? (
        <>
          <RoutineForm initial={data[0]} categories={data[1]} onSubmit={save} />
          <Text variant="muted">Changes count for the days to come; quests already on Today stay as they are.</Text>
          <ArchiveSection routine={data[0]} />
        </>
      ) : (
        <>
          {loading && <ActivityIndicator />}
          <ErrorMessage message={error} onRetry={reload} />
        </>
      )}
    </Screen>
  );
}

function ArchiveSection({ routine }: { routine: Routine }) {
  const { t } = useLexicon();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string>();
  const archive = !routine.archived;

  async function toggle() {
    setBusy(true);
    try {
      await tasks.routines.update(routine.id, { archived: archive }, today());
      toast.success(archive ? "Routine archived" : "Routine active again");
      router.back();
    } catch (e) {
      setError(errorMessage(e));
      setBusy(false);
    }
  }

  return (
    <View className="gap-2">
      {archive && (
        <Text variant="muted">{`Archiving removes its open ${t("quests").toLowerCase()} of this week from Today. You can bring it back later.`}</Text>
      )}
      <Button variant="outline" onPress={() => void toggle()} disabled={busy}>
        <Text>{archive ? "Archive routine" : "Unarchive routine"}</Text>
      </Button>
      <ErrorMessage message={error} />
    </View>
  );
}
