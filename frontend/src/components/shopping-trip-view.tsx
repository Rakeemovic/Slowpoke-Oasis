import { router } from "expo-router";
import { Check, PackageX, Undo2 } from "lucide-react-native";
import { useCallback, useState } from "react";
import { Pressable, View } from "react-native";
import { toast } from "sonner-native";

import { auth, shopping } from "@/api/endpoints";
import type { ShoppingItem, ShoppingTrip } from "@/api/types";
import { ConfirmPanel } from "@/components/confirm-panel";
import { ErrorMessage } from "@/components/error-message";
import { ListRow, ListSection } from "@/components/list";
import { Button } from "@/components/ui/button";
import { Icon } from "@/components/ui/icon";
import { Skeleton } from "@/components/ui/skeleton";
import { Text } from "@/components/ui/text";
import { useLoader } from "@/hooks/use-loader";
import { errorMessage } from "@/lib/errors";
import { moduleHue } from "@/lib/hues";
import { aisleGroups, byText, itemAmount, itemName, loadTripItems, type ShoppingScope, type TripItem } from "@/lib/shopping";
import { cn } from "@/lib/utils";

const HUE = moduleHue("shopping");

/**
 * Shopping mode: the items of every list of the trip together. Open items by
 * aisle in walking order, then the cart, then what the shop did not have.
 * Ticking puts an item into the user's cart; an item in another member's cart
 * is theirs (S11) and stays untouched here.
 */
export function ShoppingTripView({
  trip,
  scopes,
  onEnded,
}: {
  trip: ShoppingTrip;
  scopes: ShoppingScope[];
  onEnded: () => void;
}) {
  const { data, error, loading, reload } = useLoader(
    useCallback(() => Promise.all([loadTripItems(trip, scopes), auth.me()]), [trip, scopes]),
  );
  const [busyId, setBusyId] = useState<string>();

  async function setState(item: TripItem, state: ShoppingItem["state"]) {
    setBusyId(item.id);
    try {
      await shopping.setItemState(item.householdId, item.listId, item.id, state);
      await reload();
    } catch (e) {
      toast.error(errorMessage(e));
    } finally {
      setBusyId(undefined);
    }
  }

  return (
    <>
      <Estimates trip={trip} scopes={scopes} />
      {data ? (
        <TripItems items={data[0]} userId={data[1].user_id} busyId={busyId} onState={setState} />
      ) : (
        <>
          {loading && <Skeleton className="h-40 rounded-2xl" />}
          <ErrorMessage message={error} onRetry={reload} />
        </>
      )}
      {data?.[0].some((i) => i.state === "in_cart" && i.in_cart_by === data[1].user_id) && (
        <Button onPress={() => router.push("/shopping/checkout")}>
          <Text>Finish shopping</Text>
        </Button>
      )}
      <CancelTrip onCancelled={onEnded} />
    </>
  );
}

/**
 * One line per scope of the trip for its estimated sum. Free-text items have
 * no price, so the sum shows a dash until prices come with the catalog (#141).
 */
function Estimates({ trip, scopes }: { trip: ShoppingTrip; scopes: ShoppingScope[] }) {
  const markers = [...new Set(trip.lists.map((l) => (l.household_id ? scopeName(scopes, l.household_id) : "Me")))];
  return (
    <ListSection title="Estimate">
      {markers.map((marker) => (
        <ListRow
          key={marker}
          title={marker}
          trailing={
            <Text aria-label={`${marker}: no estimate yet`} className="font-display text-lg">
              –
            </Text>
          }
        />
      ))}
    </ListSection>
  );
}

function scopeName(scopes: ShoppingScope[], householdId: string): string {
  return scopes.find((s) => s.householdId === householdId)?.name ?? "Household";
}

