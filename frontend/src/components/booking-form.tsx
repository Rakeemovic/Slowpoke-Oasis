import { useCallback, useState } from "react";
import { ActivityIndicator, View } from "react-native";

import { ledgers, pots } from "@/api/endpoints";
import type { TransactionChange } from "@/api/types";
import { BookingTarget } from "@/components/booking-target";
import { CategoryGrid } from "@/components/category-grid";
import { ErrorMessage } from "@/components/error-message";
import { PotPicker } from "@/components/pot-picker";
import { AmountField, FormField } from "@/components/form-field";
import { KindButton, Segmented } from "@/components/kind-button";
import { SwitchRow } from "@/components/switch-row";
import { Button } from "@/components/ui/button";
import { Label } from "@/components/ui/label";
import { Text } from "@/components/ui/text";
import { useLoader } from "@/hooks/use-loader";
import { bookingProblem } from "@/lib/booking";
import { today } from "@/lib/dates";
import { errorMessage } from "@/lib/errors";
import { hueFor } from "@/lib/hues";
import { categoryIcon } from "@/lib/icons";
import type { LedgerSummary } from "@/lib/ledgers";
import { defaultPot } from "@/lib/pots";
import { centsToAmountInput, parseAmountToCents } from "@/lib/money";

type Kind = TransactionChange["type"];

/**
 * The form for an income or expense, used both to book a new one and to edit
 * an existing one. `initial` prefills it; without it the form starts empty.
 * onSubmit saves the values and throws on failure; the form shows the error.
 *
 * Only the author may mark an expense as spontaneous (rule X20). For a booking
 * of someone else, canMarkSpontaneous is false: the switch is hidden and the
 * field is not sent, so the owner can still correct the booking.
 *
 * expenseOnly hides the switch between expense and income, e.g. when booking
 * a recurring payment, which is always an expense (rule R6).
 *
 * With `ledgers` the ledger can be changed too (the "+" sheet): a line under
 * the amount names ledger and pot and unfolds to change them. `ledgerId` is
 * then only the ledger to start with; onSubmit gets the chosen one.
 */
