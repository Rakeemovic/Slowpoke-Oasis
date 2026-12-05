import { Check, ChevronDown, Users, Wallet } from "lucide-react-native";
import { useState } from "react";
import { Pressable, View } from "react-native";

import { BottomSheet } from "@/components/bottom-sheet";
import { LedgerBalance } from "@/components/ledger-balance";
import { ListRow, ListSection } from "@/components/list";
import { Icon } from "@/components/ui/icon";
import { Text } from "@/components/ui/text";
import { hueFor, MAIN_HUE } from "@/lib/hues";
import type { LedgerSummary } from "@/lib/ledgers";
import { useLexicon } from "@/lib/lexicon";

/**
 * The open ledger's name as a button above the pills; it opens a sheet with
 * all of the user's ledgers to switch to another one. The name says which
 * ledger every part (Overview, Budget, …) belongs to.
 */
export function LedgerSwitch({
  name,
  openId,
  ledgers,
  onPick,
}: {
  name: string;
  openId: string;
  /** Undefined while loading; the button already shows the name from the route. */
  ledgers?: LedgerSummary[];
  onPick: (ledger: LedgerSummary) => void;
}) {
  const [open, setOpen] = useState(false);
  const { t } = useLexicon();

  return (
    <>
      <Pressable
        role="button"
        aria-label={`${name}, switch ledger`}
        onPress={() => setOpen(true)}
        className="h-11 flex-row items-center gap-1.5 self-start rounded-full px-2 active:bg-accent web:hover:bg-accent/50">
        <Text className="font-display text-xl" numberOfLines={1}>
          {name}
        </Text>
        <Icon as={ChevronDown} size={20} className="text-muted-foreground" />
      </Pressable>
      <BottomSheet open={open} onClose={() => setOpen(false)} title="Switch ledger">
        <ListSection>
          {(ledgers ?? []).map((ledger) => (
            <ListRow
              key={ledger.id}
              icon={ledger.kind === "personal" ? Wallet : Users}
              hue={ledger.kind === "personal" ? MAIN_HUE : hueFor(ledger.id)}
              title={<Text className="font-heading text-base">{ledger.name}</Text>}
              subtitle={ledger.description}
              trailing={
                <View className="flex-row items-center gap-2">
                  <LedgerBalance ledgerId={ledger.id} />
                  {ledger.id === openId && <Icon as={Check} size={18} className="text-primary" />}
                </View>
              }
              onPress={() => {
                setOpen(false);
                if (ledger.id !== openId) {
                  onPick(ledger);
                }
              }}
            />
          ))}
        </ListSection>
        {ledgers?.length === 1 && (
          <Text variant="muted" className="px-1">
            {`To share a ledger with the people you live with, create a ${t("guild").toLowerCase()} under Me.`}
          </Text>
        )}
      </BottomSheet>
    </>
  );
}
