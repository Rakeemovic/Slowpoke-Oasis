import { router, Stack, useLocalSearchParams } from "expo-router";
import { useCallback, useState } from "react";
import { ActivityIndicator, View } from "react-native";
import { toast } from "sonner-native";

import { auth, households } from "@/api/endpoints";
import type { Member, Task } from "@/api/types";
import { ChoicePicker } from "@/components/choice-picker";
import { ConfirmPanel } from "@/components/confirm-panel";
import { ErrorMessage } from "@/components/error-message";
import { FormField } from "@/components/form-field";
import { ListRow, ListSection } from "@/components/list";
import { QuestSizePicker } from "@/components/quest-size-picker";
import { Screen } from "@/components/screen";
import { Button } from "@/components/ui/button";
import { Label } from "@/components/ui/label";
import { Text } from "@/components/ui/text";
import { useLoader } from "@/hooks/use-loader";
import { isIsoDate, today } from "@/lib/dates";
import { errorMessage } from "@/lib/errors";
import { useLexicon } from "@/lib/lexicon";

/**
 * A quest of the household board (rules H1–H7). Its creator and the owner
 * edit or delete it; the owner hands it to a member; whoever holds it gives
 * it back to the board. While it waits for confirmation nothing changes.
 * Household quests have no category, first step or steps for now.
 */
export default function HouseholdQuestScreen() {
  const { householdId, questId } = useLocalSearchParams<{
    householdId: string;
    questId: string;
  }>();
  const { t } = useLexicon();
  const { data, error, loading, reload } = useLoader(
    useCallback(
      () => Promise.all([households.quests.get(householdId, questId), households.members(householdId), auth.me()]),
      [householdId, questId],
    ),
  );

  if (!data) {
    return (
      <Screen>
        <Stack.Screen options={{ title: t("quest") }} />
        {loading && <ActivityIndicator />}
        <ErrorMessage message={error} onRetry={reload} />
      </Screen>
    );
  }

  const [quest, members, me] = data;
  const isOwner = members.some((m) => m.user_id === me.user_id && m.role === "owner");
  const mayEdit = isOwner || quest.created_by === me.user_id;
  const waiting = quest.reported_at !== null && quest.done_at === null;
  const open = quest.done_at === null && !waiting;

  return (
    <Screen>
      <Stack.Screen options={{ title: t("quest") }} />
      <ListSection>
        <ListRow title="Status" subtitle={status(quest, members, me.user_id)} />
      </ListSection>
      {open && isOwner && <HolderPicker householdId={householdId} quest={quest} members={members} onChanged={reload} />}
      {open && quest.assignee_id === me.user_id && (
        <GiveBack householdId={householdId} quest={quest} onChanged={reload} />
      )}
      {!waiting &&
        (mayEdit ? (
          <>
            <QuestForm householdId={householdId} quest={quest} />
            <DeleteSection householdId={householdId} quest={quest} />
          </>
        ) : (
          <Text variant="muted" className="px-1">
            {`Only its creator and the owner can change this ${t("quest").toLowerCase()}.`}
          </Text>
        ))}
    </Screen>
  );
}

/** Where the quest stands, in one line. */
function status(quest: Task, members: Member[], userId: string): string {
  const holder =
    quest.assignee_id === userId
      ? "you"
      : (members.find((m) => m.user_id === quest.assignee_id)?.username ?? "a former member");
  if (quest.done_at !== null) {
    return quest.assignee_id ? `Done by ${holder}` : "Done";
  }
  if (quest.reported_at !== null) {
    return `Done by ${holder}, waiting for confirmation`;
  }
  return quest.assignee_id ? `Taken by ${holder}` : "Open, nobody has taken it yet";
}

