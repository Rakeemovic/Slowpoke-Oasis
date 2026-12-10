import { Repeat } from "lucide-react-native";
import { useCallback } from "react";

import { tasks } from "@/api/endpoints";
import type { Routine, TaskCategory } from "@/api/types";
import { EmptyState } from "@/components/empty-state";
import { ErrorMessage } from "@/components/error-message";
import { FloatingAction } from "@/components/floating-action";
import { ListRow, ListSection } from "@/components/list";
import { Screen } from "@/components/screen";
import { Skeleton } from "@/components/ui/skeleton";
import { useLoader } from "@/hooks/use-loader";
import { moduleHue } from "@/lib/hues";
import { useLexicon } from "@/lib/lexicon";
import { sizeLabel } from "@/lib/quests";
import { describeRhythm } from "@/lib/routines";
import { cn } from "@/lib/utils";

const HUE = moduleHue("quests");

/**
 * Every routine of the user, active ones first, then archived ones. Tapping a
 * routine opens it to edit, archive or bring it back. Its quests show up on
 * Today on their weekdays (rule Q25).
 */
export default function RoutinesScreen() {
  const { t } = useLexicon();
  const { data, error, loading, reload } = useLoader(
    useCallback(() => Promise.all([tasks.routines.list(), tasks.categories()]), []),
  );
  const [routines, categories] = data ?? [[], []];
  const groups = [
    { title: "Active", items: routines.filter((r) => !r.archived) },
    { title: "Archived", items: routines.filter((r) => r.archived) },
  ];

  return (
    <Screen floating={<FloatingAction label="New routine" href="/routines/new" />}>
      {loading && !data && <Skeleton className="h-40 rounded-2xl" />}
      <ErrorMessage message={error} onRetry={reload} />
      {data && routines.length === 0 && (
        <EmptyState
          icon={Repeat}
          hue={HUE}
          title="No routines yet"
          text={`A routine is a ${t("quest").toLowerCase()} that comes back on fixed weekdays, like watering the plants every Monday. It shows up on Today on its days.`}
        />
      )}
      {groups.map(
        (g) =>
          g.items.length > 0 && (
            <ListSection key={g.title} title={g.title}>
              {g.items.map((r) => (
                <ListRow
                  key={r.id}
                  icon={Repeat}
                  hue={HUE}
                  title={r.title}
                  subtitle={details(r, categories)}
                  className={cn(r.archived && "opacity-60")}
                  href={{ pathname: "/routines/[routineId]", params: { routineId: r.id } }}
                />
              ))}
            </ListSection>
          ),
      )}
    </Screen>
  );
}

function details(r: Routine, categories: TaskCategory[]): string {
  const category = categories.find((c) => c.id === r.category_id)?.name;
  return [describeRhythm(r), sizeLabel(r.points), category].filter(Boolean).join(" · ");
}
