import { useState } from "react";
import { toast } from "sonner-native";

import { tasks } from "@/api/endpoints";
import type { Task } from "@/api/types";
import { celebrateLevel, doneMessage } from "@/lib/coins";
import { today } from "@/lib/dates";
import { errorMessage } from "@/lib/errors";
import { useLexicon } from "@/lib/lexicon";

/**
 * What a quest list does with one quest: tick it off or open it again, check
 * off its first step or next subtask, and put it on Today or take it off. One quest at a time is busy; a failure
 * (e.g. Today is full, rule Q13) shows as a toast. `reload` runs after every
 * change.
 */
export function useQuestActions(reload: () => Promise<unknown>) {
  const { t } = useLexicon();
  const [busyId, setBusyId] = useState<string>();

  /** Runs action; a text it returns is shown as a toast. */
  async function run(task: Task, action: () => Promise<string | void>) {
    setBusyId(task.id);
    try {
      const done = await action();
      if (done) {
        toast.success(done);
      }
      await reload();
    } catch (e) {
      toast.error(errorMessage(e));
    } finally {
      setBusyId(undefined);
    }
  }

  return {
    busyId,
    /**
     * Ticks an open quest off; opens a done one again (on Today it must fit,
     * rule Q13). A household quest is only reported done until another member
     * confirms it; ticking it again takes the report back (rule H5).
     */
    toggle: (task: Task) =>
      run(task, async () => {
        if (task.done_at !== null) {
          return tasks.reopen(task.id, today());
        }
        if (task.reported_at !== null) {
          await tasks.reopen(task.id, today());
          return "Report taken back";
        }
        const paid = await tasks.complete(task.id);
        if (paid.awaiting_confirmation) {
          return "Reported done, waiting for confirmation";
        }
        celebrateLevel(paid, t);
        return doneMessage(`${t("quest")} done`, paid, t);
      }),
    /** Checks off the first step; Today then shows the quest itself (rule Q22). */
    checkFirstStep: (task: Task) =>
      run(task, async () => {
        await tasks.update(task.id, { first_step_done: true }, today());
        return "First step done";
      }),
    /** Checks off the next open subtask; the last one completes the quest (rules Q20, Q22). */
    checkNextStep: (task: Task) => {
      const step = task.next_subtask;
      if (!step) {
        return Promise.resolve();
      }
      return run(task, async () => {
        const paid = await tasks.subtasks.complete(task.id, step.id);
        celebrateLevel(paid, t);
        return doneMessage(paid.task_done ? `${t("quest")} done` : "Step done", paid, t);
      });
    },
    putOnToday: (task: Task) =>
      run(task, async () => {
        await tasks.putOnToday(task.id, today());
        return `“${task.title}” is on Today`;
      }),
    /** Back to the backlog, without any mark. */
    later: (task: Task) =>
      run(task, async () => {
        await tasks.takeOffToday(task.id);
        return `“${task.title}” moved to the backlog`;
      }),
  };
}
