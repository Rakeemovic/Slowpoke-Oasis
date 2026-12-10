import { Link } from "expo-router";
import { CakeSlice, Coffee, Flame, Soup, type LucideIcon } from "lucide-react-native";
import { useState } from "react";
import { Pressable, View } from "react-native";
import { toast } from "sonner-native";

import { tasks, teahouse } from "@/api/endpoints";
import type { Course, Redemption, Reward } from "@/api/types";
import { ErrorMessage } from "@/components/error-message";
import { FloatingAction } from "@/components/floating-action";
import { IconTile } from "@/components/icon-tile";
import { ListRow, ListSection } from "@/components/list";
import { Screen } from "@/components/screen";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { Text } from "@/components/ui/text";
import { useLoader } from "@/hooks/use-loader";
import { formatDate, today } from "@/lib/dates";
import { errorMessage } from "@/lib/errors";
import { GOLD_HUE, moduleHue } from "@/lib/hues";
import { useLexicon } from "@/lib/lexicon";
import { COURSES } from "@/lib/teahouse";

const HUE = moduleHue("oasis");
const COURSE_ICONS: Record<Course, LucideIcon> = { tea: Coffee, meal: Soup, sweets: CakeSlice };

// Loaded outside the component, so the loader stays stable without useCallback.
const loadTeahouse = () => Promise.all([teahouse.rewards(), tasks.coins(), teahouse.history(today())]);

/**
 * The Oasis, for now its teahouse (#65): the user's own rewards by course,
 * redeemed with coins at once, without anyone confirming. A reward the
 * balance does not cover says how many coins are missing. A toast offers to
 * undo a redemption, and "Recently enjoyed" can undo it all day (rule G11).
 * The campfire, the weekly rest (#80), is reachable from here at any time.
 */
export default function OasisScreen() {
  const { t } = useLexicon();
  const { data, error, loading, reload } = useLoader(loadTeahouse);
  const [busyId, setBusyId] = useState<string>();
  const coins = t("coins").toLowerCase();

  async function act(id: string, action: () => Promise<void>) {
    setBusyId(id);
    try {
      await action();
      await reload();
    } catch (e) {
      toast.error(errorMessage(e));
    } finally {
      setBusyId(undefined);
    }
  }

  const undo = (redemptionId: string) =>
    act(redemptionId, async () => {
      await teahouse.undo(redemptionId, today());
      toast.success(`${t("coins")} returned`);
    });

  const redeem = (reward: Reward) =>
    act(reward.id, async () => {
      const { id } = await teahouse.redeem(reward.id, today());
      toast.success(`Enjoy: ${reward.name} · −${reward.price} ${coins}`, {
        action: { label: "Undo", onClick: () => void undo(id) },
      });
    });

  if (!data) {
    return (
      <Screen>
        {loading && <Skeleton className="h-56 rounded-2xl" />}
        <ErrorMessage message={error} onRetry={reload} />
      </Screen>
    );
  }
  const [rewards, wallet, history] = data;

  return (
    <Screen floating={<FloatingAction label="New reward" href="/rewards/new" />}>
      <ListSection>
        <ListRow
          icon={Flame}
          hue={HUE}
          title={t("campfire")}
          subtitle={`${t("weeklyRest")} and ${t("weeklyPath").toLowerCase()}`}
          href="/campfire"
        />
      </ListSection>

      <View className="flex-row items-center gap-3 px-1">
        <View className="flex-1">
          <Text variant="overline" role="heading" aria-level={2}>
            {t("teahouse")}
          </Text>
          <Text variant="muted">Treat yourself with what you earned.</Text>
        </View>
        <Text aria-label={`Balance: ${wallet.balance} ${coins}`} className="font-display text-2xl text-gold">
          {`${wallet.balance} ${coins}`}
        </Text>
      </View>

      {rewards.length === 0 && (
        <Text variant="muted" className="px-1">
          No rewards yet. Add a small one, like a fancy tea, and a rare one, like a cinema evening.
        </Text>
      )}
      {COURSES.map(({ course }) => {
        const items = rewards.filter((r) => r.course === course);
        return (
          items.length > 0 && (
            <ListSection key={course} title={t(course)}>
              {items.map((reward) => (
                <RewardRow
                  key={reward.id}
                  reward={reward}
                  icon={COURSE_ICONS[course]}
                  missing={reward.price - wallet.balance}
                  coins={coins}
                  busy={busyId === reward.id}
                  onRedeem={() => void redeem(reward)}
                />
              ))}
            </ListSection>
          )
        );
      })}

      {history.length > 0 && (
        <ListSection title="Recently enjoyed">
          {history.map((item) => (
            <HistoryRow key={item.id} item={item} coins={coins} busy={busyId === item.id} onUndo={() => void undo(item.id)} />
          ))}
        </ListSection>
      )}
    </Screen>
  );
}

/** A reward: the row opens it to edit, the button beside it redeems it. */
function RewardRow({
  reward,
  icon,
  missing,
  coins,
  busy,
  onRedeem,
}: {
  reward: Reward;
  icon: LucideIcon;
  missing: number;
  coins: string;
  busy: boolean;
  onRedeem: () => void;
}) {
  const short = missing > 0;
  return (
    <View className="min-h-14 flex-row items-center">
      <Link href={{ pathname: "/rewards/[rewardId]", params: { rewardId: reward.id } }} asChild>
        <Pressable
          role="link"
          className="min-h-14 flex-1 flex-row items-center gap-3 py-3 pl-4 pr-2 active:bg-accent web:hover:bg-accent/50">
          <IconTile icon={icon} hue={GOLD_HUE} />
          <View className="flex-1 gap-0.5">
            <Text className="font-medium" numberOfLines={2}>
              {reward.name}
            </Text>
            <Text variant="muted">{`${reward.price} ${coins}`}</Text>
          </View>
        </Pressable>
      </Link>
      <Button
        variant={short ? "ghost" : "outline"}
        size="sm"
        onPress={onRedeem}
        disabled={short || busy}
        aria-label={short ? `${reward.name}: ${missing} more ${coins} needed` : `Redeem ${reward.name}`}
        className={short ? "mr-2" : `mr-2 ${HUE.border}`}>
        <Text className={short ? "text-muted-foreground" : HUE.icon}>{short ? `${missing} more` : "Redeem"}</Text>
      </Button>
    </View>
  );
}

function HistoryRow({ item, coins, busy, onUndo }: { item: Redemption; coins: string; busy: boolean; onUndo: () => void }) {
  return (
    <ListRow
      title={item.name}
      subtitle={`${formatDate(item.redeemed_on)} · ${item.price} ${coins}`}
      trailing={
        item.can_undo && (
          <Button variant="ghost" size="sm" onPress={onUndo} disabled={busy} aria-label={`Undo ${item.name}`}>
            <Text className="text-muted-foreground">Undo</Text>
          </Button>
        )
      }
    />
  );
}
