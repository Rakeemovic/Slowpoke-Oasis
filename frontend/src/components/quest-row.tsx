import { Link } from "expo-router";
import { Check, ChevronRight, Shield, Timer } from "lucide-react-native";
import { Pressable, View } from "react-native";

import type { Task } from "@/api/types";
import { HeadStartBar } from "@/components/head-start-bar";
import { Button } from "@/components/ui/button";
import { Icon } from "@/components/ui/icon";
import { Text } from "@/components/ui/text";
import { moduleHue } from "@/lib/hues";
import { useLexicon } from "@/lib/lexicon";
import { cn } from "@/lib/utils";

const HUE = moduleHue("quests");

/**
 * One quest in a list: a round check box to tick it off (or open it again)
 * and the rest of the row, which opens the quest to edit it. Two targets in
 * one row, so ticking a quest off never opens it by mistake. On Today an
 * open quest also has "Later", which returns it to the backlog, and an
 * unchecked first step stands in for the quest: large, with the quest's title
 * small above it; its check box checks off only the step. Once the first step
 * is done, the next open subtask takes its place the same way (rule Q22). A
 * warden carries a shield and its name in the line below. `onTimer` adds a
 * button for the focus timer (#58), highlighted while it runs.
 */
export function QuestRow({
  task,
  details,
  busy,
  onToggle,
  onLater,
  onFirstStep,
  onNextStep,
  onTimer,
  timing,
  progress,
}: {
  task: Task;
  /** Size, category and dates, see questDetails. */
  details: string;
  busy: boolean;
  onToggle: () => void;
  onLater?: () => void;
  /** Shows an unchecked first step instead of the quest (Today only). */
  onFirstStep?: () => void;
  /** Shows the next open subtask instead of the quest (Today only). */
  onNextStep?: () => void;
  /** Starts the focus timer, or opens it while it runs (`timing`). */
  onTimer?: () => void;
  timing?: boolean;
  /** Shows the progress bar with a head start below a quest with steps (Today, #60). */
  progress?: boolean;
}) {
  const { t } = useLexicon();
  const done = task.done_at !== null;
  // A reported household quest looks checked, but stays open until confirmed (rule H5).
  const checked = done || task.reported_at !== null;
  const step = checked ? undefined : currentStep(task, onFirstStep, onNextStep);
  return (
    <View>
      <View className="min-h-14 flex-row items-center">
        <Pressable
          role="checkbox"
          aria-checked={checked}
          aria-label={step ? `${step.label}: ${step.title}` : task.title}
          disabled={busy}
          onPress={step?.check ?? onToggle}
          hitSlop={4}
          className="h-14 w-14 items-center justify-center active:bg-accent web:hover:bg-accent/50">
          <View
            className={cn(
              "h-6 w-6 items-center justify-center rounded-full border-2",
              // Only colours change between the states (NativeWind, see KindButton).
              checked ? cn(HUE.border, HUE.fill) : "border-muted-foreground bg-transparent",
            )}>
            {checked && <Icon as={Check} size={14} className="text-primary-foreground" />}
          </View>
        </Pressable>
        <Link href={questHref(task)} asChild>
          <Pressable
            role="link"
            className="min-h-14 flex-1 flex-row items-center gap-3 py-3 pr-4 active:bg-accent web:hover:bg-accent/50">
            <View className="flex-1 gap-0.5">
              {!!step && (
                <Text variant="muted" className="text-xs" numberOfLines={1}>
                  {task.title}
                </Text>
              )}
              <Text className={cn("font-medium", done && "text-muted-foreground line-through")} numberOfLines={2}>
                {step?.title ?? task.title}
              </Text>
              {(task.is_warden || !!details) && (
                <View className="flex-row items-center gap-1">
                  {task.is_warden && <Icon as={Shield} size={14} className={HUE.icon} />}
                  <Text variant="muted" numberOfLines={1} className="flex-1">
                    {[task.is_warden && t("warden"), details].filter(Boolean).join(" · ")}
                  </Text>
                </View>
              )}
            </View>
            {!onLater && <Icon as={ChevronRight} size={18} className="text-muted-foreground" />}
          </Pressable>
        </Link>
        {onTimer && !checked && (
          <Button
            variant="ghost"
            size="icon"
            onPress={onTimer}
            aria-label={`${timing ? "Focus timer running" : "Start 10 min"}: ${task.title}`}>
            {/* Only colours change between the states (NativeWind, see KindButton). */}
            <Icon as={Timer} size={20} className={timing ? HUE.icon : "text-muted-foreground"} />
          </Button>
        )}
        {onLater && !checked && (
          <Button variant="ghost" size="sm" onPress={onLater} disabled={busy} aria-label={`Later: ${task.title}`} className="mr-2">
            <Text className="text-muted-foreground">Later</Text>
          </Button>
        )}
      </View>
      {progress && task.subtask_count > 0 && (
        <HeadStartBar
          stepsDone={task.subtasks_done}
          steps={task.subtask_count}
          complete={done}
          className="-mt-1 mb-3 ml-14 mr-4"
        />
      )}
    </View>
  );
}

/** A household quest opens on its board's detail screen, any other in the quest editor. */
export function questHref(task: Task) {
  return task.household_id
    ? {
        pathname: "/households/[householdId]/quests/[questId]" as const,
        params: { householdId: task.household_id, questId: task.id },
      }
    : { pathname: "/quests/[questId]" as const, params: { questId: task.id } };
}

/**
 * The step Today shows instead of the quest: the unchecked first step, then
 * the next open subtask (rule Q22). Only when the list offers to check it off.
 */
export function currentStep(task: Task, onFirstStep?: () => void, onNextStep?: () => void) {
  if (onFirstStep && task.first_step && task.first_step_done_at === null) {
    return { label: "First step", title: task.first_step, check: onFirstStep };
  }
  if (onNextStep && task.next_subtask) {
    return { label: "Next step", title: task.next_subtask.title, check: onNextStep };
  }
  return undefined;
}
