import { useState } from "react";
import { toast } from "sonner-native";

import { ledgers } from "@/api/endpoints";
import type { NewTransaction, TransactionChange } from "@/api/types";
import { ConfirmPanel } from "@/components/confirm-panel";
import { ErrorMessage } from "@/components/error-message";
import { errorMessage } from "@/lib/errors";
import { formatCents } from "@/lib/money";
import { reserveShortfall } from "@/lib/reserves";

/** A new booking from form values: an empty note is left out. */
export function withoutEmptyNote(values: TransactionChange): NewTransaction {
  return { ...values, note: values.note || undefined };
}

export type BookingWithTopUp = ReturnType<typeof useBookingWithTopUp>;

/**
 * Books a transaction. If it is an expense from a reserve that holds too
 * little (rule R13), the booking fails with a hint and `offer` asks whether
 * to move the missing amount from the default pot first. `onBooked` runs
 * after either way of booking, e.g. to close the form.
 */
export function useBookingWithTopUp(onBooked: () => void) {
  const [offer, setOffer] = useState<{ ledgerId: string; tx: NewTransaction; missingCents: number }>();

  async function book(ledgerId: string, tx: NewTransaction) {
    setOffer(undefined);
    try {
      await ledgers.createTransaction(ledgerId, tx);
    } catch (e) {
      const missingCents = await reserveShortfall(ledgerId, tx, e).catch(() => undefined);
      if (missingCents === undefined) {
        throw e;
      }
      setOffer({ ledgerId, tx, missingCents });
      // The form shows this and becomes usable again, e.g. to lower the amount.
      throw new Error(`The reserve lacks ${formatCents(missingCents)} for this payment.`);
    }
    toast.success("Transaction saved");
    onBooked();
  }

  async function confirmTopUp() {
    await ledgers.createTransaction(offer!.ledgerId, { ...offer!.tx, top_up: true });
    toast.success("Transaction saved");
    onBooked();
  }

  return { offer, book, confirmTopUp, dismiss: () => setOffer(undefined) };
}

export function TopUpOffer({ booking }: { booking: BookingWithTopUp }) {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string>();

  if (!booking.offer) {
    return null;
  }
  const missing = formatCents(booking.offer.missingCents);

  async function confirm() {
    setBusy(true);
    setError(undefined);
    try {
      await booking.confirmTopUp();
    } catch (e) {
      setError(errorMessage(e));
      setBusy(false);
    }
  }

  return (
    <>
      <ConfirmPanel
        tone="default"
        message={`Move ${missing} from the default pot into the reserve and book the payment?`}
        confirmLabel={`Top up ${missing} and book`}
        busy={busy}
        onConfirm={confirm}
        onCancel={booking.dismiss}
      />
      <ErrorMessage message={error} />
    </>
  );
}
