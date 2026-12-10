import { View } from "react-native";

import { moduleHue } from "@/lib/hues";
import { useLexicon } from "@/lib/lexicon";
import { cn } from "@/lib/utils";

const HUE = moduleHue("quests");

/**
 * A quest's progress with a head start (#60, decided 10.12.2026): accepting
 * the quest counts as one done step, so the bar never starts empty
 * (goal-gradient effect). Only for quests with steps; a done quest is full.
 * The step texts elsewhere stay honest ("0/4 steps"), only the bar has the
 * head start. It pays no coins.
 */
function headStart(stepsDone: number, steps: number, complete: boolean): number {
  return complete ? 1 : (1 + stepsDone) / (1 + steps);
}

export function HeadStartBar({
  stepsDone,
  steps,
  complete,
  className,
}: {
  stepsDone: number;
  steps: number;
  complete: boolean;
  className?: string;
}) {
  const { t } = useLexicon();
  const percent = Math.round(headStart(stepsDone, steps, complete) * 100);
  return (
    <View
      role="progressbar"
      aria-valuemin={0}
      aria-valuemax={100}
      aria-valuenow={percent}
      aria-label={`Progress ${percent} %, ${complete ? "done" : `${t("quest").toLowerCase()} accepted`}`}
      className={cn("h-1.5 overflow-hidden rounded-full bg-muted", className)}>
      <View className={cn("h-full rounded-full", HUE.fill)} style={{ width: `${percent}%` }} />
    </View>
  );
}
