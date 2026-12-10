import { useState } from "react";
import { toast } from "sonner-native";

import { tasks } from "@/api/endpoints";
import type { Task } from "@/api/types";
import { today } from "@/lib/dates";
import { errorMessage } from "@/lib/errors";
import { useLexicon } from "@/lib/lexicon";

/**
 * What a quest list does with one quest: tick it off or open it again, check
 * off its first step, and put it on Today or take it off. One quest at a time is busy; a failure
 * (e.g. Today is full, rule Q13) shows as a toast. `reload` runs after every
 * change.
 */
export function useQuestActions(reload: () => Promise<unknown>) {
  const { t } = useLexicon();
  const [busyId, setBusyId] = useState<string>();

  async function run(task: Task, action: () => Promise<unknown>, done?: string) {
    setBusyId(task.id);
    try {
      await action();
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
    /** Ticks an open quest off; opens a done one again (on Today it must fit, rule Q13). */
    toggle: (task: Task) =>
      run(task, () =>
        task.done_at === null ? tasks.complete(task.id) : tasks.reopen(task.id, today()),
        task.done_at === null ? `${t("quest")} done` : undefined,
      ),
    /** Checks off the first step; Today then shows the quest itself (rule Q22). */
    checkFirstStep: (task: Task) =>
      run(task, () => tasks.update(task.id, { first_step_done: true }, today()), "First step done"),
    putOnToday: (task: Task) => run(task, () => tasks.putOnToday(task.id, today()), `“${task.title}” is on Today`),
    /** Back to the backlog, without any mark. */
    later: (task: Task) => run(task, () => tasks.takeOffToday(task.id), `“${task.title}” moved to the backlog`),
  };
}
