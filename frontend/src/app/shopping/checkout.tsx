import { router, Stack } from "expo-router";
import { useState } from "react";
import { ActivityIndicator, View } from "react-native";
import { toast } from "sonner-native";

import { ledgers as ledgerApi, shopping } from "@/api/endpoints";
import type { CartItem, Category, FinishTripInput } from "@/api/types";
import { Amount } from "@/components/amount";
import { ChoicePicker } from "@/components/choice-picker";
import { ErrorMessage } from "@/components/error-message";
import { AmountField } from "@/components/form-field";
import { KindButton, Segmented } from "@/components/kind-button";
import { ListRow, ListSection } from "@/components/list";
import { Screen } from "@/components/screen";
import { Button } from "@/components/ui/button";
import { Label } from "@/components/ui/label";
import { Text } from "@/components/ui/text";
import { useLoader } from "@/hooks/use-loader";
import {
  bookingKey,
  defaultChoice,
  settle,
  type ItemChoice,
  type ReceiptChoice,
  type ReceiptMode,
  type Settlement,
} from "@/lib/checkout";
import { today } from "@/lib/dates";
import { errorMessage } from "@/lib/errors";
import { moduleHue } from "@/lib/hues";
import { categoryIcon } from "@/lib/icons";
import { loadMyLedgers, type LedgerSummary } from "@/lib/ledgers";
import {
  centsToAmountInput,
  formatCents,
  formatSignedCents,
  parseAmountToCents,
  parseBalanceToCents,
} from "@/lib/money";

const HUE = moduleHue("shopping");

interface CheckoutData {
  cart: CartItem[];
  /** The ledgers of the cart in its order: households first. */
  ledgers: LedgerSummary[];
  /** Active expense categories per ledger. */
  categories: Record<string, Category[]>;
}

async function loadCheckout(): Promise<CheckoutData> {
  const [cart, mine] = await Promise.all([shopping.cart(), loadMyLedgers()]);
  const ids = [...new Set(cart.map((i) => i.ledger_id))];
  const lists = await Promise.all(ids.map((id) => ledgerApi.categories(id)));
  return {
    cart,
    ledgers: ids.map((id) => mine.find((l) => l.id === id)).filter((l): l is LedgerSummary => !!l),
    categories: Object.fromEntries(ids.map((id, i) => [id, lists[i].filter((c) => !c.is_income && !c.archived)])),
  };
}

/** Finishes the trip: what was paid, the receipt, who paid, and the bookings that follow (B4-B12). */
export default function CheckoutScreen() {
  const { data, error, loading, reload } = useLoader(loadCheckout);
  return (
    <Screen>
      <Stack.Screen options={{ title: "Finish shopping" }} />
      {data ? (
        <CheckoutForm data={data} />
      ) : (
        <>
          {loading && <ActivityIndicator />}
          <ErrorMessage message={error} onRetry={reload} />
        </>
      )}
    </Screen>
  );
}

