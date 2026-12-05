import { Plus, X } from "lucide-react-native";
import { Modal, Pressable, View } from "react-native";
import { useReducedMotion } from "react-native-reanimated";
import { useSafeAreaInsets } from "react-native-safe-area-context";

import { EmptyState } from "@/components/empty-state";
import { HeaderIconButton } from "@/components/header-actions";
import { Text } from "@/components/ui/text";

/**
 * The sheet behind the "+" in the bottom bar: the one place to capture
 * something new. It slides up from below and closes on a tap outside, the
 * close button or the back button. What can be captured comes later; for
 * now it says so.
 */
export function CaptureSheet({ open, onClose }: { open: boolean; onClose: () => void }) {
  const reduceMotion = useReducedMotion();
  const insets = useSafeAreaInsets();

  return (
    <Modal
      visible={open}
      transparent
      animationType={reduceMotion ? "none" : "slide"}
      onRequestClose={onClose}
      statusBarTranslucent>
      <View className="flex-1 justify-end">
        <Pressable aria-label="Close" onPress={onClose} className="absolute inset-0 bg-black/50" />
        <View
          role="dialog"
          aria-label="Add"
          className="w-full max-w-xl gap-4 self-center rounded-t-3xl border border-border bg-card px-4 pt-3"
          style={{ paddingBottom: Math.max(insets.bottom, 16) }}>
          <View className="h-1.5 w-10 self-center rounded-full bg-muted" />
          <View className="flex-row items-center justify-between">
            <Text className="font-display text-xl">Add</Text>
            <HeaderIconButton icon={X} label="Close" onPress={onClose} />
          </View>
          <EmptyState
            icon={Plus}
            title="Coming soon"
            text="Expenses, quests and shopping items will be added from here."
          />
        </View>
      </View>
    </Modal>
  );
}
