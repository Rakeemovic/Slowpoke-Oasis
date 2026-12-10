import { Check, ChevronRight } from "lucide-react-native";
import { useCallback, useState } from "react";
import { ActivityIndicator, Pressable, TextInput, View } from "react-native";
import { toast } from "sonner-native";

import { tasks } from "@/api/endpoints";
import type { Subtask, Task } from "@/api/types";
import { ChoicePicker } from "@/components/choice-picker";
import { ErrorMessage } from "@/components/error-message";
import { FormField } from "@/components/form-field";
import { HeadStartBar } from "@/components/head-start-bar";
import { SortableList } from "@/components/sortable-list";
import { SwitchRow } from "@/components/switch-row";
import { Button } from "@/components/ui/button";
import { Icon } from "@/components/ui/icon";
import { Label } from "@/components/ui/label";
import { Text } from "@/components/ui/text";
import { useLoader } from "@/hooks/use-loader";
import { celebrateLevel, doneMessage } from "@/lib/coins";
import { today } from "@/lib/dates";
import { errorMessage } from "@/lib/errors";
import { moduleHue } from "@/lib/hues";
import { useLexicon } from "@/lib/lexicon";
import { sizeLabel, STEP_SIZES } from "@/lib/quests";
import { cn } from "@/lib/utils";

const HUE = moduleHue("quests");
const ROW_HEIGHT = 52;
/** At most this many steps per quest (rule Q17). */
const MAX_STEPS = 30;
const SIZE_CHOICES = STEP_SIZES.map((s) => ({ id: String(s.points), label: s.label }));

/**
 * The steps (subtasks) of a quest, below its form. Unlike the form, every
 * change here is saved at once: checking off, adding, renaming, sizing,
 * deleting, reordering and the warden switch (rules Q16–Q20). The last step
 * checked off completes the quest; `onTaskChanged` then reloads it. While the
 * quest is done, its steps can only be opened again.
 */
export function SubtaskSection({ task, onTaskChanged }: { task: Task; onTaskChanged: () => Promise<unknown> }) {
  const { t } = useLexicon();
  const { data, error, loading, reload } = useLoader(useCallback(() => tasks.subtasks.list(task.id), [task.id]));
  const [busy, setBusy] = useState(false);
  const [editingId, setEditingId] = useState<string>();
  const done = task.done_at !== null;
  const steps = data ?? [];
  const editing = steps.find((s) => s.id === editingId);

  /** Runs one change, then reloads the steps and, if asked, the quest. */
  async function run(action: () => Promise<unknown>, taskToo = false) {
    setBusy(true);
    try {
      await action();
    } catch (e) {
      toast.error(errorMessage(e));
    }
    await Promise.all([reload(), taskToo ? onTaskChanged() : undefined]);
    setBusy(false);
  }

  function toggle(step: Subtask) {
    if (step.done_at === null) {
      void run(async () => {
        const paid = await tasks.subtasks.complete(task.id, step.id);
        if (paid.task_done || paid.coins > 0) {
          toast.success(doneMessage(paid.task_done ? `${t("quest")} done` : "Step done", paid, t));
        }
        celebrateLevel(paid, t);
      }, true);
    } else {
      // Reopens a done quest too (rule Q20).
      void run(() => tasks.subtasks.reopen(task.id, step.id, today()), done);
    }
  }

  function move(from: number, to: number) {
    const ids = steps.map((s) => s.id);
    const [moved] = ids.splice(from, 1);
    ids.splice(to, 0, moved);
    void run(() => tasks.subtasks.reorder(task.id, ids));
  }

  return (
    <View className="gap-3">
      <View className="flex-row items-baseline justify-between">
        <Label>Steps</Label>
        {steps.length > 0 && (
          <Text variant="muted">{`${steps.filter((s) => s.done_at !== null).length} of ${steps.length} done`}</Text>
        )}
      </View>
      {!done && (
        <SwitchRow
          label={t("warden")}
          description={`A big ${t("quest").toLowerCase()}: its steps get sizes of their own.`}
          checked={task.is_warden}
          onCheckedChange={(on) => void run(() => tasks.update(task.id, { is_warden: on }, today()), true)}
        />
      )}
      {steps.length > 0 && (
        <HeadStartBar
          stepsDone={steps.filter((s) => s.done_at !== null).length}
          steps={steps.length}
          complete={done}
        />
      )}
      {loading && !data && <ActivityIndicator />}
      <ErrorMessage message={error} onRetry={reload} />
      {steps.length > 0 && (
        <View className="rounded-2xl border border-border bg-card px-1" aria-label="Steps">
          <SortableList
            items={steps}
            rowHeight={ROW_HEIGHT}
            label={(s) => s.title}
            disabled={done || busy || editing !== undefined}
            onMove={move}
            renderRow={(step) => (
              <StepRow
                step={step}
                warden={task.is_warden}
                // A done quest's steps can only be opened again (rule Q20).
                canToggle={!busy && (!done || step.done_at !== null)}
                canEdit={!done}
                onToggle={() => toggle(step)}
                onEdit={() => setEditingId(step.id)}
              />
            )}
          />
        </View>
      )}
      {editing ? (
        <StepEditor
          key={editing.id}
          step={editing}
          warden={task.is_warden}
          busy={busy}
          onSave={(change) => void run(() => tasks.subtasks.update(task.id, editing.id, change)).then(() => setEditingId(undefined))}
          onDelete={() => void run(() => tasks.subtasks.remove(task.id, editing.id), true).then(() => setEditingId(undefined))}
          onCancel={() => setEditingId(undefined)}
        />
      ) : (
        !done &&
        steps.length < MAX_STEPS && (
          <NewStep busy={busy} onAdd={(title) => run(() => tasks.subtasks.create(task.id, title), true)} />
        )
      )}
    </View>
  );
}

