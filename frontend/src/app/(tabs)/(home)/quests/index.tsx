import { Swords } from "lucide-react-native";
import { useCallback, useMemo, useState } from "react";
import { ActivityIndicator, View } from "react-native";
import { toast } from "sonner-native";

import { tasks } from "@/api/endpoints";
import type { Task } from "@/api/types";
import { EmptyState } from "@/components/empty-state";
import { ErrorMessage } from "@/components/error-message";
import { ListSection } from "@/components/list";
import { QuestRow } from "@/components/quest-row";
import { Screen } from "@/components/screen";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { Text } from "@/components/ui/text";
import { useLoader } from "@/hooks/use-loader";
import { usePagedLoader } from "@/hooks/use-paged-loader";
import { today } from "@/lib/dates";
import { errorMessage } from "@/lib/errors";
import { moduleHue } from "@/lib/hues";
import { useLexicon } from "@/lib/lexicon";
import { questDetails } from "@/lib/quests";

// Loaded outside the component, so the loaders stay stable without useCallback.
const loadCategories = () => tasks.categories();

/**
 * Every quest of the user: open ones first (newest first), then the done
 * ones. A quest is ticked off right in the list; tapping it opens it to edit.
 * New quests come through the "+" in the bottom bar.
 */
export default function BacklogScreen() {
  const { t } = useLexicon();
  const list = usePagedLoader(useCallback((limit: number, offset: number) => tasks.list(limit, offset), []));
  const { data: categories } = useLoader(loadCategories);
  const [busyId, setBusyId] = useState<string>();

  const categoryNames = useMemo(() => new Map(categories?.map((c) => [c.id, c.name])), [categories]);
  const now = today();
  const open = list.items?.filter((task) => task.done_at === null) ?? [];
  const done = list.items?.filter((task) => task.done_at !== null) ?? [];

  async function toggle(task: Task) {
    setBusyId(task.id);
    try {
      if (task.done_at === null) {
        await tasks.complete(task.id);
        toast.success(`${t("quest")} done`);
      } else {
        // Reopening can fail when the quest is on Today and Today is full (rule Q13).
        await tasks.reopen(task.id, now);
      }
      await list.reload();
    } catch (e) {
      toast.error(errorMessage(e));
    } finally {
      setBusyId(undefined);
    }
  }

  const row = (task: Task) => (
    <QuestRow
      key={task.id}
      task={task}
      details={questDetails(task, task.category_id ? categoryNames.get(task.category_id) : undefined, now)}
      busy={busyId === task.id}
      onToggle={() => void toggle(task)}
    />
  );

  if (!list.items) {
    return (
      <Screen>
        {list.loading && <Skeleton className="h-40 rounded-2xl" />}
        <ErrorMessage message={list.error} onRetry={list.reload} />
      </Screen>
    );
  }

  return (
    <Screen>
      {list.items.length === 0 ? (
        <EmptyState
          icon={Swords}
          hue={moduleHue("quests")}
          title="Your backlog is empty"
          text={`Add a ${t("quest").toLowerCase()} with the + below. A title is enough; size and the rest can follow.`}
        />
      ) : (
        <>
          {open.length > 0 ? (
            <ListSection title="Open">{open.map(row)}</ListSection>
          ) : (
            <Text variant="muted" className="px-1">{`No open ${t("quests").toLowerCase()}. Well done!`}</Text>
          )}
          {done.length > 0 && <ListSection title="Done">{done.map(row)}</ListSection>}
        </>
      )}
      <ErrorMessage message={list.error} onRetry={list.reload} />
      {list.hasMore && (
        <View className="items-center">
          {list.loadingMore ? (
            <ActivityIndicator />
          ) : (
            <Button variant="outline" onPress={() => void list.loadMore()}>
              <Text>Load more</Text>
            </Button>
          )}
        </View>
      )}
    </Screen>
  );
}
