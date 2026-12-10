import { router, useLocalSearchParams } from "expo-router";
import { useColorScheme } from "nativewind";
import { useCallback, useEffect, useState } from "react";
import { ActivityIndicator, Vibration, View } from "react-native";

import { tasks } from "@/api/endpoints";
import type { Task } from "@/api/types";
import { ErrorMessage } from "@/components/error-message";
import { CircularProgress } from "@/components/magic/circular-progress";
import { currentStep } from "@/components/quest-row";
import { Screen } from "@/components/screen";
import { StopsSlider } from "@/components/stops-slider";
import { Button } from "@/components/ui/button";
import { Text } from "@/components/ui/text";
import { useLoader } from "@/hooks/use-loader";
import { useQuestActions } from "@/hooks/use-quest-actions";
import {
  DEFAULT_FOCUS_MINUTES,
  FOCUS_STOPS,
  focusMinutes,
  minutesText,
  readFocus,
  startFocus,
  stopFocus,
  type FocusTimer,
} from "@/lib/focus";
import { moduleHue } from "@/lib/hues";
import { THEME } from "@/lib/theme";

const HUE = moduleHue("quests");
const PIE = 240;

/**
 * The visual focus timer (#58): a pie that shrinks as the time runs out, no
 * digits on screen (a screen reader hears the minutes left). The slider sets
 * the length and restarts the timer with it. "Stop" ends it at any time
 * without any consequence; leaving the screen keeps it running, because its
 * end time is stored on the device. When the time is up the phone vibrates
 * once and offers to check the quest (or its current step) off.
 */
export default function FocusScreen() {
  const { questId } = useLocalSearchParams<{ questId: string }>();
  const task = useLoader(useCallback(() => tasks.get(questId), [questId]));
  const [timer, setTimer] = useState(() => ownTimer(questId));
  const now = useNow(timer);

  const restart = (minutes: number) => setTimer(startFocus(questId, minutes));
  const leave = () => {
    stopFocus();
    if (router.canGoBack()) {
      router.back();
    } else {
      router.replace("/quests");
    }
  };

  if (!task.data) {
    return (
      <Screen>
        {task.loading && <ActivityIndicator />}
        <ErrorMessage message={task.error} onRetry={task.reload} />
      </Screen>
    );
  }
  const up = timer !== null && now >= timer.endsAt;
  return (
    <Screen>
      <Heading task={task.data} />
      <Pie timer={timer} now={now} />
      <StopsSlider
        stops={FOCUS_STOPS}
        value={timer ? focusMinutes(timer) : DEFAULT_FOCUS_MINUTES}
        label="Length"
        valueText={minutesText}
        fillClassName={HUE.fill}
        onChange={restart}
      />
      <Text variant="muted" className="-mt-4 text-center">
        {timer ? `${minutesText(focusMinutes(timer))} · moving the slider starts again` : "Pick a length"}
      </Text>
      {!timer && (
        <Button onPress={() => restart(DEFAULT_FOCUS_MINUTES)}>
          <Text>{`Start ${minutesText(DEFAULT_FOCUS_MINUTES)}`}</Text>
        </Button>
      )}
      {timer && !up && (
        <Button variant="outline" onPress={leave}>
          <Text>Stop</Text>
        </Button>
      )}
      {up && <TimeUp task={task.data} reload={task.reload} onMore={() => restart(5)} onClose={leave} />}
    </Screen>
  );
}

/** The quest, or the step it shows on Today, large; the quest small above a step. */
function Heading({ task }: { task: Task }) {
  const step = currentStep(task, () => {}, () => {});
  return (
    <View className="gap-1">
      {step && <Text variant="muted">{task.title}</Text>}
      <Text role="heading" aria-level={2} className="font-heading text-2xl">
        {step?.title ?? task.title}
      </Text>
    </View>
  );
}

function Pie({ timer, now }: { timer: FocusTimer | null; now: number }) {
  const { colorScheme } = useColorScheme();
  const theme = THEME[colorScheme === "light" ? "light" : "dark"];
  const left = timer ? Math.max(0, timer.endsAt - now) : 0;
  const fraction = timer ? left / (timer.endsAt - timer.startedAt) : 1;
  const minutes = Math.ceil(left / 60_000);
  const label = !timer ? "Not started" : left === 0 ? "Time's up" : `About ${minutesText(minutes)} left`;
  return (
    <View role="timer" aria-label={label} className="items-center py-2">
      <CircularProgress fraction={fraction} color={theme.quests} trackColor={theme.muted} size={PIE} strokeWidth={PIE / 2} cap="butt" />
    </View>
  );
}

/** "Time's up": check it off (with the usual coins), five more minutes, or close. */
function TimeUp({
  task,
  reload,
  onMore,
  onClose,
}: {
  task: Task;
  reload: () => Promise<unknown>;
  onMore: () => void;
  onClose: () => void;
}) {
  const { busyId, toggle, checkFirstStep, checkNextStep } = useQuestActions(reload);
  const open = task.done_at === null;
  const step = currentStep(task, () => checkFirstStep(task), () => checkNextStep(task));

  async function markDone() {
    await (step ? step.check() : toggle(task));
    onClose();
  }

  return (
    <View className="gap-3">
      <Text className="text-center font-heading text-xl">Time&apos;s up, nice focus</Text>
      {open && (
        <Button onPress={() => void markDone()} disabled={busyId === task.id}>
          <Text>{step ? `Mark ${step.label.toLowerCase()} done` : "Mark done"}</Text>
        </Button>
      )}
      <Button variant="outline" onPress={onMore}>
        <Text>5 more min</Text>
      </Button>
      <Button variant="ghost" onPress={onClose}>
        <Text>Close</Text>
      </Button>
    </View>
  );
}

/** The stored timer, if it belongs to this quest. */
function ownTimer(questId: string): FocusTimer | null {
  const timer = readFocus();
  return timer?.questId === questId ? timer : null;
}

/**
 * The current time, ticking every second while the timer runs. Vibrates once
 * when the time runs out on this screen, not when it opens after the end.
 */
function useNow(timer: FocusTimer | null): number {
  const [now, setNow] = useState(Date.now);
  useEffect(() => {
    // A restarted timer ends later than the last tick, so `now` needs no reset here.
    if (!timer || Date.now() >= timer.endsAt) {
      return;
    }
    const id = setInterval(() => {
      const next = Date.now();
      setNow(next);
      if (next >= timer.endsAt) {
        clearInterval(id);
        Vibration.vibrate(400);
      }
    }, 1000);
    return () => clearInterval(id);
  }, [timer]);
  return now;
}
