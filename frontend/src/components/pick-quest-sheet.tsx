import { ChevronDown, ChevronRight, Swords } from "lucide-react-native";
import { useCallback, useState } from "react";
import { ActivityIndicator, Pressable, View } from "react-native";

import { tasks } from "@/api/endpoints";
import type { Task } from "@/api/types";
import { BottomSheet } from "@/components/bottom-sheet";
import { EmptyState } from "@/components/empty-state";
import { ErrorMessage } from "@/components/error-message";
import { Icon } from "@/components/ui/icon";
import { Text } from "@/components/ui/text";
import { useLoader } from "@/hooks/use-loader";
import { fitsEnergy, type Energy } from "@/lib/energy";
import { moduleHue } from "@/lib/hues";
import { useLexicon } from "@/lib/lexicon";
import { QUICK_POINTS, sizeLabel } from "@/lib/quests";
import { cn } from "@/lib/utils";

/** The most open quests the sheet lists; the server returns at most 500 per request. */
const LIMIT = 500;

/**
 * The door choice: the open quests of the backlog that are not on Today yet.
 * Tapping one puts it on Today. When Today is full (rule Q13), main quests
 * are greyed out and a hint says why; quick quests always fit. With an energy
 * level chosen, quests too big for it wait in a collapsed "Bigger quests"
 * section: sorted out of the way, never out of reach.
 */
export function PickQuestSheet({
  open,
  date,
  full,
  energy,
  onPick,
  onClose,
}: {
  open: boolean;
  /** Today, as YYYY-MM-DD. */
  date: string;
  /** Today already holds the most open main quests. */
  full: boolean;
  /** Today's energy, or null when the user has not chosen one. */
  energy: Energy | null;
  onPick: (task: Task) => void;
  onClose: () => void;
}) {
  return (
    <BottomSheet open={open} onClose={onClose} title="Pick from backlog">
      {/* Mounted with each opening, so the list is fresh. */}
      {open && <Choices date={date} full={full} energy={energy} onPick={onPick} />}
    </BottomSheet>
  );
}

function Choices({
  date,
  full,
  energy,
  onPick,
}: {
  date: string;
  full: boolean;
  energy: Energy | null;
  onPick: (task: Task) => void;
}) {
  const { t } = useLexicon();
  const [showBigger, setShowBigger] = useState(false);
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
  const fitting = choices.filter((task) => fitsEnergy(task.points, energy));
  const bigger = choices.filter((task) => !fitsEnergy(task.points, energy));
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
      {fitting.length > 0 && <ChoiceList items={fitting} full={full} onPick={onPick} />}
      {bigger.length > 0 && (
        <>
          <Pressable
            role="button"
            aria-expanded={showBigger}
            onPress={() => setShowBigger((shown) => !shown)}
            className="min-h-11 flex-row items-center gap-2 rounded-lg px-1 active:bg-accent web:hover:bg-accent/50">
            <Icon as={showBigger ? ChevronDown : ChevronRight} size={18} className="text-muted-foreground" />
            <Text className="font-medium">{`Bigger ${t("quests").toLowerCase()} (${bigger.length})`}</Text>
          </Pressable>
          {showBigger && <ChoiceList items={bigger} full={full} onPick={onPick} />}
        </>
      )}
    </View>
  );
}

function ChoiceList({ items, full, onPick }: { items: Task[]; full: boolean; onPick: (task: Task) => void }) {
  return (
    <View className="overflow-hidden rounded-2xl border border-border">
      {items.map((task, index) => {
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
  );
}
