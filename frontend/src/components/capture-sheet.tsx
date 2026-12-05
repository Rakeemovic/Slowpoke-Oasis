import { useGlobalSearchParams } from "expo-router";
import { ShoppingBasket, Swords, Wallet, type LucideIcon } from "lucide-react-native";
import { ActivityIndicator, Pressable, View } from "react-native";

import { BookingForm } from "@/components/booking-form";
import { BottomSheet } from "@/components/bottom-sheet";
import { ErrorMessage } from "@/components/error-message";
import { TopUpOffer, useBookingWithTopUp, withoutEmptyNote } from "@/components/top-up-offer";
import { Icon } from "@/components/ui/icon";
import { Text } from "@/components/ui/text";
import { useLoader } from "@/hooks/use-loader";
import { moduleHue, type AppModule } from "@/lib/hues";
import { loadMyLedgers } from "@/lib/ledgers";
import { useLexicon } from "@/lib/lexicon";
import { requestRefresh } from "@/lib/refresh";
import { cn } from "@/lib/utils";

/**
 * The sheet behind the "+" in the bottom bar: the one place to capture
 * something new. Chips choose what (an expense or income for now; quests and
 * shopping items come with their modules). Inside a ledger it books into
 * that ledger, elsewhere into the personal ledger; the line under the amount
 * changes that.
 */
export function CaptureSheet({ open, onClose }: { open: boolean; onClose: () => void }) {
  const { t } = useLexicon();
  return (
    <BottomSheet open={open} onClose={onClose} title="Add transaction">
      <View className="gap-2">
        {/* The chips switch what the sheet captures, so they are tabs. */}
        <View role="tablist" aria-label="What to add" className="flex-row flex-wrap gap-2">
          <TypeChip module="money" icon={Wallet} label="Expense" active />
          <TypeChip module="quests" icon={Swords} label={t("quest")} />
          <TypeChip module="shopping" icon={ShoppingBasket} label="Item" />
        </View>
        <Text variant="muted" className="text-xs">{`${t("quests")} and shopping items: coming soon.`}</Text>
      </View>
      {/* The sheet's content mounts with each opening, so every booking starts empty. */}
      {open && <ExpenseCapture onDone={onClose} />}
    </BottomSheet>
  );
}

/** A chip for one kind of thing to capture; only the active one can be chosen yet. */
function TypeChip({ module, icon, label, active = false }: { module: AppModule; icon: LucideIcon; label: string; active?: boolean }) {
  const hue = moduleHue(module);
  return (
    <Pressable
      role="tab"
      aria-selected={active}
      aria-disabled={!active}
      disabled={!active}
      className={cn(
        "h-10 flex-row items-center gap-1.5 rounded-full border px-3.5",
        active ? cn(hue.tile, hue.border) : "border-border opacity-50",
      )}>
      <Icon as={icon} size={16} className={active ? hue.icon : "text-muted-foreground"} />
      <Text className={cn("text-sm font-bold", active ? hue.icon : "text-muted-foreground")}>{label}</Text>
    </Pressable>
  );
}

/** Books an expense or income into the open ledger, or the personal ledger outside Money. */
function ExpenseCapture({ onDone }: { onDone: () => void }) {
  // Set while a ledger is the screen in view (inside Money), else undefined.
  const { ledgerId: openLedgerId } = useGlobalSearchParams<{ ledgerId?: string }>();
  // loadMyLedgers is defined outside the component, so it is stable without useCallback.
  const { data, error, reload } = useLoader(loadMyLedgers);
  const booking = useBookingWithTopUp(() => {
    // Screens in view (the ledger's overview, the hub) show the new booking at once.
    requestRefresh();
    onDone();
  });

  if (!data) {
    return (
      <View className="gap-2">
        {!error && <ActivityIndicator />}
        <ErrorMessage message={error} onRetry={reload} />
      </View>
    );
  }
  const start = data.find((l) => l.id === openLedgerId) ?? data[0];
  if (!start) {
    return <ErrorMessage message="There is no ledger to book into." />;
  }
  return (
    <>
      <BookingForm
        ledgerId={start.id}
        ledgers={data}
        onSubmit={(values, ledgerId) => booking.book(ledgerId, withoutEmptyNote(values))}
      />
      <TopUpOffer booking={booking} />
    </>
  );
}
