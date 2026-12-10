import { router, Stack, useLocalSearchParams } from "expo-router";
import { useCallback, useState } from "react";
import { ActivityIndicator, View } from "react-native";
import { toast } from "sonner-native";

import { tasks } from "@/api/endpoints";
import type { Task, TaskCategory } from "@/api/types";
import { ChoicePicker } from "@/components/choice-picker";
import { ConfirmPanel } from "@/components/confirm-panel";
import { ErrorMessage } from "@/components/error-message";
import { FormField } from "@/components/form-field";
import { QuestSizePicker } from "@/components/quest-size-picker";
import { Screen } from "@/components/screen";
import { SubtaskSection } from "@/components/subtask-section";
import { SwitchRow } from "@/components/switch-row";
import { Button } from "@/components/ui/button";
import { Label } from "@/components/ui/label";
import { Text } from "@/components/ui/text";
import { useLoader } from "@/hooks/use-loader";
import { isIsoDate, today } from "@/lib/dates";
import { errorMessage } from "@/lib/errors";
import { useLexicon } from "@/lib/lexicon";

/**
 * Edits a quest: everything the quick capture leaves out (first step,
 * category, due date, note, courage, being on Today) and what it already has
 * (title, size). Its steps below save each change at once. Deleting moves
 * the quest to the recycle bin, where it stays for 30 days (rule Q7).
 */
export default function QuestScreen() {
  const { questId } = useLocalSearchParams<{ questId: string }>();
  const { t } = useLexicon();
  const { data, error, loading, reload } = useLoader(
    useCallback(() => Promise.all([tasks.get(questId), tasks.categories()]), [questId]),
  );

  return (
    <Screen>
      <Stack.Screen options={{ title: t("quest") }} />
      {data ? (
        <>
          <QuestForm task={data[0]} categories={data[1]} />
          <SubtaskSection task={data[0]} onTaskChanged={reload} />
          <DeleteSection task={data[0]} />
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

function QuestForm({ task, categories }: { task: Task; categories: TaskCategory[] }) {
  const { t } = useLexicon();
  const [title, setTitle] = useState(task.title);
  const [points, setPoints] = useState(task.points ?? 0);
  const [categoryId, setCategoryId] = useState(task.category_id ?? "");
  const [dueOn, setDueOn] = useState(task.due_on ?? "");
  const [note, setNote] = useState(task.note ?? "");
  const [courage, setCourage] = useState(task.is_courage);
  const [firstStep, setFirstStep] = useState(task.first_step ?? "");
  const stepWasDone = task.first_step_done_at !== null;
  const [stepDone, setStepDone] = useState(stepWasDone);
  const date = today();
  const wasOnToday = task.focus_date === date;
  const [onToday, setOnToday] = useState(wasOnToday);
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState<string>();

  // Archived categories take no new quests (rule Q5), but the quest's own one stays visible.
  const choices = categories
    .filter((c) => !c.archived || c.id === task.category_id)
    .map((c) => ({ id: c.id, label: c.name }));

  async function save() {
    const trimmed = title.trim();
    const due = dueOn.trim();
    const invalid = !trimmed ? "Enter a title." : due && !isIsoDate(due) ? "Enter the due date as YYYY-MM-DD." : undefined;
    setProblem(invalid);
    if (invalid) {
      return;
    }
    setBusy(true);
    try {
      // Taken off Today first, so a new size never counts against its limit (rule Q13).
      if (wasOnToday && !onToday) {
        await tasks.takeOffToday(task.id);
      }
      // "" and 0 remove an optional value. The check of the first step is only
      // sent when changed here: a new step text starts unchecked (rule Q21).
      await tasks.update(
        task.id,
        {
          title: trimmed,
          points,
          category_id: categoryId,
          due_on: due,
          note: note.trim(),
          is_courage: courage,
          first_step: firstStep.trim(),
          ...(stepDone !== stepWasDone && { first_step_done: stepDone }),
        },
        date,
      );
      // Put on Today last, with its new size.
      if (!wasOnToday && onToday) {
        await tasks.putOnToday(task.id, date);
      }
      toast.success(`${t("quest")} saved`);
      router.back();
    } catch (e) {
      setProblem(errorMessage(e));
      setBusy(false);
    }
  }

  return (
    <View className="gap-4">
      <FormField label="Title" value={title} onChangeText={setTitle} />
      <QuestSizePicker points={points} onChange={setPoints} />
      <FormField
        label="First step (optional, under 2 minutes)"
        value={firstStep}
        onChangeText={setFirstStep}
        placeholder="e.g. Open the folder"
      />
      {!!firstStep.trim() && (
        <SwitchRow
          label="First step done"
          description="Until then, Today shows the first step instead of the whole quest."
          checked={stepDone}
          onCheckedChange={setStepDone}
        />
      )}
      <View className="gap-1.5">
        <Label>Category (optional)</Label>
        <ChoicePicker
          choices={choices}
          selected={categoryId || undefined}
          // Tapping the chosen category again removes it.
          onSelect={(id) => setCategoryId(id === categoryId ? "" : id)}
          emptyText="No categories yet."
        />
      </View>
      <FormField
        label="Due date (optional, YYYY-MM-DD)"
        value={dueOn}
        onChangeText={setDueOn}
        autoCapitalize="none"
      />
      <FormField label="Note (optional)" value={note} onChangeText={setNote} multiline className="h-24 py-3" />
      {/* Only an open quest can go on Today (rule Q12); a routine's quest stays on its own day (rule Q26). */}
      {task.done_at === null && !task.routine_id && (
        <SwitchRow
          label="On Today"
          description={`Pick it for today. At most 3 open ${t("mainQuests").toLowerCase()} fit; XS always does.`}
          checked={onToday}
          onCheckedChange={setOnToday}
        />
      )}
      <SwitchRow
        label="Takes courage"
        description={`Mark ${t("quests").toLowerCase()} you keep putting off.`}
        checked={courage}
        onCheckedChange={setCourage}
      />
      <ErrorMessage message={problem} />
      <Button onPress={() => void save()} disabled={busy}>
        <Text>Save</Text>
      </Button>
    </View>
  );
}

function DeleteSection({ task }: { task: Task }) {
  const { t } = useLexicon();
  const [confirming, setConfirming] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string>();

  async function remove() {
    setBusy(true);
    try {
      await tasks.remove(task.id);
      toast.success(`${t("quest")} deleted`);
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
          message={`Delete “${task.title}”?`}
          confirmLabel="Delete"
          busy={busy}
          onConfirm={() => void remove()}
          onCancel={() => setConfirming(false)}
        />
      ) : (
        <Button variant="outline" onPress={() => setConfirming(true)}>
          <Text className="text-destructive">{`Delete ${t("quest").toLowerCase()}`}</Text>
        </Button>
      )}
      <ErrorMessage message={error} />
    </View>
  );
}
