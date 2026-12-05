import { Plus } from "lucide-react-native";

import { BottomSheet } from "@/components/bottom-sheet";
import { EmptyState } from "@/components/empty-state";

/**
 * The sheet behind the "+" in the bottom bar: the one place to capture
 * something new. What can be captured comes later; for now it says so.
 */
export function CaptureSheet({ open, onClose }: { open: boolean; onClose: () => void }) {
  return (
    <BottomSheet open={open} onClose={onClose} title="Add">
      <EmptyState icon={Plus} title="Coming soon" text="Expenses, quests and shopping items will be added from here." />
    </BottomSheet>
  );
}
