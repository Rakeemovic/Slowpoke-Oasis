import { useState } from "react";
import { View, type AccessibilityActionEvent, type LayoutChangeEvent } from "react-native";
import { GestureDetector, usePanGesture } from "react-native-gesture-handler";

import { cn } from "@/lib/utils";

/**
 * A slider that snaps to fixed stops, spread evenly over the track, so short
 * values get as much room as long ones. While dragging it shows the value it
 * would snap to; `onChange` runs once, when it is let go. Screen readers
 * adjust it a stop at a time (swipe up/down on Android).
 */
export function StopsSlider({
  stops,
  value,
  label,
  valueText,
  fillClassName,
  onChange,
}: {
  stops: number[];
  value: number;
  label: string;
  valueText: (value: number) => string;
  /** The colour of the filled part and the thumb, e.g. a module hue's fill. */
  fillClassName: string;
  onChange: (value: number) => void;
}) {
  const [width, setWidth] = useState(0);
  const [dragged, setDragged] = useState<number>();
  const last = stops.length - 1;
  const current = dragged ?? nearestIndex(stops, value);
  const at = (x: number) => (width > 0 ? Math.min(last, Math.max(0, Math.round((x / width) * last))) : current);

  // runOnJS: the thumb moves through React state, which is enough here and keeps worklets out.
  const pan = usePanGesture({
    runOnJS: true,
    minDistance: 1,
    onUpdate: (e) => setDragged(at(e.x)),
    onDeactivate: (e) => {
      setDragged(undefined);
      if (!e.canceled) {
        commit(at(e.x));
      }
    },
  });

  function commit(index: number) {
    if (stops[index] !== value) {
      onChange(stops[index]);
    }
  }

  function onAction(e: AccessibilityActionEvent) {
    const step = e.nativeEvent.actionName === "increment" ? 1 : -1;
    commit(Math.min(last, Math.max(0, current + step)));
  }

  const share = last > 0 ? current / last : 0;
  return (
    <GestureDetector gesture={pan} userSelect="none">
      <View
        accessible
        accessibilityRole="adjustable"
        aria-label={label}
        aria-valuemin={stops[0]}
        aria-valuemax={stops[last]}
        aria-valuenow={stops[current]}
        aria-valuetext={valueText(stops[current])}
        accessibilityActions={[
          { name: "increment", label: "More" },
          { name: "decrement", label: "Less" },
        ]}
        onAccessibilityAction={onAction}
        onLayout={(e: LayoutChangeEvent) => setWidth(e.nativeEvent.layout.width)}
        className="h-10 justify-center web:cursor-pointer">
        <View className="h-2 rounded-full bg-muted">
          <View className={cn("h-2 rounded-full", fillClassName)} style={{ width: `${share * 100}%` }} />
        </View>
        <View
          className={cn("absolute h-6 w-6 rounded-full border-2 border-background", fillClassName)}
          style={{ left: share * width - 12 }}
        />
      </View>
    </GestureDetector>
  );
}

function nearestIndex(stops: number[], value: number): number {
  let best = 0;
  stops.forEach((stop, i) => {
    if (Math.abs(stop - value) < Math.abs(stops[best] - value)) {
      best = i;
    }
  });
  return best;
}
