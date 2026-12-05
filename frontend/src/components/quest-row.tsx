import { Link } from "expo-router";
import { Check, ChevronRight } from "lucide-react-native";
import { Pressable, View } from "react-native";

import type { Task } from "@/api/types";
import { Button } from "@/components/ui/button";
import { Icon } from "@/components/ui/icon";
import { Text } from "@/components/ui/text";
import { moduleHue } from "@/lib/hues";
import { cn } from "@/lib/utils";

const HUE = moduleHue("quests");

/**
 * One quest in a list: a round check box to tick it off (or open it again)
 * and the rest of the row, which opens the quest to edit it. Two targets in
 * one row, so ticking a quest off never opens it by mistake. On Today an
 * open quest also has "Later", which returns it to the backlog.
 */
export function QuestRow({
  task,
  details,
  busy,
  onToggle,
  onLater,
}: {
  task: Task;
  /** Size, category and dates, see questDetails. */
  details: string;
  busy: boolean;
  onToggle: () => void;
  onLater?: () => void;
}) {
  const done = task.done_at !== null;
  return (
    <View className="min-h-14 flex-row items-center">
      <Pressable
        role="checkbox"
        aria-checked={done}
        aria-label={task.title}
        disabled={busy}
        onPress={onToggle}
        hitSlop={4}
        className="h-14 w-14 items-center justify-center active:bg-accent web:hover:bg-accent/50">
        <View
          className={cn(
            "h-6 w-6 items-center justify-center rounded-full border-2",
            // Only colours change between the states (NativeWind, see KindButton).
            done ? cn(HUE.border, HUE.fill) : "border-muted-foreground bg-transparent",
          )}>
          {done && <Icon as={Check} size={14} className="text-primary-foreground" />}
        </View>
      </Pressable>
      <Link href={{ pathname: "/quests/[questId]", params: { questId: task.id } }} asChild>
        <Pressable
          role="link"
          className="min-h-14 flex-1 flex-row items-center gap-3 py-3 pr-4 active:bg-accent web:hover:bg-accent/50">
          <View className="flex-1 gap-0.5">
            <Text className={cn("font-medium", done && "text-muted-foreground line-through")} numberOfLines={2}>
              {task.title}
            </Text>
            {!!details && (
              <Text variant="muted" numberOfLines={1}>
                {details}
              </Text>
            )}
          </View>
          {!onLater && <Icon as={ChevronRight} size={18} className="text-muted-foreground" />}
        </Pressable>
      </Link>
      {onLater && !done && (
        <Button variant="ghost" size="sm" onPress={onLater} disabled={busy} aria-label={`Later: ${task.title}`} className="mr-2">
          <Text className="text-muted-foreground">Later</Text>
        </Button>
      )}
    </View>
  );
}
