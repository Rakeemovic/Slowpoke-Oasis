import { useState } from "react";
import { View } from "react-native";

import type { Routine, RoutineInput, TaskCategory } from "@/api/types";
import { ChoicePicker } from "@/components/choice-picker";
import { ErrorMessage } from "@/components/error-message";
import { FormField } from "@/components/form-field";
import { QuestSizePicker } from "@/components/quest-size-picker";
import { SwitchRow } from "@/components/switch-row";
import { Button } from "@/components/ui/button";
import { Label } from "@/components/ui/label";
import { Text } from "@/components/ui/text";
import { errorMessage } from "@/lib/errors";
import { useLexicon } from "@/lib/lexicon";
import { WEEKDAYS } from "@/lib/routines";

const DAY_CHOICES = WEEKDAYS.map((w) => ({ id: String(w.day), label: w.label }));

/**
 * Title, size, category and courage like a quest, plus the weekdays it comes
 * back on and "every other week" (rule Q23). Used to create and to edit.
 */
export function RoutineForm({
  initial,
  categories,
  onSubmit,
}: {
  initial?: Routine;
  categories: TaskCategory[];
  onSubmit: (values: RoutineInput) => Promise<void>;
}) {
  const { t } = useLexicon();
  const [title, setTitle] = useState(initial?.title ?? "");
  const [points, setPoints] = useState(initial?.points ?? 0);
  const [categoryId, setCategoryId] = useState(initial?.category_id ?? "");
  const [courage, setCourage] = useState(initial?.is_courage ?? false);
  const [days, setDays] = useState<string[]>(initial?.weekdays.map(String) ?? []);
  const [everyOtherWeek, setEveryOtherWeek] = useState(initial?.every_other_week ?? false);
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState<string>();

  // Archived categories take nothing new (rule Q5), but the routine's own one stays visible.
  const choices = categories
    .filter((c) => !c.archived || c.id === initial?.category_id)
    .map((c) => ({ id: c.id, label: c.name }));

  async function save() {
    const trimmed = title.trim();
    const invalid = !trimmed ? "Enter a title." : days.length === 0 ? "Pick at least one weekday." : undefined;
    setProblem(invalid);
    if (invalid) {
      return;
    }
    setBusy(true);
    try {
      await onSubmit({
        title: trimmed,
        points,
        category_id: categoryId,
        is_courage: courage,
        weekdays: days.map(Number).sort((a, b) => a - b),
        every_other_week: everyOtherWeek,
      });
    } catch (e) {
      setProblem(errorMessage(e));
      setBusy(false);
    }
  }

  return (
    <View className="gap-4">
      <FormField label="Title" value={title} onChangeText={setTitle} />
      <View className="gap-1.5">
        <Label>Weekdays</Label>
        <ChoicePicker
          choices={DAY_CHOICES}
          selected={days}
          onSelect={(day) => setDays(days.includes(day) ? days.filter((d) => d !== day) : [...days, day])}
          emptyText=""
        />
      </View>
      <SwitchRow
        label="Every other week"
        description="Counted from the week the routine starts."
        checked={everyOtherWeek}
        onCheckedChange={setEveryOtherWeek}
      />
      <QuestSizePicker points={points} onChange={setPoints} />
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
