import { Check } from "lucide-react-native";
import { useState } from "react";
import { Pressable, View } from "react-native";
import { toast } from "sonner-native";

import { tasks } from "@/api/endpoints";
import type { CarryOver } from "@/api/types";
import { ErrorMessage } from "@/components/error-message";
import { Button } from "@/components/ui/button";
import { Icon } from "@/components/ui/icon";
import { Text } from "@/components/ui/text";
import { dayHeading } from "@/lib/dates";
import { errorMessage } from "@/lib/errors";
import { moduleHue } from "@/lib/hues";
import { useLexicon } from "@/lib/lexicon";
import { QUICK_POINTS, sizeLabel } from "@/lib/quests";
import { cn } from "@/lib/utils";

const HUE = moduleHue("quests");

/**
 * Offers the open quests of an earlier day instead of calling them overdue
 * (rule Q15): "Still open from yesterday: pick them up again?". All quick
 * quests and as many main quests as fit are preselected. Either answer
 * clears the offer: the picked quests go on Today, the rest to the backlog.
 */
export function CarryOverCard({
  offer,
  date,
  room,
  onAnswered,
}: {
  offer: CarryOver;
  /** Today, as YYYY-MM-DD. */
  date: string;
  /** How many more open main quests fit on Today. */
  room: number;
  onAnswered: () => void;
}) {
  const { t } = useLexicon();
  const [picked, setPicked] = useState(() => preselect(offer, room));
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string>();

  const pickedMain = offer.tasks.filter((task) => picked.has(task.id) && task.points !== QUICK_POINTS).length;
  const tooMany = pickedMain > room;
  const day = dayHeading(offer.date, date);
  const from = day === "Yesterday" ? "yesterday" : day;

  function flip(id: string) {
    const next = new Set(picked);
    if (!next.delete(id)) {
      next.add(id);
    }
    setPicked(next);
  }

  async function answer(ids: string[]) {
    setBusy(true);
    setError(undefined);
    try {
      await tasks.answerCarryOver(offer.date, ids, date);
      toast.success(ids.length > 0 ? "Picked up for today" : "Left in the backlog");
      onAnswered();
    } catch (e) {
      setError(errorMessage(e));
      setBusy(false);
    }
  }

  return (
    <View role="region" aria-label="Carry over" className={cn("gap-3 rounded-2xl border p-4", HUE.tile, HUE.border)}>
      <Text className="font-heading text-base">{`Still open from ${from}: pick them up again?`}</Text>
      <View className="gap-1">
        {offer.tasks.map((task) => {
          const on = picked.has(task.id);
          const size = sizeLabel(task.points);
          return (
            <Pressable
              key={task.id}
              role="checkbox"
              aria-checked={on}
              aria-label={task.title}
              onPress={() => flip(task.id)}
              className="min-h-11 flex-row items-center gap-3 rounded-xl px-1 active:bg-background/50">
              <View
                className={cn(
                  "h-6 w-6 items-center justify-center rounded-md border-2",
                  on ? cn(HUE.border, HUE.fill) : "border-muted-foreground bg-transparent",
                )}>
                {on && <Icon as={Check} size={14} className="text-primary-foreground" />}
              </View>
              <Text className="flex-1" numberOfLines={2}>
                {task.title}
              </Text>
              {!!size && <Text variant="muted">{size}</Text>}
            </Pressable>
          );
        })}
      </View>
      {tooMany && (
        <Text variant="muted">{`Only ${room} more ${t("mainQuests").toLowerCase()} fit on Today.`}</Text>
      )}
      <ErrorMessage message={error} />
      <View className="flex-row flex-wrap gap-2">
        <Button onPress={() => void answer([...picked])} disabled={busy || picked.size === 0 || tooMany}>
          <Text>Pick up</Text>
        </Button>
        <Button variant="ghost" onPress={() => void answer([])} disabled={busy}>
          <Text>Leave in backlog</Text>
        </Button>
      </View>
    </View>
  );
}

/** All quick quests and as many main quests as fit, in the offered order. */
function preselect(offer: CarryOver, room: number): Set<string> {
  const picked = new Set<string>();
  let left = room;
  for (const task of offer.tasks) {
    if (task.points === QUICK_POINTS) {
      picked.add(task.id);
    } else if (left > 0) {
      picked.add(task.id);
      left--;
    }
  }
  return picked;
}
