import { X } from "lucide-react-native";
import type { ReactNode } from "react";
import { KeyboardAvoidingView, Modal, Platform, Pressable, ScrollView, View } from "react-native";
import { useReducedMotion } from "react-native-reanimated";
import { useSafeAreaInsets } from "react-native-safe-area-context";

import { HeaderIconButton } from "@/components/header-actions";
import { Text } from "@/components/ui/text";

/**
 * A sheet that slides up from below over a dimmed screen, for a short choice
 * or a quick entry. It closes on a tap outside, the close button or the back
 * button; it does not slide when the system asks for reduced motion.
 */
export function BottomSheet({
  open,
  onClose,
  title,
  children,
}: {
  open: boolean;
  onClose: () => void;
  title: string;
  children: ReactNode;
}) {
  const reduceMotion = useReducedMotion();
  const insets = useSafeAreaInsets();

  return (
    <Modal
      visible={open}
      transparent
      animationType={reduceMotion ? "none" : "slide"}
      onRequestClose={onClose}
      statusBarTranslucent>
      {/* The keyboard pushes the sheet up instead of covering its fields. */}
      <KeyboardAvoidingView className="flex-1 justify-end" behavior={Platform.OS === "ios" ? "padding" : undefined}>
        <Pressable aria-label="Close" onPress={onClose} className="absolute inset-0 bg-black/50" />
        <View
          role="dialog"
          aria-label={title}
          className="max-h-[92%] w-full max-w-xl gap-4 self-center rounded-t-3xl border border-border bg-card px-4 pt-3"
          style={{ paddingBottom: Math.max(insets.bottom, 16) }}>
          <View className="h-1.5 w-10 self-center rounded-full bg-muted" />
          <View className="flex-row items-center justify-between">
            <Text className="font-display text-xl">{title}</Text>
            <HeaderIconButton icon={X} label="Close" onPress={onClose} />
          </View>
          <ScrollView
            className="shrink"
            contentContainerClassName="gap-4 pb-2"
            keyboardShouldPersistTaps="handled">
            {children}
          </ScrollView>
        </View>
      </KeyboardAvoidingView>
    </Modal>
  );
}
