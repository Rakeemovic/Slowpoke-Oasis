import { ChevronDown, ChevronUp } from "lucide-react-native";
import { useColorScheme } from "nativewind";
import { useCallback, useEffect, useState } from "react";
import { Pressable, View } from "react-native";

import { ledgers } from "@/api/endpoints";
import type { SafeToSpend as SafeToSpendData } from "@/api/types";
import { Amount } from "@/components/amount";
import { ErrorMessage } from "@/components/error-message";
import { CircularProgress } from "@/components/magic/circular-progress";
import { Icon } from "@/components/ui/icon";
import { Skeleton } from "@/components/ui/skeleton";
import { Text } from "@/components/ui/text";
import { useLoader } from "@/hooks/use-loader";
import { formatDate, today } from "@/lib/dates";
import { formatCents } from "@/lib/money";
import { THEME } from "@/lib/theme";
import { cn } from "@/lib/utils";

/**
 * Shows what the main pot can spend freely per day until the end of the
 * payday period (rule L8), in the Money colour, with the whole amount below
 * and a ring for the days left in the period. Pressing it shows how the
 * amount comes about. A new `version` loads it again, like LedgerBalance.
 */
export function SafeToSpend({ ledgerId, version = 0 }: { ledgerId: string; version?: number }) {
  const { data, error, loading, reload } = useLoader(useCallback(() => ledgers.safeToSpend(ledgerId, today()), [ledgerId]));
  const [open, setOpen] = useState(false);
  useEffect(() => {
    if (version > 0) {
      void reload();
    }
  }, [version, reload]);

  if (loading && !data) {
    return <Skeleton className="h-12 w-full" />;
  }
  if (!data) {
    return <ErrorMessage message={error} onRetry={reload} />;
  }
  const overPlanned = data.amount_cents < 0;
  const daysLeft = `${data.days_left} of ${data.period_days} days left in the pay period`;
  return (
    <View className="gap-2">
      <Pressable
        className="flex-row items-center gap-3 active:opacity-70"
        onPress={() => setOpen(!open)}
        role="button"
        aria-expanded={open}
        aria-label={`Safe to spend: ${formatCents(data.amount_cents)}, ${daysLeft}`}>
        <View className="flex-1 gap-0.5">
          <View className="flex-row items-center gap-1">
            <Text variant="overline">Safe to spend</Text>
            <Icon as={open ? ChevronUp : ChevronDown} size={16} className="text-muted-foreground" />
          </View>
          {overPlanned ? (
            <Text className="font-display text-2xl text-destructive">{`Over-planned by ${formatCents(-data.amount_cents)}`}</Text>
          ) : (
            <>
              <View className="flex-row flex-wrap items-baseline gap-x-1.5">
                <Amount cents={data.per_day_cents} size="lg" className="text-money" />
                <Text variant="muted">per day</Text>
              </View>
              <Text variant="muted" className="text-sm">{`${formatCents(data.amount_cents)} until ${formatDate(data.period_end)}`}</Text>
            </>
          )}
        </View>
        <DaysRing daysLeft={data.days_left} periodDays={data.period_days} />
      </Pressable>
      {open && <Breakdown data={data} />}
    </View>
  );
}

/** A ring in the Money colour that empties as the pay period runs out. */
function DaysRing({ daysLeft, periodDays }: { daysLeft: number; periodDays: number }) {
  const { colorScheme } = useColorScheme();
  const theme = THEME[colorScheme === "light" ? "light" : "dark"];
  return (
    <CircularProgress fraction={periodDays > 0 ? daysLeft / periodDays : 0} color={theme.money} trackColor={theme.muted} size={56} strokeWidth={6}>
      <Text className="font-display text-base leading-tight">{daysLeft}</Text>
      <Text variant="muted" className="text-[10px] leading-tight">
        {daysLeft === 1 ? "day" : "days"}
      </Text>
    </CircularProgress>
  );
}

function Breakdown({ data }: { data: SafeToSpendData }) {
  const payments = data.recurring_count === 1 ? "payment" : "payments";
  const rows: { label: string; cents: number; total?: boolean }[] = [
    { label: "Main pot today", cents: data.main_pot_cents },
    { label: `Open ${payments} (${data.recurring_count})`, cents: -data.recurring_cents },
    { label: "Reserve rates to save", cents: -data.reserve_rates_cents },
    { label: "Savings goals to save", cents: -data.savings_cents },
    { label: "Budget left", cents: -data.budget_left_cents },
    { label: "Safe to spend", cents: data.amount_cents, total: true },
  ];
  return (
    <View className="gap-1.5 rounded-xl bg-muted/60 p-3" aria-label="Safe to spend breakdown">
      {rows.map((row) => (
        <View key={row.label} className={cn("flex-row justify-between gap-3", row.total && "mt-1 border-t border-border pt-2")}>
          <Text className={cn("text-sm", row.total && "font-semibold")}>{row.label}</Text>
          <Amount
            cents={row.cents}
            size="sm"
            className={cn(!row.total && "font-normal")}
            tone={row.total && row.cents < 0 ? "negative" : "default"}
          />
        </View>
      ))}
    </View>
  );
}
