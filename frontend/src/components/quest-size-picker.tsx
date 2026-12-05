import { Info } from "lucide-react-native";
import { useState } from "react";
import { Pressable, View } from "react-native";

import { ChoicePicker } from "@/components/choice-picker";
import { Icon } from "@/components/ui/icon";
import { Label } from "@/components/ui/label";
import { Text } from "@/components/ui/text";
import { useLexicon } from "@/lib/lexicon";
import { QUEST_SIZES } from "@/lib/quests";

const CHOICES = QUEST_SIZES.map((s) => ({ id: String(s.points), label: s.label }));

/**
 * Picks the size of a quest: one row of T-shirt sizes. The size is optional,
 * so tapping the chosen size again removes it. The "i" next to the label
 * explains the sizes in place, because the letters alone say little.
 * `points` is 0 without a size.
 */
export function QuestSizePicker({ points, onChange }: { points: number; onChange: (points: number) => void }) {
  const { t } = useLexicon();
  const [explaining, setExplaining] = useState(false);

  return (
    <View className="gap-1.5">
      <View className="flex-row items-center gap-1">
        <Label>Size (optional)</Label>
        <Pressable
          role="button"
          aria-label="About sizes"
          aria-expanded={explaining}
          onPress={() => setExplaining(!explaining)}
          hitSlop={12}
          className="rounded-full p-1 active:bg-accent web:hover:bg-accent/60">
          <Icon as={Info} size={16} className="text-muted-foreground" />
        </Pressable>
      </View>
      {explaining && (
        <Text variant="muted" className="text-xs">
          {`The size says how much effort a ${t("quest").toLowerCase()} takes, not how long it lasts. XS is a quick one, done in two minutes; it never counts toward the three ${t("mainQuests").toLowerCase()} of a day. S, M and L are small, medium and large. XL and XXL are big ones: better split them into steps.`}
        </Text>
      )}
      <ChoicePicker
        choices={CHOICES}
        selected={points ? String(points) : undefined}
        onSelect={(id) => onChange(Number(id) === points ? 0 : Number(id))}
        emptyText=""
      />
    </View>
  );
}
