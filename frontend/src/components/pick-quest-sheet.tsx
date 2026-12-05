import { Swords } from "lucide-react-native";
import { useCallback } from "react";
import { ActivityIndicator, Pressable, View } from "react-native";

import { tasks } from "@/api/endpoints";
import type { Task } from "@/api/types";
import { BottomSheet } from "@/components/bottom-sheet";
import { EmptyState } from "@/components/empty-state";
import { ErrorMessage } from "@/components/error-message";
import { Text } from "@/components/ui/text";
import { useLoader } from "@/hooks/use-loader";
import { moduleHue } from "@/lib/hues";
import { useLexicon } from "@/lib/lexicon";
import { QUICK_POINTS, sizeLabel } from "@/lib/quests";
import { cn } from "@/lib/utils";

/** The most open quests the sheet lists; the server returns at most 500 per request. */
const LIMIT = 500;

/**
 * The door choice: the open quests of the backlog that are not on Today yet.
 * Tapping one puts it on Today. When Today is full (rule Q13), main quests
 * are greyed out and a hint says why; quick quests always fit.
 */
export function PickQuestSheet({
  open,
  date,
  full,
  onPick,
  onClose,
}: {
  open: boolean;
  /** Today, as YYYY-MM-DD. */
  date: string;
  /** Today already holds the most open main quests. */
  full: boolean;
  onPick: (task: Task) => void;
  onClose: () => void;
}) {
  return (
    <BottomSheet open={open} onClose={onClose} title="Pick from backlog">
      {/* Mounted with each opening, so the list is fresh. */}
      {open && <Choices date={date} full={full} onPick={onPick} />}
    </BottomSheet>
  );
}

function Choices({ date, full, onPick }: { date: string; full: boolean; onPick: (task: Task) => void }) {
  const { t } = useLexicon();
  const { data, error, loading, reload } = useLoader(useCallback(() => tasks.list(LIMIT, 0, "open"), []));
  if (!data) {
    return (
      <View className="gap-2">
        {loading && <ActivityIndicator />}
        <ErrorMessage message={error} onRetry={reload} />
      </View>
    );
  }
  const choices = data.filter((task) => task.focus_date !== date);
  if (choices.length === 0) {
    return (
      <EmptyState
        icon={Swords}
        hue={moduleHue("quests")}
        title="Nothing left in the backlog"
        text={`Add a ${t("quest").toLowerCase()} with the + below first.`}
      />
    );
  }
  return (
    <View className="gap-3">
      {full && (
        <Text variant="muted">
          {`Today has 3 open ${t("mainQuests").toLowerCase()}. Finish one or move one to later to pick another; ${t("sideChambers").toLowerCase()} (XS) always fit.`}
        </Text>
      )}
      <View className="overflow-hidden rounded-2xl border border-border">
        {choices.map((task, index) => {
          const blocked = full && task.points !== QUICK_POINTS;
          const size = sizeLabel(task.points);
          return (
            <Pressable
              key={task.id}
              role="button"
              aria-disabled={blocked}
              disabled={blocked}
              onPress={() => onPick(task)}
              className={cn(
                "min-h-14 flex-row items-center gap-3 px-4 py-3 active:bg-accent web:hover:bg-accent/50",
                index > 0 && "border-t border-border",
                blocked && "opacity-50",
              )}>
              <Text className="flex-1 font-medium" numberOfLines={2}>
                {task.title}
              </Text>
              {!!size && <Text variant="muted">{size}</Text>}
            </Pressable>
          );
        })}
      </View>
    </View>
  );
}