function CheckoutForm({ data }: { data: CheckoutData }) {
  const { cart, ledgers, categories } = data;
  const [paid, setPaid] = useState(() =>
    Object.fromEntries(cart.map((i) => [i.item_id, i.estimate_cents ? centsToAmountInput(i.estimate_cents) : ""])),
  );
  const [choices, setChoices] = useState(() => Object.fromEntries(cart.map((i) => [i.item_id, defaultChoice(i)])));
  const [mode, setMode] = useState<ReceiptMode>("single");
  const [total, setTotal] = useState("");
  const [adjusting, setAdjusting] = useState(false);
  const [ledgerDiffs, setLedgerDiffs] = useState<Record<string, string>>({});
  const [totals, setTotals] = useState<Record<string, string>>({});
  const [targets, setTargets] = useState<Record<string, string>>({});
  const [paidPersonally, setPaidPersonally] = useState<Record<string, boolean>>({});
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string>();

  // The typed amounts go into the choices only here, so the inputs keep what was typed.
  const current: Record<string, ItemChoice> = Object.fromEntries(
    cart.map((i) => [i.item_id, { ...choices[i.item_id], paidCents: parseAmountToCents(paid[i.item_id]) }]),
  );
  const multi = ledgers.length > 1;
  const receipt: ReceiptChoice = {
    mode,
    total: parseAmountToCents(total),
    ledgerDifferences:
      multi && adjusting
        ? Object.fromEntries(ledgers.map((l) => [l.id, parseBalanceToCents(ledgerDiffs[l.id] ?? "") ?? 0]))
        : null,
    totals: Object.fromEntries(ledgers.map((l) => [l.id, parseAmountToCents(totals[l.id] ?? "")])),
    targets,
  };
  const result = settle(cart, current, receipt);
  const categoryName = (ledgerId: string, id: string) =>
    categories[ledgerId]?.find((c) => c.id === id)?.name ?? "No category";

  const change = (itemId: string, patch: Partial<ItemChoice>) =>
    setChoices((all) => ({ ...all, [itemId]: { ...all[itemId], ...patch } }));

  async function book() {
    setBusy(true);
    setError(undefined);
    try {
      const { transaction_ids } = await shopping.finishTrip(
        today(),
        finishInput(cart, current, receipt, result, paidPersonally),
      );
      toast.success(`Booked ${transaction_ids.length === 1 ? "1 expense" : `${transaction_ids.length} expenses`}`);
      router.back();
    } catch (e) {
      setError(errorMessage(e));
      setBusy(false);
    }
  }

  const hasTotal = mode === "single" ? receipt.total !== null : Object.values(receipt.totals).some((t) => t !== null);
  return (
    <View className="gap-6">
      {ledgers.map((ledger) => (
        <ListSection key={ledger.id} title={multi ? `Items · ${ledger.name}` : "Items"}>
          {cart
            .filter((i) => i.ledger_id === ledger.id)
            .map((item) => (
              <ItemEditor
                key={item.item_id}
                item={item}
                paid={paid[item.item_id]}
                onPaid={(text) => setPaid((all) => ({ ...all, [item.item_id]: text }))}
                choice={current[item.item_id]}
                onChange={(patch) => change(item.item_id, patch)}
                categories={categories[item.ledger_id] ?? []}
              />
            ))}
        </ListSection>
      ))}

      <View className="gap-3">
        <Text variant="overline" role="heading" aria-level={2} className="px-1">
          Receipt
        </Text>
        {multi && (
          <Segmented hue={HUE}>
            <KindButton label="One receipt" active={mode === "single"} onPress={() => setMode("single")} />
            <KindButton label="Separate receipts" active={mode === "split"} onPress={() => setMode("split")} />
          </Segmented>
        )}
        {mode === "single" ? (
          <AmountField label="Receipt total" value={total} onChangeText={setTotal} />
        ) : (
          ledgers.map((l) => (
            <SplitReceipt
              key={l.id}
              ledger={l}
              total={totals[l.id] ?? ""}
              onTotal={(text) => setTotals((all) => ({ ...all, [l.id]: text }))}
              settlement={result}
              categoryName={(id) => categoryName(l.id, id)}
              target={targets[l.id] ?? ""}
              onTarget={(key) => setTargets((all) => ({ ...all, [l.id]: key }))}
            />
          ))
        )}
        {hasTotal ? (
          <Text aria-label={`Open difference: ${formatSignedCents(result.differenceCents)}`} className="px-1">
            {result.differenceCents === 0
              ? "The receipt and the items match."
              : `Open difference: ${formatSignedCents(result.differenceCents)}`}
          </Text>
        ) : (
          <Text variant="muted" className="px-1">
            Without a receipt total, the amounts above are booked as they are.
          </Text>
        )}
        {mode === "single" && multi && receipt.total !== null && result.differenceCents !== 0 && (
          <SingleDifference
            ledgers={ledgers}
            settlement={result}
            adjusting={adjusting}
            onAdjust={() => {
              setLedgerDiffs(
                Object.fromEntries(result.ledgers.map((l) => [l.ledgerId, centsToSignedInput(l.differenceCents)])),
              );
              setAdjusting(true);
            }}
            onSpread={() => setAdjusting(false)}
            values={ledgerDiffs}
            onValue={(id, text) => setLedgerDiffs((all) => ({ ...all, [id]: text }))}
          />
        )}
      </View>

      {ledgers.some((l) => l.kind === "household") && (
        <View className="gap-3">
          <Text variant="overline" role="heading" aria-level={2} className="px-1">
            Who paid
          </Text>
          {ledgers
            .filter((l) => l.kind === "household")
            .map((l) => (
              <View key={l.id} className="gap-1.5">
                <Label>{l.name}</Label>
                <Segmented hue={HUE}>
                  <KindButton
                    label="Household money"
                    active={!paidPersonally[l.id]}
                    onPress={() => setPaidPersonally((all) => ({ ...all, [l.id]: false }))}
                  />
                  <KindButton
                    label="I paid"
                    active={!!paidPersonally[l.id]}
                    onPress={() => setPaidPersonally((all) => ({ ...all, [l.id]: true }))}
                  />
                </Segmented>
                {paidPersonally[l.id] && (
                  <Text variant="muted" className="text-xs">
                    The household&apos;s part moves from your personal ledger to the household.
                  </Text>
                )}
              </View>
            ))}
        </View>
      )}

      {ledgers.map((l) => {
        const own = result.bookings.filter((b) => b.ledgerId === l.id);
        const sum = own.reduce((s, b) => s + b.itemsCents + b.differenceCents, 0);
        return (
          <ListSection key={l.id} title={`Booked in ${l.name} · ${formatCents(sum)}`}>
            {own.map((b) => (
              <ListRow
                key={b.key}
                icon={categoryIcon(categoryName(l.id, b.categoryId))}
                hue={HUE}
                title={`${categoryName(l.id, b.categoryId)}${b.spontaneous ? " ⚡" : ""}`}
                subtitle={
                  b.differenceCents ? `incl. ${formatSignedCents(b.differenceCents)} from the receipt` : undefined
                }
                trailing={<Amount cents={b.itemsCents + b.differenceCents} />}
              />
            ))}
          </ListSection>
        );
      })}

      <ErrorMessage message={error ?? result.problem} />
      <Button onPress={() => void book()} disabled={busy || !!result.problem}>
        <Text>Book</Text>
      </Button>
    </View>
  );
}

