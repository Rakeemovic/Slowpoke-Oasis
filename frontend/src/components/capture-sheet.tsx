import { useGlobalSearchParams, useSegments } from "expo-router";
import { ShoppingBasket, Swords, Wallet, type LucideIcon } from "lucide-react-native";
import { useState } from "react";
import { ActivityIndicator, Pressable, View } from "react-native";
import { toast } from "sonner-native";

import { tasks } from "@/api/endpoints";

import { BookingForm } from "@/components/booking-form";
import { BottomSheet } from "@/components/bottom-sheet";
import { ErrorMessage } from "@/components/error-message";
import { FormField } from "@/components/form-field";
import { QuestSizePicker } from "@/components/quest-size-picker";
import { TopUpOffer, useBookingWithTopUp, withoutEmptyNote } from "@/components/top-up-offer";
import { Button } from "@/components/ui/button";
import { Icon } from "@/components/ui/icon";
import { Text } from "@/components/ui/text";
import { useLoader } from "@/hooks/use-loader";
import { errorMessage } from "@/lib/errors";
import { moduleHue, type AppModule } from "@/lib/hues";
import { loadMyLedgers } from "@/lib/ledgers";
import { useLexicon } from "@/lib/lexicon";
import { lastCaptureType, storeCaptureType, type CaptureType } from "@/lib/quests";
import { forceRefresh } from "@/lib/refresh";
import { cn } from "@/lib/utils";

/**
 * The sheet behind the "+" in the bottom bar: the one place to capture
 * something new. Tabs choose what: an expense or income, or a quest
 * (shopping items come with their module). Inside a module the sheet starts
 * with its type, elsewhere with the type captured last on this device.
 * Inside a ledger it books into that ledger, elsewhere into the personal
 * ledger; the line under the amount changes that.
 */
export function CaptureSheet({ open, onClose }: { open: boolean; onClose: () => void }) {
  const { t } = useLexicon();
  const { ledgerId: openLedgerId } = useGlobalSearchParams<{ ledgerId?: string }>();
  const segments: string[] = useSegments();
  // null until the user picks a tab; then the pick holds until the sheet closes.
  const [picked, setPicked] = useState<CaptureType | null>(null);
  const type = picked ?? (segments.includes("quests") ? "quest" : openLedgerId ? "expense" : lastCaptureType());

  function close() {
    setPicked(null);
    onClose();
  }

  function saved(captured: CaptureType) {
    storeCaptureType(captured);
    // Screens in view (a ledger's overview, the backlog, the hub) show the new entry at once.
    forceRefresh();
    close();
  }

  const title = type === "quest" ? `Add ${t("quest").toLowerCase()}` : "Add transaction";
  return (
    <BottomSheet open={open} onClose={close} title={title}>
      <View className="gap-2">
        {/* The chips switch what the sheet captures, so they are tabs. */}
        <View role="tablist" aria-label="What to add" className="flex-row flex-wrap gap-2">
          <TypeChip module="money" icon={Wallet} label="Expense" active={type === "expense"} onPress={() => setPicked("expense")} />
          <TypeChip module="quests" icon={Swords} label={t("quest")} active={type === "quest"} onPress={() => setPicked("quest")} />
          <TypeChip module="shopping" icon={ShoppingBasket} label="Item" />
        </View>
        <Text variant="muted" className="text-xs">Shopping items: coming soon.</Text>
      </View>
      {/* The sheet's content mounts with each opening, so every entry starts empty. */}
      {open && type === "expense" && <ExpenseCapture openLedgerId={openLedgerId} onDone={() => saved("expense")} />}
      {open && type === "quest" && <QuestCapture onDone={() => saved("quest")} />}
    </BottomSheet>
  );
}

/** A tab for one kind of thing to capture; without onPress it is not available yet. */
function TypeChip({
  module,
  icon,
  label,
  active = false,
  onPress,
}: {
  module: AppModule;
  icon: LucideIcon;
  label: string;
  active?: boolean;
  onPress?: () => void;
}) {
  const hue = moduleHue(module);
  const available = !!onPress;
  return (
    <Pressable
      role="tab"
      aria-selected={active}
      aria-disabled={!available}
      disabled={!available}
      onPress={onPress}
      className={cn(
        "h-10 flex-row items-center gap-1.5 rounded-full border px-3.5",
        active ? cn(hue.tile, hue.border) : available ? "border-border" : "border-border opacity-50",
      )}>
      <Icon as={icon} size={16} className={active ? hue.icon : "text-muted-foreground"} />
      <Text className={cn("text-sm font-bold", active ? hue.icon : "text-muted-foreground")}>{label}</Text>
    </Pressable>
  );
}

/**
 * Captures a quest in three taps: "+", the title, Save. Only the title is
 * needed; a size is one more tap. Everything else waits for the edit screen,
 * and the quest lands in the backlog.
 */
function QuestCapture({ onDone }: { onDone: () => void }) {
  const { t } = useLexicon();
  const [title, setTitle] = useState("");
  const [points, setPoints] = useState(0);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string>();

  async function save() {
    const trimmed = title.trim();
    if (!trimmed) {
      return;
    }
    setBusy(true);
    setError(undefined);
    try {
      await tasks.create({ title: trimmed, ...(points ? { points } : {}) });
      toast.success(`${t("quest")} added to the backlog`);
      onDone();
    } catch (e) {
      setError(errorMessage(e));
      setBusy(false);
    }
  }

  return (
    <View className="gap-4">
      <FormField
        label="Title"
        value={title}
        onChangeText={setTitle}
        autoFocus
        returnKeyType="done"
        onSubmitEditing={() => void save()}
        maxLength={200}
      />
      <QuestSizePicker points={points} onChange={setPoints} />
      <ErrorMessage message={error} />
      <Button onPress={() => void save()} disabled={busy || !title.trim()}>
        <Text>Save</Text>
      </Button>
    </View>
  );
}

/**
 * Books an expense or income into the open ledger (set while a ledger is the
 * screen in view), or the personal ledger outside Money.
 */
function ExpenseCapture({ openLedgerId, onDone }: { openLedgerId?: string; onDone: () => void }) {
  // loadMyLedgers is defined outside the component, so it is stable without useCallback.
  const { data, error, reload } = useLoader(loadMyLedgers);
  const booking = useBookingWithTopUp(onDone);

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
