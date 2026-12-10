import { router, Stack } from "expo-router";
import { Check, Coins, Flame, Layers, Swords } from "lucide-react-native";
import { useState } from "react";
import { View } from "react-native";
import { toast } from "sonner-native";

import { auth, tasks } from "@/api/endpoints";
import { ErrorMessage } from "@/components/error-message";
import { FormField } from "@/components/form-field";
import { ListRow, ListSection } from "@/components/list";
import { Screen } from "@/components/screen";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { Text } from "@/components/ui/text";
import { WeeklyPath } from "@/components/weekly-path";
import { WeeklyReviewCard } from "@/components/weekly-review-card";
import { useLoader } from "@/hooks/use-loader";
import { celebrateLevel, doneMessage, floorText } from "@/lib/coins";
import { formatDate, shiftDay, today } from "@/lib/dates";
import { errorMessage } from "@/lib/errors";
import { GOLD_HUE, moduleHue } from "@/lib/hues";
import { useLexicon } from "@/lib/lexicon";

const HUE = moduleHue("quests");
const PATH_SIZE = 3;

// Loaded outside the component, so the loader stays stable without useCallback.
const loadCampfire = () => Promise.all([tasks.weeklyRest(today()), auth.me()]);

/**
 * The weekly rest at the campfire (#80): a report of the week before the rest
 * day that only counts what went well, a link to the budget reflection while
 * one is open, and the optional weekly path of up to three intentions.
 * Finishing pays 2 coins once per rest day (rules Q31-Q33).
 */
export default function CampfireScreen() {
  const { t } = useLexicon();
  const { data, error, loading, reload } = useLoader(loadCampfire);
  const [path, setPath] = useState<string[]>(Array(PATH_SIZE).fill(""));
  const [busy, setBusy] = useState(false);
  const header = <Stack.Screen options={{ title: t("campfire") }} />;

  if (!data) {
    return (
      <Screen>
        {header}
        {loading && <Skeleton className="h-56 rounded-2xl" />}
        <ErrorMessage message={error} onRetry={reload} />
      </Screen>
    );
  }
  const [rest, me] = data;
  const coins = t("coins").toLowerCase();

  async function finish() {
    setBusy(true);
    try {
      const paid = await tasks.completeWeeklyRest(today(), path);
      toast.success(doneMessage(`${t("homecoming")}!`, paid, t));
      celebrateLevel(paid, t);
      router.back();
    } catch (e) {
      toast.error(errorMessage(e));
      setBusy(false);
    }
  }

  return (
    <Screen>
      {header}
      <View className="px-1">
        <Text variant="overline" role="heading" aria-level={2}>
          Your week
        </Text>
        <Text variant="muted">{`${formatDate(rest.from)} – ${formatDate(rest.until)}`}</Text>
      </View>
      <ListSection>
        <ListRow icon={Swords} hue={HUE} title={`${t("quests")} done`} trailing={<Text>{rest.quests.length}</Text>} />
        <ListRow icon={Coins} hue={GOLD_HUE} title={`${t("coins")} earned`} trailing={<Text>{rest.coins}</Text>} />
        <ListRow icon={Flame} hue={HUE} title="Streak" trailing={<Text>{weeksText(rest.streak_weeks)}</Text>} />
        <ListRow icon={Layers} hue={GOLD_HUE} title={floorText(rest.level, rest.layer, t)} />
      </ListSection>
      {rest.quests.length > 0 ? (
        <ListSection title={`${t("quests")} you finished`}>
          {rest.quests.map((quest) => (
            <ListRow key={quest.id} icon={Check} hue={HUE} title={quest.title} />
          ))}
        </ListSection>
      ) : (
        <Text variant="muted" className="px-1">
          A quiet week. Resting is part of the journey too.
        </Text>
      )}

      {me.personal_ledger_id && <WeeklyReviewCard ledgerId={me.personal_ledger_id} />}

      {rest.due ? (
        <View className="gap-3">
          <View className="px-1">
            <Text variant="overline" role="heading" aria-level={2}>
              {t("weeklyPath")}
            </Text>
            <Text variant="muted">Optional: up to three intentions for the coming week.</Text>
          </View>
          {path.map((value, index) => (
            <FormField
              key={index}
              label={`Intention ${index + 1}`}
              value={value}
              maxLength={200}
              onChangeText={(text) => setPath((old) => old.map((v, i) => (i === index ? text : v)))}
            />
          ))}
          <Button onPress={() => void finish()} disabled={busy}>
            <Text>{`Finish ${t("weeklyRest").toLowerCase()} · +2 ${coins}`}</Text>
          </Button>
        </View>
      ) : (
        <>
          {rest.path.length > 0 && <WeeklyPath title={t("weeklyPath")} path={rest.path} />}
          <Text variant="muted" className="px-1">
            {`Done for this week. The next ${t("weeklyRest").toLowerCase()} opens on ${formatDate(shiftDay(rest.rest_on, 7))}.`}
          </Text>
        </>
      )}
    </Screen>
  );
}

function weeksText(weeks: number): string {
  return `${weeks} ${weeks === 1 ? "week" : "weeks"}`;
}