/** One item: what it cost, its category, whether it was spontaneous, and for the catalog. */
function ItemEditor({
  item,
  paid,
  onPaid,
  choice,
  onChange,
  categories,
}: {
  item: CartItem;
  paid: string;
  onPaid: (text: string) => void;
  choice: ItemChoice;
  onChange: (patch: Partial<ItemChoice>) => void;
  categories: Category[];
}) {
  const priceChanged = item.one_product && choice.paidCents !== null && choice.paidCents !== item.estimate_cents;
  const toggles = [
    { id: "spontaneous", label: "⚡ Spontaneous" },
    ...(item.article_id ? [] : [{ id: "catalog", label: "Add to catalog" }]),
  ];
  return (
    <View className="gap-3 p-4">
      <Text className="font-medium">{item.name}</Text>
      <AmountField
        label={`Paid for ${item.name}`}
        value={paid}
        onChangeText={onPaid}
        placeholder={item.estimate_cents ? centsToAmountInput(item.estimate_cents) : "0,00"}
      />
      {priceChanged && (
        <Segmented hue={HUE}>
          <KindButton
            label="This time only"
            active={!choice.priceFromNowOn}
            onPress={() => onChange({ priceFromNowOn: false })}
          />
          <KindButton
            label="From now on"
            active={choice.priceFromNowOn}
            onPress={() => onChange({ priceFromNowOn: true })}
          />
        </Segmented>
      )}
      {/* Items without a default category need one (B4); the others keep their article's. */}
      {!item.category_id && (
        <View className="gap-1.5">
          <Label>Category</Label>
          <ChoicePicker
            choices={categories.map((c) => ({ id: c.id, label: c.name, icon: categoryIcon(c.name) }))}
            selected={choice.categoryId}
            onSelect={(id) => onChange({ categoryId: id })}
            emptyText="This ledger has no expense categories."
          />
        </View>
      )}
      <ChoicePicker
        choices={toggles}
        selected={[choice.spontaneous && "spontaneous", choice.addToCatalog && "catalog"].filter(
          (s): s is string => !!s,
        )}
        onSelect={(id) =>
          onChange(id === "spontaneous" ? { spontaneous: !choice.spontaneous } : { addToCatalog: !choice.addToCatalog })
        }
        emptyText=""
      />
    </View>
  );
}