export function BookingForm({
  ledgerId: initialLedgerId,
  initial,
  canMarkSpontaneous = true,
  expenseOnly = false,
  ledgers: ledgerChoices,
  onSubmit,
}: {
  ledgerId: string;
  initial?: TransactionChange;
  canMarkSpontaneous?: boolean;
  expenseOnly?: boolean;
  ledgers?: LedgerSummary[];
  onSubmit: (values: TransactionChange, ledgerId: string) => Promise<void>;
}) {
  const [targetId, setTargetId] = useState(initialLedgerId);
  const categories = useLoader(useCallback(() => ledgers.categories(targetId), [targetId]));
  const potList = useLoader(useCallback(() => pots.list(targetId), [targetId]));

  const [kind, setKind] = useState<Kind>(initial?.type ?? "expense");
  const [categoryId, setCategoryId] = useState<string | undefined>(initial?.category_id);
  // Without a choice, the booking goes into the default pot.
  const [chosenPotId, setChosenPotId] = useState<string | undefined>(initial?.pot_id);
  const [amount, setAmount] = useState(initial ? centsToAmountInput(initial.amount_cents) : "");
  const [bookedOn, setBookedOn] = useState(initial?.booked_on ?? today);
  const [note, setNote] = useState(initial?.note ?? "");
  const [spontaneous, setSpontaneous] = useState(initial?.is_spontaneous ?? false);
  // The field for a new category only shows on request, to keep the form short.
  const [addingCategory, setAddingCategory] = useState(false);
  const [error, setError] = useState<string>();
  const [busy, setBusy] = useState(false);

  // Rule K3: the category must match the type, so only matching ones are offered.
  // An archived category stays visible while it is the one already chosen.
  const choices = (categories.data ?? []).filter(
    (c) => (!c.archived || c.id === categoryId) && c.is_income === (kind === "income"),
  );

  function changeKind(next: Kind) {
    setKind(next);
    setCategoryId(undefined);
  }

  // Categories and pots belong to a ledger, so a new ledger starts them afresh.
  function changeLedger(next: string) {
    setTargetId(next);
    setCategoryId(undefined);
    setChosenPotId(undefined);
    setAddingCategory(false);
  }

  async function submit() {
    const cents = parseAmountToCents(amount);
    const potId = chosenPotId ?? defaultPot(potList.data ?? [])?.id;
    const problem = validate(cents, bookedOn, categoryId) ?? (potId ? undefined : "The pots could not be loaded. Try again.");
    if (problem) {
      setError(problem);
      return;
    }
    setBusy(true);
    setError(undefined);
    try {
      const values: TransactionChange = {
        type: kind,
        category_id: categoryId!,
        pot_id: potId!,
        amount_cents: cents!,
        booked_on: bookedOn,
        note: note.trim(),
      };
      if (canMarkSpontaneous) {
        values.is_spontaneous = kind === "expense" && spontaneous;
      }
      await onSubmit(values, targetId);
    } catch (e) {
      setError(errorMessage(e));
      setBusy(false);
    }
  }

  return (
    <>
      {!expenseOnly && (
        <Segmented>
          <KindButton label="Expense" active={kind === "expense"} onPress={() => changeKind("expense")} />
          <KindButton label="Income" active={kind === "income"} onPress={() => changeKind("income")} />
        </Segmented>
      )}

      <AmountField label="Amount (€)" value={amount} onChangeText={setAmount} />
      {ledgerChoices && (
        <BookingTarget
          ledgers={ledgerChoices}
          ledgerId={targetId}
          onLedgerChange={changeLedger}
          pots={potList.data}
          potId={chosenPotId}
          onPotChange={setChosenPotId}
          potsLoading={potList.loading}
          potsError={potList.error}
          onRetryPots={potList.reload}
        />
      )}

      <View className="gap-2">
        <Label>Category</Label>
        {categories.loading && !categories.data && <ActivityIndicator />}
        <ErrorMessage message={categories.error} onRetry={categories.reload} />
        {categories.data && (
          <CategoryGrid
            tiles={choices.map((c) => ({ id: c.id, label: c.name, icon: categoryIcon(c.name), hue: hueFor(c.id) }))}
            selected={categoryId}
            onSelect={setCategoryId}
            onAdd={addingCategory ? undefined : () => setAddingCategory(true)}
            emptyText="No categories of this type yet."
          />
        )}
        {addingCategory && (
          <AddCategory
            ledgerId={targetId}
            isIncome={kind === "income"}
            onAdded={(id) => {
              setCategoryId(id);
              setAddingCategory(false);
              void categories.reload();
            }}
          />
        )}
      </View>

      {!ledgerChoices && (
        <PotPicker
          label="Pot"
          pots={potList.data}
          selected={chosenPotId}
          onSelect={setChosenPotId}
          loading={potList.loading}
          error={potList.error}
          onRetry={potList.reload}
        />
      )}

      <FormField label="Date (YYYY-MM-DD)" value={bookedOn} onChangeText={setBookedOn} autoCapitalize="none" />
      <FormField label="Note (optional)" value={note} onChangeText={setNote} />
      {canMarkSpontaneous && kind === "expense" && (
        <SwitchRow
          label="Spontaneous"
          description="An unplanned purchase. Marking it helps you spot impulse spending later."
          checked={spontaneous}
          onCheckedChange={setSpontaneous}
        />
      )}
      <ErrorMessage message={error} />
      <Button onPress={submit} disabled={busy}>
        <Text>{busy ? "Saving…" : "Save"}</Text>
      </Button>
    </>
  );
}

/** Returns a message for the first invalid input, or undefined if all are fine. */
function validate(cents: number | null, bookedOn: string, categoryId?: string): string | undefined {
  return bookingProblem(cents, bookedOn) ?? (categoryId ? undefined : "Choose a category.");
}

function AddCategory({ ledgerId, isIncome, onAdded }: { ledgerId: string; isIncome: boolean; onAdded: (id: string) => void }) {
  const [name, setName] = useState("");
  const [error, setError] = useState<string>();
  const [busy, setBusy] = useState(false);

  async function submit() {
    setBusy(true);
    setError(undefined);
    try {
      const { id } = await ledgers.createCategory(ledgerId, { name: name.trim(), is_income: isIncome });
      setName("");
      onAdded(id);
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setBusy(false);
    }
  }

  return (
    <View className="gap-2">
      <View className="flex-row items-end gap-2">
        <View className="flex-1">
          <FormField
            label={isIncome ? "New income category" : "New expense category"}
            value={name}
            onChangeText={setName}
            onSubmitEditing={submit}
          />
        </View>
        <Button variant="secondary" onPress={submit} disabled={busy || !name.trim()}>
          <Text>Add</Text>
        </Button>
      </View>
      <ErrorMessage message={error} />
    </View>
  );
}
