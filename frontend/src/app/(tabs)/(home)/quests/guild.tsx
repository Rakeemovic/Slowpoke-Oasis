import { Users } from "lucide-react-native";
import { useCallback, useState } from "react";
import { View } from "react-native";
import { toast } from "sonner-native";

import { auth, households } from "@/api/endpoints";
import type { Task } from "@/api/types";
import { ConfirmPanel } from "@/components/confirm-panel";
import { EmptyState } from "@/components/empty-state";
import { ErrorMessage } from "@/components/error-message";
import { KindButton, Segmented } from "@/components/kind-button";
import { ListRow, ListSection } from "@/components/list";
import { Screen } from "@/components/screen";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { Text } from "@/components/ui/text";
import { useLoader } from "@/hooks/use-loader";
import { errorMessage } from "@/lib/errors";
import { moduleHue } from "@/lib/hues";
import { useLexicon } from "@/lib/lexicon";

/** How many done quests the board shows. */
const DONE_SHOWN = 20;
// shortcut: open quests load in one page of the server maximum; page them once a board grows past 500.
const OPEN_LIMIT = 500;

const loadHouseholds = async () => {
  const [list, me] = await Promise.all([households.list(), auth.me()]);
  return { list, userId: me.user_id };
};

/**
 * The household quest board (rules H1–H7): quests reported done wait for
 * another member to confirm them, open ones wait for someone to take them,
 * taken ones name their holder, and the last done ones close the list. With
 * more than one household a switch on top picks the board. New quests come
 * through the "+" in the bottom bar.
 */
export default function GuildScreen() {
  const { t } = useLexicon();
  const start = useLoader(loadHouseholds);
  const [picked, setPicked] = useState<string>();
  const household = start.data?.list.find((h) => h.id === picked) ?? start.data?.list[0];

  if (!start.data) {
    return (
      <Screen>
        {start.loading && <Skeleton className="h-40 rounded-2xl" />}
        <ErrorMessage message={start.error} onRetry={start.reload} />
      </Screen>
    );
  }
  if (!household) {
    return (
      <Screen>
        <EmptyState
          icon={Users}
          hue={moduleHue("quests")}
          title={`No ${t("guild").toLowerCase()} yet`}
          text={`Create a ${t("guild").toLowerCase()} under Me to share ${t("quests").toLowerCase()} with others.`}
        />
      </Screen>
    );
  }

  return (
    <Screen>
      {start.data.list.length > 1 && (
        <Segmented hue={moduleHue("quests")}>
          {start.data.list.map((h) => (
            <KindButton key={h.id} label={h.name} active={h === household} onPress={() => setPicked(h.id)} />
          ))}
        </Segmented>
      )}
      <Board key={household.id} householdId={household.id} userId={start.data.userId} />
    </Screen>
  );
}

function Board({ householdId, userId }: { householdId: string; userId: string }) {
  const { t } = useLexicon();
  const board = useLoader(
    useCallback(async () => {
      const [open, done, members] = await Promise.all([
        households.quests.list(householdId, OPEN_LIMIT, 0, "open"),
        households.quests.list(householdId, DONE_SHOWN, 0, "done"),
        households.members(householdId),
      ]);
      return { open, done, members };
    }, [householdId]),
  );
  const [busyId, setBusyId] = useState<string>();
  const [confirming, setConfirming] = useState<Task>();

  if (!board.data) {
    return (
      <>
        {board.loading && <Skeleton className="h-40 rounded-2xl" />}
        <ErrorMessage message={board.error} onRetry={board.reload} />
      </>
    );
  }

  const { open, done, members } = board.data;
  // A done quest keeps a holder who left since; their open ones went back to the board.
  const name = (id: string | null) =>
    id === null
      ? undefined
      : id === userId
        ? "You"
        : (members.find((m) => m.user_id === id)?.username ?? "Former member");
  const mayConfirm = members.find((m) => m.user_id === userId)?.can_confirm ?? false;
  const toConfirm = open.filter((q) => q.reported_at !== null);
  const free = open.filter((q) => q.assignee_id === null);
  const taken = open.filter((q) => q.assignee_id !== null && q.reported_at === null);

  async function run(quest: Task, action: () => Promise<void>, message: string) {
    setBusyId(quest.id);
    try {
      await action();
      toast.success(message);
      setConfirming(undefined);
      await board.reload();
    } catch (e) {
      toast.error(errorMessage(e));
    } finally {
      setBusyId(undefined);
    }
  }

  const confirmRow = (quest: Task) => {
    const own = quest.assignee_id === userId;
    return (
      <View key={quest.id}>
        <ListRow
          title={quest.title}
          subtitle={own ? "Waiting for confirmation" : `Done by ${name(quest.assignee_id)}`}
          trailing={
            !own &&
            mayConfirm && (
              <Button
                size="sm"
                variant="outline"
                onPress={() => setConfirming(quest)}
                disabled={busyId === quest.id}
                aria-label={`Confirm: ${quest.title}`}>
                <Text>Confirm</Text>
              </Button>
            )
          }
        />
        {confirming?.id === quest.id && (
          <View className="px-4 pb-3">
            <ConfirmPanel
              tone="default"
              message={`Confirm that ${name(quest.assignee_id)} finished “${quest.title}”? This cannot be undone.`}
              confirmLabel="Confirm"
              busy={busyId === quest.id}
              onConfirm={() =>
                void run(quest, () => households.quests.confirm(householdId, quest.id), `${t("quest")} confirmed`)
              }
              onCancel={() => setConfirming(undefined)}
            />
          </View>
        )}
      </View>
    );
  };

  if (open.length === 0 && done.length === 0) {
    return (
      <EmptyState
        icon={Users}
        hue={moduleHue("quests")}
        title="The board is empty"
        text={`Add a ${t("quest").toLowerCase()} for everyone with the + below.`}
      />
    );
  }

  return (
    <>
      {toConfirm.length > 0 && <ListSection title="To confirm">{toConfirm.map(confirmRow)}</ListSection>}
      {free.length > 0 && (
        <ListSection title="Open">
          {free.map((quest) => (
            <ListRow
              key={quest.id}
              title={quest.title}
              trailing={
                <Button
                  size="sm"
                  variant="outline"
                  onPress={() =>
                    void run(quest, () => households.quests.take(householdId, quest.id), `${t("quest")} taken`)
                  }
                  disabled={busyId === quest.id}
                  aria-label={`Take: ${quest.title}`}>
                  <Text>Take</Text>
                </Button>
              }
            />
          ))}
        </ListSection>
      )}
      {taken.length > 0 && (
        <ListSection title="Taken">
          {taken.map((quest) => (
            <ListRow
              key={quest.id}
              title={quest.title}
              subtitle={name(quest.assignee_id)}
            />
          ))}
        </ListSection>
      )}
      {done.length > 0 && (
        <ListSection title="Done">
          {done.map((quest) => (
            <ListRow key={quest.id} title={quest.title} subtitle={name(quest.assignee_id)} />
          ))}
        </ListSection>
      )}
      <ErrorMessage message={board.error} onRetry={board.reload} />
    </>
  );
}