/** One receipt of a ledger: its total, and the booking that takes its difference (B6). */
function SplitReceipt({
  ledger,
  total,
  onTotal,
  settlement,
  categoryName,
  target,
  onTarget,
}: {
  ledger: LedgerSummary;
  total: string;
  onTotal: (text: string) => void;
  settlement: Settlement;
  categoryName: (id: string) => string;
  target: string;
  onTarget: (key: string) => void;
}) {
  const own = settlement.bookings.filter((b) => b.ledgerId === ledger.id);
  const sum = settlement.ledgers.find((l) => l.ledgerId === ledger.id);
  return (
    <View className="gap-2">
      <AmountField label={`Receipt total · ${ledger.name}`} value={total} onChangeText={onTotal} />
      {sum && sum.totalCents !== null && sum.differenceCents !== 0 && own.length > 1 && (
        <View className="gap-1.5">
          <Label>{`Difference of ${formatSignedCents(sum.differenceCents)} goes to`}</Label>
          <ChoicePicker
            choices={[
              { id: "", label: "Spread" },
              ...own.map((b) => ({
                id: bookingKey(b.categoryId, b.spontaneous),
                label: `${categoryName(b.categoryId)}${b.spontaneous ? " ⚡" : ""}`,
              })),
            ]}
            selected={target}
            onSelect={onTarget}
            emptyText=""
          />
        </View>
      )}
    </View>
  );
}

/** A single receipt's difference over the ledgers: spread, or set per ledger (B6). */
function SingleDifference({
  ledgers,
  settlement,
  adjusting,
  onAdjust,
  onSpread,
  values,
  onValue,
}: {
  ledgers: LedgerSummary[];
  settlement: Settlement;
  adjusting: boolean;
  onAdjust: () => void;
  onSpread: () => void;
  values: Record<string, string>;
  onValue: (ledgerId: string, text: string) => void;
}) {
  if (!adjusting) {
    return (
      <View className="gap-2">
        <Text variant="muted" className="px-1">
          {settlement.ledgers
            .map((l) => `${ledgers.find((x) => x.id === l.ledgerId)?.name}: ${formatSignedCents(l.differenceCents)}`)
            .join(" · ")}
        </Text>
        <Button variant="outline" onPress={onAdjust}>
          <Text>Adjust the split</Text>
        </Button>
      </View>
    );
  }
  return (
    <View className="gap-2">
      {ledgers.map((l) => (
        <AmountField
          key={l.id}
          label={`Difference · ${l.name}`}
          value={values[l.id] ?? ""}
          onChangeText={(text) => onValue(l.id, text)}
          keyboardType="numbers-and-punctuation"
        />
      ))}
      <Button variant="outline" onPress={onSpread}>
        <Text>Spread it again</Text>
      </Button>
    </View>
  );
}

function centsToSignedInput(cents: number): string {
  return `${cents < 0 ? "-" : ""}${centsToAmountInput(Math.abs(cents))}`;
}

/** The request: only what differs from the defaults, so the backend keeps its own (B4). */
function finishInput(
  cart: CartItem[],
  choices: Record<string, ItemChoice>,
  receipt: ReceiptChoice,
  settlement: Settlement,
  paidPersonally: Record<string, boolean>,
): FinishTripInput {
  const items = cart.map((item) => {
    const c = choices[item.item_id];
    return {
      item_id: item.item_id,
      paid_cents: c.paidCents !== item.estimate_cents ? (c.paidCents ?? undefined) : undefined,
      category_id: c.categoryId !== (item.category_id ?? "") ? c.categoryId : undefined,
      spontaneous: c.spontaneous !== item.spontaneous ? c.spontaneous : undefined,
      price_from_now_on: c.priceFromNowOn && c.paidCents !== item.estimate_cents ? true : undefined,
      add_to_catalog: c.addToCatalog || undefined,
    };
  });
  const receipts: FinishTripInput["receipts"] = [];
  let ledgerDifferences: FinishTripInput["ledger_differences"];
  if (receipt.mode === "single") {
    if (receipt.total !== null) {
      receipts.push({ total_cents: receipt.total });
      if (receipt.ledgerDifferences) {
        ledgerDifferences = settlement.ledgers.map((l) => ({ ledger_id: l.ledgerId, cents: l.differenceCents }));
      }
    }
  } else {
    for (const l of settlement.ledgers) {
      if (l.totalCents === null) {
        continue;
      }
      const target = settlement.bookings.find(
        (b) => b.ledgerId === l.ledgerId && b.key === receipt.targets[l.ledgerId],
      );
      receipts.push({
        ledger_id: l.ledgerId,
        total_cents: l.totalCents,
        category_id: target?.categoryId,
        spontaneous: target?.spontaneous,
      });
    }
  }
  return {
    receipt_mode: receipt.mode,
    items,
    receipts,
    ledger_differences: ledgerDifferences,
    household_payments: Object.entries(paidPersonally)
      .filter(([, personal]) => personal)
      .map(([ledgerId]) => ({ ledger_id: ledgerId, mode: "personal" as const })),
  };
}