function StepRow({
  step,
  warden,
  canToggle,
  canEdit,
  onToggle,
  onEdit,
}: {
  step: Subtask;
  warden: boolean;
  canToggle: boolean;
  canEdit: boolean;
  onToggle: () => void;
  onEdit: () => void;
}) {
  const checked = step.done_at !== null;
  // Without a size a warden's step counts as XS (rule Q18).
  const size = warden ? (sizeLabel(step.points) ?? "XS") : undefined;
  return (
    <View className="h-full flex-row items-center">
      <Pressable
        role="checkbox"
        aria-checked={checked}
        aria-label={step.title}
        disabled={!canToggle}
        onPress={onToggle}
        className="h-full w-11 items-center justify-center active:bg-accent web:hover:bg-accent/50">
        <View
          className={cn(
            "h-5 w-5 items-center justify-center rounded-full border-2",
            checked ? cn(HUE.border, HUE.fill) : "border-muted-foreground bg-transparent",
          )}>
          {checked && <Icon as={Check} size={12} className="text-primary-foreground" />}
        </View>
      </Pressable>
      <Pressable
        role="button"
        aria-label={`Edit step ${step.title}`}
        disabled={!canEdit}
        onPress={onEdit}
        className="h-full flex-1 flex-row items-center gap-2 pr-3 active:bg-accent web:hover:bg-accent/50">
        <Text numberOfLines={1} className={cn("flex-1", checked && "text-muted-foreground line-through")}>
          {step.title}
        </Text>
        {size && <Text className={cn("text-xs font-medium", HUE.icon)}>{size}</Text>}
        {canEdit && <Icon as={ChevronRight} size={16} className="text-muted-foreground" />}
      </Pressable>
    </View>
  );
}

function NewStep({ busy, onAdd }: { busy: boolean; onAdd: (title: string) => Promise<unknown> }) {
  const [title, setTitle] = useState("");

  async function add() {
    const trimmed = title.trim();
    if (!trimmed) {
      return;
    }
    await onAdd(trimmed);
    setTitle("");
  }

  return (
    <View className="flex-row items-center gap-2">
      <TextInput
        aria-label="New step"
        placeholder="Add a step"
        value={title}
        onChangeText={setTitle}
        onSubmitEditing={() => void add()}
        submitBehavior="submit"
        className="h-11 flex-1 rounded-xl border border-input bg-background px-3 text-base text-foreground placeholder:text-muted-foreground focus:border-ring web:outline-none"
      />
      <Button variant="outline" onPress={() => void add()} disabled={busy || !title.trim()}>
        <Text>Add</Text>
      </Button>
    </View>
  );
}

function StepEditor({
  step,
  warden,
  busy,
  onSave,
  onDelete,
  onCancel,
}: {
  step: Subtask;
  warden: boolean;
  busy: boolean;
  onSave: (change: { title: string; points?: number }) => void;
  onDelete: () => void;
  onCancel: () => void;
}) {
  const [title, setTitle] = useState(step.title);
  const [points, setPoints] = useState(step.points ?? 0);
  const [problem, setProblem] = useState<string>();

  function save() {
    const trimmed = title.trim();
    if (!trimmed) {
      setProblem("Enter a title.");
      return;
    }
    // Only a warden's steps take a size (rule Q18).
    onSave(warden ? { title: trimmed, points } : { title: trimmed });
  }

  return (
    <View className="gap-3 rounded-2xl border border-border bg-card p-4" aria-label="Edit step">
      <FormField label="Step" value={title} onChangeText={setTitle} />
      {warden && (
        <View className="gap-1.5">
          <Label>Size (optional, XS without one)</Label>
          <ChoicePicker
            choices={SIZE_CHOICES}
            selected={points ? String(points) : undefined}
            onSelect={(id) => setPoints(Number(id) === points ? 0 : Number(id))}
            emptyText=""
          />
        </View>
      )}
      <ErrorMessage message={problem} />
      <View className="flex-row flex-wrap gap-2">
        <Button onPress={save} disabled={busy}>
          <Text>Save step</Text>
        </Button>
        <Button variant="outline" onPress={onCancel} disabled={busy}>
          <Text>Cancel</Text>
        </Button>
        <Button variant="ghost" onPress={onDelete} disabled={busy}>
          <Text className="text-destructive">Delete step</Text>
        </Button>
      </View>
    </View>
  );
}