function TripItems({
  items,
  userId,
  busyId,
  onState,
}: {
  items: TripItem[];
  userId: string;
  busyId?: string;
  onState: (item: TripItem, state: ShoppingItem["state"]) => void;
}) {
  const open = items.filter((i) => i.state === "open");
  const cart = items.filter((i) => i.state === "in_cart").sort(byText);
  const missing = items.filter((i) => i.state === "unavailable").sort(byText);
  const row = (item: TripItem) => (
    <TripItemRow key={item.id} item={item} userId={userId} busy={busyId === item.id} onState={onState} />
  );

  if (items.length === 0) {
    return <Text variant="muted" className="px-1">These lists are empty. Add items with the + below.</Text>;
  }
  return (
    <>
      {open.length === 0 && <Text variant="muted" className="px-1">Everything is in the cart or not available.</Text>}
      {aisleGroups(open).map((group) => (
        <ListSection key={group.aisle} title={group.label}>
          {group.items.map(row)}
        </ListSection>
      ))}
      {cart.length > 0 && <ListSection title="In the cart">{cart.map(row)}</ListSection>}
      {missing.length > 0 && <ListSection title="Not available">{missing.map(row)}</ListSection>}
    </>
  );
}

/** An item with a tick for the cart and, unless in a cart, a button for "not available" and back. */
function TripItemRow({
  item,
  userId,
  busy,
  onState,
}: {
  item: TripItem;
  userId: string;
  busy: boolean;
  onState: (item: TripItem, state: ShoppingItem["state"]) => void;
}) {
  const inMyCart = item.state === "in_cart" && item.in_cart_by === userId;
  const inOtherCart = item.state === "in_cart" && !inMyCart;
  const details = [itemAmount(item), item.marker, inOtherCart && "In another cart"].filter(Boolean).join(" · ");

  return (
    <View className="min-h-14 flex-row items-center">
      <Pressable
        role="checkbox"
        aria-checked={item.state === "in_cart"}
        aria-label={itemName(item)}
        disabled={busy || inOtherCart}
        onPress={() => onState(item, inMyCart ? "open" : "in_cart")}
        hitSlop={4}
        className="h-14 w-14 items-center justify-center active:bg-accent web:hover:bg-accent/50">
        <View
          className={cn(
            "h-6 w-6 items-center justify-center rounded-full border-2",
            // Only colours change between the states (NativeWind, see KindButton).
            item.state === "in_cart" ? cn(HUE.border, HUE.fill) : "border-muted-foreground bg-transparent",
          )}>
          {item.state === "in_cart" && <Icon as={Check} size={14} className="text-primary-foreground" />}
        </View>
      </Pressable>
      <View className="flex-1 gap-0.5 py-3 pr-2">
        <Text
          className={cn("font-medium", item.state !== "open" && "text-muted-foreground line-through")}
          numberOfLines={2}>
          {itemName(item)}
        </Text>
        <Text variant="muted" numberOfLines={1}>
          {details}
        </Text>
      </View>
      {item.state !== "in_cart" && (
        <Button
          variant="ghost"
          size="icon"
          disabled={busy}
          onPress={() => onState(item, item.state === "unavailable" ? "open" : "unavailable")}
          aria-label={`${item.state === "unavailable" ? "Available after all" : "Not available"}: ${itemName(item)}`}>
          <Icon as={item.state === "unavailable" ? Undo2 : PackageX} size={20} className="text-muted-foreground" />
        </Button>
      )}
    </View>
  );
}

/** Cancels the trip after a confirmation: the cart goes back on the lists (B3). */
function CancelTrip({ onCancelled }: { onCancelled: () => void }) {
  const [confirming, setConfirming] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string>();

  async function cancel() {
    setBusy(true);
    try {
      await shopping.cancelTrip();
      toast.success("Shopping trip cancelled");
      onCancelled();
    } catch (e) {
      setError(errorMessage(e));
      setBusy(false);
    }
  }

  return (
    <View className="gap-2">
      {confirming ? (
        <ConfirmPanel
          message="Cancel this trip? Everything in your cart goes back on the lists, and nothing is booked."
          confirmLabel="Cancel trip"
          busy={busy}
          onConfirm={() => void cancel()}
          onCancel={() => setConfirming(false)}
        />
      ) : (
        <Button variant="outline" onPress={() => setConfirming(true)}>
          <Text className="text-destructive">Cancel trip</Text>
        </Button>
      )}
      <ErrorMessage message={error} />
    </View>
  );
}