/** The owner hands the quest to a member, or to someone else than its holder (rule H2). */
function HolderPicker({
  householdId,
  quest,
  members,
  onChanged,
}: {
  householdId: string;
  quest: Task;
  members: Member[];
  onChanged: () => Promise<unknown>;
}) {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string>();

  async function assign(userId: string) {
    if (busy || userId === quest.assignee_id) {
      return;
    }
    setBusy(true);
    setError(undefined);
    try {
      await households.quests.assign(householdId, quest.id, userId);
      toast.success(`Handed to ${members.find((m) => m.user_id === userId)?.username}`);
      await onChanged();
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setBusy(false);
    }
  }

  return (
    <View className="gap-1.5">
      <Label>Hand to</Label>
      <ChoicePicker
        choices={members.map((m) => ({ id: m.user_id, label: m.username }))}
        selected={quest.assignee_id ?? undefined}
        onSelect={(id) => void assign(id)}
        emptyText="No members."
      />
      <ErrorMessage message={error} />
    </View>
  );
}

/** The holder puts the quest back on the board (rule H2). */
function GiveBack({
  householdId,
  quest,
  onChanged,
}: {
  householdId: string;
  quest: Task;
  onChanged: () => Promise<unknown>;
}) {
  const { t } = useLexicon();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string>();

  async function giveBack() {
    setBusy(true);
    setError(undefined);
    try {
      await households.quests.giveBack(householdId, quest.id);
      toast.success(`${t("quest")} back on the board`);
      await onChanged();
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setBusy(false);
    }
  }

  return (
    <View className="gap-2">
      <Button variant="outline" onPress={() => void giveBack()} disabled={busy}>
        <Text>Give back</Text>
      </Button>
      <ErrorMessage message={error} />
    </View>
  );
}

function QuestForm({ householdId, quest }: { householdId: string; quest: Task }) {
  const { t } = useLexicon();
  const [title, setTitle] = useState(quest.title);
  const [points, setPoints] = useState(quest.points ?? 0);
  const [dueOn, setDueOn] = useState(quest.due_on ?? "");
  const [note, setNote] = useState(quest.note ?? "");
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState<string>();

  async function save() {
    const trimmed = title.trim();
    const due = dueOn.trim();
    const invalid = !trimmed
      ? "Enter a title."
      : due && !isIsoDate(due)
        ? "Enter the due date as YYYY-MM-DD."
        : undefined;
    setProblem(invalid);
    if (invalid) {
      return;
    }
    setBusy(true);
    try {
      // "" and 0 remove an optional value.
      await households.quests.update(
        householdId,
        quest.id,
        { title: trimmed, points, due_on: due, note: note.trim() },
        today(),
      );
      toast.success(`${t("quest")} saved`);
      router.back();
    } catch (e) {
      setProblem(errorMessage(e));
      setBusy(false);
    }
  }

  return (
    <View className="gap-4">
      <FormField label="Title" value={title} onChangeText={setTitle} />
      <QuestSizePicker points={points} onChange={setPoints} />
      <FormField label="Due date (optional, YYYY-MM-DD)" value={dueOn} onChangeText={setDueOn} autoCapitalize="none" />
      <FormField label="Note (optional)" value={note} onChangeText={setNote} multiline className="h-24 py-3" />
      <ErrorMessage message={problem} />
      <Button onPress={() => void save()} disabled={busy}>
        <Text>Save</Text>
      </Button>
    </View>
  );
}

function DeleteSection({ householdId, quest }: { householdId: string; quest: Task }) {
  const { t } = useLexicon();
  const [confirming, setConfirming] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string>();

  async function remove() {
    setBusy(true);
    try {
      await households.quests.remove(householdId, quest.id);
      toast.success(`${t("quest")} deleted`);
      router.back();
    } catch (e) {
      setError(errorMessage(e));
      setBusy(false);
    }
  }

  return (
    <View className="gap-2">
      {confirming ? (
        <ConfirmPanel
          message={`Delete “${quest.title}” for everyone?`}
          confirmLabel="Delete"
          busy={busy}
          onConfirm={() => void remove()}
          onCancel={() => setConfirming(false)}
        />
      ) : (
        <Button variant="outline" onPress={() => setConfirming(true)}>
          <Text className="text-destructive">{`Delete ${t("quest").toLowerCase()}`}</Text>
        </Button>
      )}
      <ErrorMessage message={error} />
    </View>
  );
}
