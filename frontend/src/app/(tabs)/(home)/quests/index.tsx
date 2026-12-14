import { router } from "expo-router";
import { DoorOpen, Flame, Users } from "lucide-react-native";
import { useCallback, useState } from "react";
import { Pressable, View } from "react-native";

import { tasks } from "@/api/endpoints";
import type { Task } from "@/api/types";
import { CarryOverCard } from "@/components/carry-over-card";
import { ErrorMessage } from "@/components/error-message";
import { KindButton, Segmented } from "@/components/kind-button";
import { ListRow, ListSection } from "@/components/list";
import { PickQuestSheet } from "@/components/pick-quest-sheet";
import { QuestRow } from "@/components/quest-row";
import { Screen } from "@/components/screen";
import { Button } from "@/components/ui/button";
import { Icon } from "@/components/ui/icon";
import { Skeleton } from "@/components/ui/skeleton";
import { Text } from "@/components/ui/text";
import { WeeklyPath } from "@/components/weekly-path";
import { useLoader } from "@/hooks/use-loader";
import { useQuestActions } from "@/hooks/use-quest-actions";
import { today } from "@/lib/dates";
import { ENERGY_LEVELS, useEnergy, type Energy } from "@/lib/energy";
import { DEFAULT_FOCUS_MINUTES, isFocusing, startFocus } from "@/lib/focus";
import { moduleHue } from "@/lib/hues";
import { useLexicon } from "@/lib/lexicon";
import { countQuestsToConfirm, loadQuestGroups, questDetails, questGroup } from "@/lib/quests";
import { weekdayLabel } from "@/lib/routines";

const HUE = moduleHue("quests");

/**
 * Today, the door choice: three doors for the main quests of the day and the
 * side chambers (quick quests, XS) below. A free door opens the backlog to
 * pick a quest. Nothing here is ever red or overdue: an open quest of an
 * earlier day is offered again at the top instead (rule Q15). The optional
 * energy check-in at the top sorts the backlog when picking (#51). Quests of
 * routines have their own section below; one of an earlier day this week only
 * names its weekday, it is never "missed" (rule Q25). Below them the weekly
 * streak (rule Q28). On and after the rest day a card leads to the weekly
 * rest at the campfire, and the path chosen there stays on top (rules Q31, Q33).
 */
export default function TodayScreen() {
  const { t } = useLexicon();
  // Asks for the app's today on every load, so a screen left open past midnight moves on.
  const view = useLoader(useCallback(() => tasks.today(today()), []));
  const { data: groups } = useLoader(loadQuestGroups);
  const { data: toConfirm } = useLoader(countQuestsToConfirm);
  const { busyId, toggle, checkFirstStep, checkNextStep, putOnToday, later } = useQuestActions(view.reload);
  const [picking, setPicking] = useState(false);
  // Before the first load the app's today stands in; the screen then uses the server's date.
  const [energy, setEnergy] = useEnergy(view.data?.date ?? today());

  if (!view.data) {
    return (
      <Screen>
        {view.loading && <Skeleton className="h-56 rounded-2xl" />}
        <ErrorMessage message={view.error} onRetry={view.reload} />
      </Screen>
    );
  }
  const { date, main, quick, routines, streak, weekly_rest: rest, open_main: openMain, max_open_main: maxOpenMain, carry_over: offer } =
    view.data;
  const room = Math.max(0, maxOpenMain - openMain);

  const row = (task: Task) => {
    const details = questDetails(task, questGroup(task, groups), date, false);
    const day = task.routine_on && task.routine_on !== date ? weekdayLabel(task.routine_on) : undefined;
    return (
      <QuestRow
        key={task.id}
        task={task}
        details={[day, details].filter(Boolean).join(" · ")}
        busy={busyId === task.id}
        onToggle={() => void toggle(task)}
        // A routine's quest stays on its day (rule Q26).
        onLater={task.routine_id ? undefined : () => void later(task)}
        onFirstStep={() => void checkFirstStep(task)}
        onNextStep={() => void checkNextStep(task)}
        timing={isFocusing(task.id)}
        onTimer={() => openFocus(task.id)}
        progress
      />
    );
  };

  return (
    <Screen>
      {rest.due && (
        <ListSection>
          <ListRow
            icon={Flame}
            hue={HUE}
            title={t("weeklyRest")}
            subtitle={`Look back on your week at the ${t("campfire").toLowerCase()}`}
            href="/campfire"
          />
        </ListSection>
      )}
      {!!toConfirm && (
        <ListSection>
          <ListRow
            icon={Users}
            hue={HUE}
            title={`${toConfirm} ${(toConfirm === 1 ? t("quest") : t("quests")).toLowerCase()} to confirm`}
            subtitle={`Done by others on your ${t("guild").toLowerCase()} board`}
            href="/quests/guild"
            chevron
          />
        </ListSection>
      )}
      {rest.path.length > 0 && <WeeklyPath title={t("weeklyPath")} path={rest.path} />}

      <EnergyCheckIn energy={energy} onChange={setEnergy} />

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

      {routines.length > 0 && <ListSection title="Routines">{routines.map(row)}</ListSection>}
      {(routines.length > 0 || streak.weeks > 0) && (
        <Text variant="muted" className={routines.length > 0 ? "-mt-4 px-1" : "px-1"}>
          {streakText(streak.weeks, streak.resting ? t("restWeek") : undefined)}
        </Text>
      )}

      <Button variant="outline" onPress={() => setPicking(true)}>
        <Text>Pick from backlog</Text>
      </Button>

      <PickQuestSheet
        open={picking}
        date={date}
        full={room === 0}
        energy={energy}
        onClose={() => setPicking(false)}
        onPick={(task) => {
          setPicking(false);
          void putOnToday(task);
        }}
      />
    </Screen>
  );
}

/** Starts 10 minutes of focus on the quest, unless they already run, and opens the timer (#58). */
function openFocus(questId: string) {
  if (!isFocusing(questId)) {
    startFocus(questId, DEFAULT_FOCUS_MINUTES);
  }
  router.push({ pathname: "/focus/[questId]", params: { questId } });
}

/** "Streak: 3 weeks", and the rest week if the user rests (rules Q28, Q29). */
function streakText(weeks: number, resting?: string): string {
  const text = `Streak: ${weeks} ${weeks === 1 ? "week" : "weeks"}`;
  return resting ? `${text} · ${resting}` : text;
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

/**
 * Low · Normal · High, with nothing chosen at first. Tapping the chosen level
 * again clears it; without a level nothing is sorted out.
 */
function EnergyCheckIn({ energy, onChange }: { energy: Energy | null; onChange: (energy: Energy | null) => void }) {
  return (
    <View className="gap-2">
      <Text variant="overline" role="heading" aria-level={2} className="px-1">
        Energy today
      </Text>
      <Segmented hue={HUE} none={energy === null}>
        {ENERGY_LEVELS.map(({ value, label }) => (
          <KindButton
            key={value}
            label={label}
            active={energy === value}
            onPress={() => onChange(energy === value ? null : value)}
          />
        ))}
      </Segmented>
    </View>
  );
}
