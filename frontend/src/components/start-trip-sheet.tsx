import { useState } from "react";
import { View } from "react-native";

import { shopping } from "@/api/endpoints";
import { BottomSheet } from "@/components/bottom-sheet";
import { ChoicePicker } from "@/components/choice-picker";
import { ErrorMessage } from "@/components/error-message";
import { Button } from "@/components/ui/button";
import { Label } from "@/components/ui/label";
import { Text } from "@/components/ui/text";
import { errorMessage } from "@/lib/errors";
import { defaultTripLists, type ShoppingScope } from "@/lib/shopping";

/**
 * Starts a shopping trip: the lists to shop, every scope's default list
 * ticked (B1). The sheet mounts with each opening, so the choice starts fresh.
 */
export function StartTripSheet({
  open,
  scopes,
  onClose,
  onStarted,
}: {
  open: boolean;
  scopes: ShoppingScope[];
  onClose: () => void;
  onStarted: () => void;
}) {
  return (
    <BottomSheet open={open} onClose={onClose} title="Go shopping">
      {open && <TripLists scopes={scopes} onStarted={onStarted} />}
    </BottomSheet>
  );
}

function TripLists({ scopes, onStarted }: { scopes: ShoppingScope[]; onStarted: () => void }) {
  const [picked, setPicked] = useState(() => defaultTripLists(scopes));
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string>();

  function toggle(id: string) {
    setPicked((now) => (now.includes(id) ? now.filter((p) => p !== id) : [...now, id]));
  }

  async function start() {
    setBusy(true);
    setError(undefined);
    try {
      await shopping.startTrip(picked);
      onStarted();
    } catch (e) {
      setError(errorMessage(e));
      setBusy(false);
    }
  }

  return (
    <View className="gap-4">
      <Text variant="muted">Which lists do you shop now? Everything on them shows up together, sorted by aisle.</Text>
      {scopes.map((scope) => (
        <View key={scope.householdId ?? "personal"} className="gap-2">
          <Label>{scope.name}</Label>
          <ChoicePicker
            choices={scope.lists.filter((l) => !l.archived).map((l) => ({ id: l.id, label: l.name }))}
            selected={picked}
            onSelect={toggle}
            emptyText=""
          />
        </View>
      ))}
      <ErrorMessage message={error} />
      <Button onPress={() => void start()} disabled={busy || picked.length === 0}>
        <Text>Start shopping</Text>
      </Button>
    </View>
  );
}
