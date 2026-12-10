import { Coins, IdCard, Layers } from "lucide-react-native";
import { View } from "react-native";

import { tasks } from "@/api/endpoints";
import type { Coins as CoinsData } from "@/api/types";
import { ErrorMessage } from "@/components/error-message";
import { ListRow, ListSection } from "@/components/list";
import { ProgressRow } from "@/components/progress-row";
import { Screen } from "@/components/screen";
import { Skeleton } from "@/components/ui/skeleton";
import { Text } from "@/components/ui/text";
import { useLoader } from "@/hooks/use-loader";
import { ATTRIBUTES, cardName, floorText } from "@/lib/coins";
import { GOLD_HUE, moduleHue } from "@/lib/hues";
import { useLexicon } from "@/lib/lexicon";

/**
 * The character sheet (#66): floor and layer with the XP still missing to the
 * next floor, the coins to spend, the guild card of the layer and the six
 * attributes. Nothing here can drop or be lost (rules G5, G7), and it is
 * private to the user.
 */
export default function CharacterScreen() {
  const { data, error, loading, reload } = useLoader(tasks.coins);
  return (
    <Screen>
      {data ? <Sheet coins={data} /> : loading && <Skeleton className="h-64 rounded-2xl" />}
      <ErrorMessage message={error} onRetry={reload} />
    </Screen>
  );
}

function Sheet({ coins }: { coins: CoinsData }) {
  const { t } = useLexicon();
  const span = coins.next_level_xp - coins.level_xp;
  const gained = coins.xp - coins.level_xp;
  // Bars are relative to the strongest attribute; 0 when nothing is earned yet.
  const strongest = Math.max(0, ...ATTRIBUTES.map((a) => coins.attributes[a]));

  return (
    <>
      <ListSection>
        <ProgressRow label="XP" progress={{ fraction: span > 0 ? gained / span : 0, tone: "default" }}>
          <ListRow
            icon={Layers}
            hue={moduleHue("quests")}
            title={floorText(coins.level, coins.layer, t)}
            subtitle={`${gained} of ${span} XP to ${t("floor")} ${coins.level + 1}`}
          />
        </ProgressRow>
        <ListRow icon={Coins} hue={GOLD_HUE} title={t("coins")} trailing={<Value n={coins.balance} />} />
        <ListRow
          icon={IdCard}
          hue={GOLD_HUE}
          title={t("guildCard")}
          trailing={<Text className="font-medium">{cardName(coins.layer, t)}</Text>}
        />
      </ListSection>

      <ListSection title="Attributes">
        {ATTRIBUTES.map((a) => (
          <ProgressRow
            key={a}
            label={t(a)}
            progress={strongest > 0 ? { fraction: coins.attributes[a] / strongest, tone: "default" } : undefined}>
            <ListRow title={t(a)} trailing={<Value n={coins.attributes[a]} />} />
          </ProgressRow>
        ))}
      </ListSection>
      {strongest === 0 && (
        <View className="px-1">
          <Text variant="muted">
            {`Finish ${t("quests").toLowerCase()} in a category with an attribute, and it grows here. Attributes never drop.`}
          </Text>
        </View>
      )}
    </>
  );
}

function Value({ n }: { n: number }) {
  return <Text className="font-display text-lg tabular-nums">{n}</Text>;
}
