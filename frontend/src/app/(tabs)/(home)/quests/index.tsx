import { DoorOpen } from "lucide-react-native";
import { useCallback, useMemo, useState } from "react";
import { Pressable, View } from "react-native";

import { tasks } from "@/api/endpoints";
import type { Task } from "@/api/types";
import { CarryOverCard } from "@/components/carry-over-card";
import { ErrorMessage } from "@/components/error-message";
import { ListSection } from "@/components/list";
import { PickQuestSheet } from "@/components/pick-quest-sheet";
import { QuestRow } from "@/components/quest-row";
import { Screen } from "@/components/screen";
import { Button } from "@/components/ui/button";
import { Icon } from "@/components/ui/icon";
import { Skeleton } from "@/components/ui/skeleton";
import { Text } from "@/components/ui/text";
import { useLoader } from "@/hooks/use-loader";
import { useQuestActions } from "@/hooks/use-quest-actions";
import { today } from "@/lib/dates";
import { moduleHue } from "@/lib/hues";
import { useLexicon } from "@/lib/lexicon";
import { questDetails } from "@/lib/quests";

const HUE = moduleHue("quests");

// Loaded outside the component, so the loader stays stable without useCallback.
const loadCategories = () => tasks.categories();

/**
 * Today, the door choice: three doors for the main quests of the day and the
 * side chambers (quick quests, XS) below. A free door opens the backlog to
 * pick a quest. Nothing here is ever red or overdue: an open quest of an
 * earlier day is offered again at the top instead (rule Q15).
 */
export default function TodayScreen() {
  const { t } = useLexicon();
  // Asks for the app's today on every load, so a screen left open past midnight moves on.
  const view = useLoader(useCallback(() => tasks.today(today()), []));
  const { data: categories } = useLoader(loadCategories);
  const { busyId, toggle, putOnToday, later } = useQuestActions(view.reload);
  const [picking, setPicking] = useState(false);

  const categoryNames = useMemo(() => new Map(categories?.map((c) => [c.id, c.name])), [categories]);

  if (!view.data) {
    return (
      <Screen>
        {view.loading && <Skeleton className="h-56 rounded-2xl" />}
        <ErrorMessage message={view.error} onRetry={view.reload} />
      </Screen>
    );
  }
  const { date, main, quick, open_main: openMain, max_open_main: maxOpenMain, carry_over: offer } = view.data;
  const room = Math.max(0, maxOpenMain - openMain);

  const row = (task: Task) => (
    <QuestRow
      key={task.id}
      task={task}
      details={questDetails(task, task.category_id ? categoryNames.get(task.category_id) : undefined, date, false)}
      busy={busyId === task.id}
      onToggle={() => void toggle(task)}
      onLater={() => void later(task)}
    />
  );

  return (
    <Screen>
      {offer && (
        // A new offer (another day) starts with its own preselection.
        <CarryOverCard key={offer.date} offer={offer} date={date} room={room} onAnswered={() => void view.reload()} />
      )}

      <View className="gap-2">
        <View className="min-h-8 flex-row items-center justify-between px-1">
          <Text variant="overline" role="heading" aria-level={2}>
            {t("doors")}
          </Text>
          <Text variant="muted" className="text-xs">{`${openMain} of ${maxOpenMain} open`}</Text>
        </View>
        {main.length > 0 && <ListSection>{main.map(row)}</ListSection>}
        {Array.from({ length: room }, (_, index) => (
          <FreeDoor key={index} label={t("freeDoor")} quest={t("quest").toLowerCase()} onPress={() => setPicking(true)} />
        ))}
      </View>

      <ListSection title={t("sideChambers")}>{quick.map(row)}</ListSection>
      {quick.length === 0 && (
        <Text variant="muted" className="-mt-4 px-1">
          {`${t("quests")} of size XS, done in two minutes. They never take a door.`}
        </Text>
      )}

      <Button variant="outline" onPress={() => setPicking(true)}>
        <Text>Pick from backlog</Text>
      </Button>

      <PickQuestSheet
        open={picking}
        date={date}
        full={room === 0}
        onClose={() => setPicking(false)}
        onPick={(task) => {
          setPicking(false);
          void putOnToday(task);
        }}
      />
    </Screen>
  );
}

/** An empty door: a dashed card that opens the backlog to pick a quest for it. */
function FreeDoor({ label, quest, onPress }: { label: string; quest: string; onPress: () => void }) {
  return (
    <Pressable
      role="button"
      aria-label={`${label}: pick a ${quest}`}
      onPress={onPress}
      className="min-h-14 flex-row items-center gap-3 rounded-2xl border border-dashed border-input px-4 py-3 active:bg-accent web:hover:bg-accent/60">
      <Icon as={DoorOpen} size={20} className={HUE.icon} />
      <Text className="font-medium text-muted-foreground">{`${label}: pick one from the backlog`}</Text>
    </Pressable>
  );
}
