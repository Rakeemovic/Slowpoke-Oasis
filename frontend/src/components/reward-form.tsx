import { useState } from "react";
import { View } from "react-native";

import type { Course, Reward, RewardInput } from "@/api/types";
import { ChoicePicker } from "@/components/choice-picker";
import { ErrorMessage } from "@/components/error-message";
import { FormField } from "@/components/form-field";
import { Button } from "@/components/ui/button";
import { Label } from "@/components/ui/label";
import { Text } from "@/components/ui/text";
import { errorMessage } from "@/lib/errors";
import { useLexicon } from "@/lib/lexicon";
import { COURSES, parsePrice } from "@/lib/teahouse";

/**
 * Name, course and price of a teahouse reward (rule G8). Picking a course
 * fills in its suggested price until the user types one. Used to create and
 * to edit.
 */
export function RewardForm({
  initial,
  onSubmit,
}: {
  initial?: Reward;
  onSubmit: (values: RewardInput) => Promise<void>;
}) {
  const { t } = useLexicon();
  const [name, setName] = useState(initial?.name ?? "");
  const [course, setCourse] = useState<Course | undefined>(initial?.course);
  const [price, setPrice] = useState(initial ? String(initial.price) : "");
  const [priceTyped, setPriceTyped] = useState(initial !== undefined);
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState<string>();

  function pickCourse(id: string) {
    const picked = COURSES.find((c) => c.course === id);
    setCourse(picked?.course);
    if (picked && !priceTyped) {
      setPrice(String(picked.suggestedPrice));
    }
  }

  async function save() {
    const trimmed = name.trim();
    const coins = parsePrice(price);
    const invalid = !trimmed
      ? "Enter a name."
      : !course
        ? "Pick a course."
        : coins === undefined
          ? `Enter a price from 1 to 9999 ${t("coins").toLowerCase()}.`
          : undefined;
    setProblem(invalid);
    if (invalid || !course || coins === undefined) {
      return;
    }
    setBusy(true);
    try {
      await onSubmit({ name: trimmed, course, price: coins });
    } catch (e) {
      setProblem(errorMessage(e));
      setBusy(false);
    }
  }

  return (
    <View className="gap-4">
      <FormField label="Name" value={name} onChangeText={setName} maxLength={100} />
      <View className="gap-1.5">
        <Label>Course</Label>
        <ChoicePicker
          choices={COURSES.map((c) => ({ id: c.course, label: t(c.course) }))}
          selected={course}
          onSelect={pickCourse}
          emptyText=""
        />
      </View>
      <FormField
        label={`Price in ${t("coins").toLowerCase()}`}
        value={price}
        onChangeText={(text) => {
          setPrice(text);
          setPriceTyped(true);
        }}
        keyboardType="number-pad"
      />
      <ErrorMessage message={problem} />
      <Button onPress={() => void save()} disabled={busy}>
        <Text>Save</Text>
      </Button>
    </View>
  );
}
