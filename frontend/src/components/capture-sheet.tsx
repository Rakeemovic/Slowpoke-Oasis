import { useGlobalSearchParams, useSegments } from "expo-router";
import { ChevronDown, ChevronUp, ShoppingBasket, Swords, Wallet, type LucideIcon } from "lucide-react-native";
import { useState } from "react";
import { ActivityIndicator, Pressable, View } from "react-native";
import { toast } from "sonner-native";

import { households, shopping, tasks } from "@/api/endpoints";

import { BookingForm } from "@/components/booking-form";
import { BottomSheet } from "@/components/bottom-sheet";
import { ChoicePicker } from "@/components/choice-picker";
import { ErrorMessage } from "@/components/error-message";
import { FormField } from "@/components/form-field";
import { ListRow, ListSection } from "@/components/list";
import { QuestSizePicker } from "@/components/quest-size-picker";
import { TopUpOffer, useBookingWithTopUp, withoutEmptyNote } from "@/components/top-up-offer";
import { Button } from "@/components/ui/button";
import { Icon } from "@/components/ui/icon";
import { Text } from "@/components/ui/text";
import { useLoader } from "@/hooks/use-loader";
import { loadAllArticles, suggestArticles, type ScopedArticle } from "@/lib/catalog";
import { errorMessage } from "@/lib/errors";
import { moduleHue, type AppModule } from "@/lib/hues";
import { loadMyLedgers } from "@/lib/ledgers";
import { useLexicon } from "@/lib/lexicon";
import { lastCaptureType, storeCaptureType, type CaptureType } from "@/lib/quests";
import { forceRefresh } from "@/lib/refresh";
import { activeLists, listToOpen, loadShoppingScopes, loadTrip, type OpenList } from "@/lib/shopping";
import { cn } from "@/lib/utils";

/** The target id of the personal backlog in the quest capture. */
const PERSONAL = "personal";

/**
 * The sheet behind the "+" in the bottom bar: the one place to capture
 * something new. Tabs choose what: an expense or income, a quest or a
 * shopping item. Inside a module the sheet starts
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
  const type =
    picked ??
    (segments.includes("quests")
      ? "quest"
      : segments.includes("shopping")
        ? "item"
        : openLedgerId
          ? "expense"
          : lastCaptureType());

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

  const title = type === "quest" ? `Add ${t("quest").toLowerCase()}` : type === "item" ? "Add item" : "Add transaction";
  return (
    <BottomSheet open={open} onClose={close} title={title}>
      <View className="gap-2">
        {/* The chips switch what the sheet captures, so they are tabs. */}
        <View role="tablist" aria-label="What to add" className="flex-row flex-wrap gap-2">
          <TypeChip module="money" icon={Wallet} label="Expense" active={type === "expense"} onPress={() => setPicked("expense")} />
          <TypeChip module="quests" icon={Swords} label={t("quest")} active={type === "quest"} onPress={() => setPicked("quest")} />
          <TypeChip module="shopping" icon={ShoppingBasket} label="Item" active={type === "item"} onPress={() => setPicked("item")} />
        </View>
      </View>
      {/* The sheet's content mounts with each opening, so every entry starts empty. */}
      {open && type === "expense" && <ExpenseCapture openLedgerId={openLedgerId} onDone={() => saved("expense")} />}
      {open && type === "quest" && <QuestCapture onDone={() => saved("quest")} />}
      {open && type === "item" && <ItemCapture onDone={() => saved("item")} />}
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
 * and the quest lands in the personal backlog, or with households in the
 * backlog the line under the size picks (rule H1). In the guild pill it starts
 * with the household that pill shows first.
 */
