import { ChevronDown, ChevronUp } from "lucide-react-native";
import { useState } from "react";
import { Pressable, View } from "react-native";

import type { Pot } from "@/api/types";
import { ChoicePicker } from "@/components/choice-picker";
import { PotPicker } from "@/components/pot-picker";
import { Icon } from "@/components/ui/icon";
import { Label } from "@/components/ui/label";
import { Text } from "@/components/ui/text";
import type { LedgerSummary } from "@/lib/ledgers";
import { defaultPot } from "@/lib/pots";

/**
 * Where a booking goes, as one quiet line under the amount ("Personal ·
 * Main"). Most bookings go into the preselected ledger and its main pot, so
 * the choice stays folded; pressing the line shows the ledgers and, from two
 * pots on, the pots.
 */
export function BookingTarget({
  ledgers,
  ledgerId,
  onLedgerChange,
  pots,
  potId,
  onPotChange,
  potsLoading,
  potsError,
  onRetryPots,
}: {
  ledgers: LedgerSummary[];
  ledgerId: string;
  onLedgerChange: (id: string) => void;
  pots?: Pot[];
  potId?: string;
  onPotChange: (id: string) => void;
  potsLoading: boolean;
  potsError?: string;
  onRetryPots: () => void;
}) {
  const [open, setOpen] = useState(false);
  const ledgerName = ledgers.find((l) => l.id === ledgerId)?.name ?? "…";
  const pot = pots?.find((p) => p.id === potId) ?? (pots && defaultPot(pots));
  const target = `${ledgerName} · ${pot?.name ?? "…"}`;

  return (
    <View className="gap-3">
      <Pressable
        role="button"
        aria-expanded={open}
        aria-label={`Book into ${target}`}
        onPress={() => setOpen(!open)}
        className="h-11 flex-row items-center justify-center gap-1 self-center rounded-full px-3 active:bg-accent web:hover:bg-accent/50">
        <Text variant="muted">{target}</Text>
        <Icon as={open ? ChevronUp : ChevronDown} size={16} className="text-muted-foreground" />
      </Pressable>
      {open && (
        <View className="gap-3 rounded-2xl bg-muted/50 p-3">
          {ledgers.length > 1 && (
            <View className="gap-2">
              <Label>Ledger</Label>
              <ChoicePicker
                choices={ledgers.map((l) => ({ id: l.id, label: l.name }))}
                selected={ledgerId}
                onSelect={onLedgerChange}
                emptyText=""
              />
            </View>
          )}
          <PotPicker
            label="Pot"
            pots={pots}
            selected={potId}
            onSelect={onPotChange}
            loading={potsLoading}
            error={potsError}
            onRetry={onRetryPots}
          />
          {ledgers.length < 2 && pots && pots.length < 2 && (
            <Text variant="muted">This ledger has only its main pot.</Text>
          )}
        </View>
      )}
    </View>
  );
}
