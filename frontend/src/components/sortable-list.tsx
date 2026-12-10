import { GripVertical } from "lucide-react-native";
import { useState, type ReactNode } from "react";
import { View, type AccessibilityActionEvent } from "react-native";
import { GestureDetector, usePanGesture } from "react-native-gesture-handler";

import { Icon } from "@/components/ui/icon";
import { cn } from "@/lib/utils";

interface Drag {
  from: number;
  dy: number;
}

/**
 * A list whose rows are reordered by dragging a handle. All rows have the
 * same height (`rowHeight`), so the place a row is dropped on follows from
 * how far it was dragged; the rows in between move aside while dragging.
 * Screen readers get "Move up" and "Move down" on each handle instead
 * (decided for #162). `onMove` gets the old and the new index; the list
 * itself keeps no order, the caller saves it.
 */
export function SortableList<T extends { id: string }>({
  items,
  rowHeight,
  label,
  disabled,
  onMove,
  renderRow,
}: {
  items: T[];
  rowHeight: number;
  /** What a screen reader calls the row, e.g. its title. */
  label: (item: T) => string;
  /** Hides the handles, e.g. while a row is being edited. */
  disabled?: boolean;
  onMove: (from: number, to: number) => void;
  /** The row without its handle, which the list puts in front of it. */
  renderRow: (item: T) => ReactNode;
}) {
  const [drag, setDrag] = useState<Drag>();
  const last = items.length - 1;
  const target = drag ? clamp(drag.from + Math.round(drag.dy / rowHeight), 0, last) : undefined;

  function drop(from: number, dy: number) {
    setDrag(undefined);
    const to = clamp(from + Math.round(dy / rowHeight), 0, last);
    if (to !== from) {
      onMove(from, to);
    }
  }

  return (
    <View>
      {items.map((item, index) => (
        <View
          key={item.id}
          style={{ height: rowHeight, transform: [{ translateY: shift(index, drag, target, rowHeight) }] }}
          // The shadow classes stay the same in both states, only colours
          // change: NativeWind crashes on Android otherwise (see KindButton).
          className={cn(
            "rounded-xl shadow-md",
            drag?.from === index ? "z-10 bg-card shadow-black/20" : "z-0 bg-transparent shadow-transparent",
          )}>
          <View className="flex-1 flex-row items-center">
            {!disabled && items.length > 1 && (
              <DragHandle
                label={label(item)}
                canMoveUp={index > 0}
                canMoveDown={index < last}
                onDrag={(dy) => setDrag({ from: index, dy })}
                onDrop={(dy) => drop(index, dy)}
                onStep={(step) => onMove(index, index + step)}
              />
            )}
            <View className="flex-1">{renderRow(item)}</View>
          </View>
        </View>
      ))}
    </View>
  );
}

/** How far a row is moved while another one is dragged. */
function shift(index: number, drag: Drag | undefined, target: number | undefined, rowHeight: number): number {
  if (!drag || target === undefined) {
    return 0;
  }
  if (index === drag.from) {
    return drag.dy;
  }
  // Rows between the old and the new place make room for the dragged one.
  if (drag.from < target && index > drag.from && index <= target) {
    return -rowHeight;
  }
  if (target < drag.from && index >= target && index < drag.from) {
    return rowHeight;
  }
  return 0;
}

function clamp(value: number, min: number, max: number): number {
  return Math.min(Math.max(value, min), max);
}

function DragHandle({
  label,
  canMoveUp,
  canMoveDown,
  onDrag,
  onDrop,
  onStep,
}: {
  label: string;
  canMoveUp: boolean;
  canMoveDown: boolean;
  onDrag: (dy: number) => void;
  onDrop: (dy: number) => void;
  onStep: (step: -1 | 1) => void;
}) {
  // runOnJS: the rows move through React state, which is enough for a short
  // list and keeps the code free of worklets.
  const pan = usePanGesture({
    runOnJS: true,
    minDistance: 4,
    onUpdate: (e) => onDrag(e.translationY),
    onDeactivate: (e) => onDrop(e.canceled ? 0 : e.translationY),
  });

  const actions = [
    ...(canMoveUp ? [{ name: "moveUp", label: "Move up" }] : []),
    ...(canMoveDown ? [{ name: "moveDown", label: "Move down" }] : []),
  ];

  function onAction(e: AccessibilityActionEvent) {
    onStep(e.nativeEvent.actionName === "moveUp" ? -1 : 1);
  }

  return (
    <GestureDetector gesture={pan} userSelect="none">
      <View
        accessible
        aria-label={`Reorder ${label}`}
        accessibilityHint="Drag up or down"
        accessibilityActions={actions}
        onAccessibilityAction={onAction}
        className="h-full w-9 items-center justify-center web:cursor-grab">
        <Icon as={GripVertical} size={18} className="text-muted-foreground" />
      </View>
    </GestureDetector>
  );
}