function QuestCapture({ onDone }: { onDone: () => void }) {
  const { t } = useLexicon();
  const segments: string[] = useSegments();
  const { data: mine } = useLoader(households.list);
  const [pickedTarget, setPickedTarget] = useState<string>();
  const target = pickedTarget ?? ((segments.includes("guild") && mine?.[0]?.id) || PERSONAL);
  const household = mine?.find((h) => h.id === target);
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
      const quest = { title: trimmed, ...(points ? { points } : {}) };
      if (household) {
        await households.quests.create(household.id, quest);
        toast.success(`${t("quest")} added to the ${household.name} backlog`);
      } else {
        await tasks.create(quest);
        toast.success(`${t("quest")} added to the backlog`);
      }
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
      {!!mine?.length && (
        <TargetLine
          choices={[
            { id: PERSONAL, label: "Backlog · Personal" },
            ...mine.map((h) => ({ id: h.id, label: `Backlog · ${h.name}` })),
          ]}
          selected={household ? household.id : PERSONAL}
          onPick={setPickedTarget}
        />
      )}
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

async function loadCaptureLists() {
  const [scopes, trip] = await Promise.all([loadShoppingScopes(), loadTrip()]);
  return { scopes, trip, articles: await loadAllArticles(scopes) };
}

/**
 * Adds a shopping item in three taps: "+", the name, Save. It goes to the
 * list the Shopping module shows (or would open), during a trip to one of its
 * lists, so it counts as added in the shop (B2); the line under the fields
 * picks another list of any scope. While typing, articles of every catalog
 * are suggested; a picked one goes on the list as an article item (S8),
 * copied first if it is another scope's (C12). Without a pick the text is
 * saved as free text with an optional amount; the rest waits for the edit screen.
 */
function ItemCapture({ onDone }: { onDone: () => void }) {
  // loadCaptureLists is defined outside the component, so it is stable without useCallback.
  const { data, error, reload } = useLoader(loadCaptureLists);
  const [pickedId, setPickedId] = useState<string>();
  const [text, setText] = useState("");
  const [article, setArticle] = useState<ScopedArticle>();
  const [note, setNote] = useState("");
  const [busy, setBusy] = useState(false);
  const [saveError, setSaveError] = useState<string>();

  if (!data) {
    return (
      <View className="gap-2">
        {!error && <ActivityIndicator />}
        <ErrorMessage message={error} onRetry={reload} />
      </View>
    );
  }
  const lists = activeLists(data.scopes);
  const target = lists.find((l) => l.list.id === pickedId) ?? listToOpen(data.scopes, data.trip);
  if (!target) {
    return <ErrorMessage message="There is no shopping list to add to." />;
  }
  const suggestions = article ? [] : suggestArticles(data.articles, text, target.householdId);

  function changeText(value: string) {
    setText(value);
    setArticle(undefined);
  }

  async function addArticle(list: OpenList, picked: ScopedArticle) {
    let articleId = picked.article.id;
    if (picked.householdId !== list.householdId) {
      articleId = (await shopping.copyArticle(picked.householdId, articleId, list.householdId)).id;
    }
    const { merged } = await shopping.addArticle(list.householdId, list.list.id, { article_id: articleId });
    return merged ? `One more ${picked.article.name} on ${list.list.name}` : `Added to ${list.list.name}`;
  }

  async function save() {
    const trimmed = text.trim();
    if (!trimmed || !target) {
      return;
    }
    setBusy(true);
    setSaveError(undefined);
    try {
      if (article) {
        toast.success(await addArticle(target, article));
      } else {
        await shopping.addItem(target.householdId, target.list.id, { free_text: trimmed, quantity_note: note.trim() });
        toast.success(`Added to ${target.list.name}`);
      }
      onDone();
    } catch (e) {
      setSaveError(errorMessage(e));
      setBusy(false);
    }
  }

  return (
    <View className="gap-4">
      <View className="gap-2">
        <FormField
          label="Item"
          value={text}
          onChangeText={changeText}
          autoFocus
          returnKeyType="done"
          onSubmitEditing={() => void save()}
          maxLength={100}
        />
        {article && (
          <Text variant="muted">
            From the {article.scopeName} catalog{article.householdId !== target.householdId && ", copied to this list's"}
          </Text>
        )}
        {suggestions.length > 0 && (
          <ListSection title="From the catalog">
            {suggestions.map((s) => (
              <ListRow
                key={s.article.id}
                title={s.article.name}
                subtitle={s.householdId === target.householdId ? undefined : s.scopeName}
                label={`Use ${s.article.name} from ${s.scopeName}`}
                onPress={() => {
                  setText(s.article.name);
                  setArticle(s);
                }}
              />
            ))}
          </ListSection>
        )}
      </View>
      {!article && (
        <FormField
          label="Amount (optional)"
          value={note}
          onChangeText={setNote}
          placeholder="e.g. 2 l, 500 g, 6"
          returnKeyType="done"
          onSubmitEditing={() => void save()}
          maxLength={30}
        />
      )}
      <TargetLine
        choices={lists.map((l) => ({ id: l.list.id, label: `${l.list.name} · ${l.scopeName}` }))}
        selected={target.list.id}
        onPick={setPickedId}
      />
      <ErrorMessage message={saveError} />
      <Button onPress={() => void save()} disabled={busy || !text.trim()}>
        <Text>Save</Text>
      </Button>
    </View>
  );
}

/** Where a capture goes, as one quiet line; pressing it shows every choice. */
function TargetLine({
  choices,
  selected,
  onPick,
}: {
  choices: { id: string; label: string }[];
  selected: string;
  onPick: (id: string) => void;
}) {
  const [open, setOpen] = useState(false);
  const label = choices.find((c) => c.id === selected)?.label ?? "";
  return (
    <View className="gap-3">
      <Pressable
        role="button"
        aria-expanded={open}
        aria-label={`Add to ${label}`}
        onPress={() => setOpen(!open)}
        className="h-11 flex-row items-center justify-center gap-1 self-center rounded-full px-3 active:bg-accent web:hover:bg-accent/50">
        <Text variant="muted">{label}</Text>
        <Icon as={open ? ChevronUp : ChevronDown} size={16} className="text-muted-foreground" />
      </Pressable>
      {open && (
        <View className="rounded-2xl bg-muted/50 p-3">
          <ChoicePicker
            choices={choices}
            selected={selected}
            onSelect={(id) => {
              onPick(id);
              setOpen(false);
            }}
            emptyText=""
          />
        </View>
      )}
    </View>
  );
}
