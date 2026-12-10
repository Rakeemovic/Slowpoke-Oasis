import { Repeat } from "lucide-react-native";
import { useCallback, useState } from "react";

import { tasks } from "@/api/endpoints";
import type { Routine, TaskCategory } from "@/api/types";
import { EmptyState } from "@/components/empty-state";
import { ErrorMessage } from "@/components/error-message";
import { FloatingAction } from "@/components/floating-action";
import { ListRow, ListSection } from "@/components/list";
import { Screen } from "@/components/screen";
import { SwitchRow } from "@/components/switch-row";
import { Skeleton } from "@/components/ui/skeleton";
import { useLoader } from "@/hooks/use-loader";
import { today } from "@/lib/dates";
import { errorMessage } from "@/lib/errors";
import { moduleHue } from "@/lib/hues";
import { useLexicon } from "@/lib/lexicon";
import { sizeLabel } from "@/lib/quests";
import { describeRhythm } from "@/lib/routines";
import { cn } from "@/lib/utils";

const HUE = moduleHue("quests");

/**
 * Every routine of the user, active ones first, then archived ones. Tapping a
 * routine opens it to edit, archive or bring it back. Its quests show up on
 * Today on their weekdays (rule Q25). The switch at the top makes this week
 * a rest week, which pauses the streak (rule Q29).
 */
export default function RoutinesScreen() {
  const { t } = useLexicon();
  const { data, error, loading, reload } = useLoader(
    // Today brings the streak, and with it whether this week is a rest week.
    useCallback(() => Promise.all([tasks.routines.list(), tasks.categories(), tasks.today(today())]), []),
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
      {/* Keyed by the loaded state, so a reload after a change elsewhere starts from it. */}
      {data && routines.length > 0 && <RestWeekSwitch key={String(data[2].streak.resting)} resting={data[2].streak.resting} />}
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

/** Rests this week or takes it back; saved at once. */
function RestWeekSwitch({ resting }: { resting: boolean }) {
  const { t } = useLexicon();
  const [checked, setChecked] = useState(resting);
  const [error, setError] = useState<string>();

  async function change(next: boolean) {
    setChecked(next);
    setError(undefined);
    try {
      await tasks.setResting(next, today());
    } catch (e) {
      setChecked(!next);
      setError(errorMessage(e));
    }
  }

  return (
    <>
      <SwitchRow
        label={t("restWeek")}
        description="Pauses your streak: this week neither counts nor breaks it. Routines still show up, and if you do them all, the week counts."
        checked={checked}
        onCheckedChange={(next) => void change(next)}
      />
      <ErrorMessage message={error} />
    </>
  );
}

function details(r: Routine, categories: TaskCategory[]): string {
  const category = categories.find((c) => c.id === r.category_id)?.name;
  return [describeRhythm(r), sizeLabel(r.points), category].filter(Boolean).join(" · ");
}
