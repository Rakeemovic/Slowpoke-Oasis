import { Plus } from "lucide-react-native";
import { Pressable, View } from "react-native";

import { Icon } from "@/components/ui/icon";

/**
 * The "+" in the middle of the bottom bar. It opens the capture sheet instead
 * of switching to a screen, so it is a plain button, raised and filled to
 * stand out from the tabs on either side.
 */
export function AddTabButton({ onPress }: { onPress: () => void }) {
  return (
    <View className="flex-1 items-center justify-center">
      <Pressable
        role="button"
        aria-label="Add"
        onPress={onPress}
        className="h-12 w-12 items-center justify-center rounded-full bg-primary shadow-md shadow-black/20 active:opacity-80 web:hover:opacity-90">
        <Icon as={Plus} size={26} className="text-primary-foreground" />
      </Pressable>
    </View>
  );
}
