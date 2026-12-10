import { createContext, useCallback, useContext, useEffect, useMemo, useRef, useState, type ReactNode } from "react";
import { Pressable, View, type LayoutRectangle } from "react-native";
import Animated, {
  FadeIn,
  useAnimatedStyle,
  useReducedMotion,
  useSharedValue,
  withTiming,
} from "react-native-reanimated";

import { Text } from "@/components/ui/text";
import type { ModuleHue } from "@/lib/hues";
import { cn } from "@/lib/utils";

/** How long the indicator takes to slide to a new option. Short: it explains, it does not entertain. */
const SLIDE_MS = 220;

const INDICATOR_POSITION = { position: "absolute", left: 0, top: 0 } as const;
const HIDDEN = { opacity: 0 } as const;

/** What a Segmented tells its options. */
interface SegmentedContextValue {
  /** The chosen option tells its Segmented where it is, so the indicator can go there. */
  moveTo: (layout: LayoutRectangle) => void;
  /** Text class of the chosen option. */
  activeText: string;
  role: "button" | "tab";
}

const SegmentedContext = createContext<SegmentedContextValue | null>(null);

/**
 * A segmented control: a row of options of which exactly one is chosen, such
 * as expense/income. Wrap the KindButtons in a Segmented.
 *
 * One indicator (the raised card behind the chosen option) slides to the new
 * option instead of the old one switching off and the new one on. It jumps
 * on the first placement and when the system asks for reduced motion.
 *
 * Inside a module, `hue` tints the track and the chosen label in the module's
 * colour. `tabs` marks the options as tabs, for pills that switch between the
 * parts of a screen rather than set a value. `none` says that no option is
 * chosen (an optional choice); the indicator then hides and jumps to the next
 * chosen option instead of sliding from the old one.
 */
export function Segmented({
  children,
  className,
  hue,
  tabs = false,
  none = false,
}: {
  children: ReactNode;
  className?: string;
  hue?: ModuleHue;
  tabs?: boolean;
  none?: boolean;
}) {
  const reduceMotion = useReducedMotion();
  // Where the chosen option sits; reported by the option itself (see KindButton).
  const [target, setTarget] = useState<LayoutRectangle | null>(null);
  const placed = useRef(false);
  const x = useSharedValue(0);
  const y = useSharedValue(0);
  const width = useSharedValue(0);
  const height = useSharedValue(0);

  useEffect(() => {
    if (none) {
      placed.current = false;
    }
  }, [none]);

  useEffect(() => {
    if (!target) {
      return;
    }
    const animate = placed.current && !reduceMotion;
    const to = (value: number) => (animate ? withTiming(value, { duration: SLIDE_MS }) : value);
    x.value = to(target.x);
    width.value = to(target.width);
    // Only the position along the row moves; top and height follow at once.
    y.value = target.y;
    height.value = target.height;
    placed.current = true;
  }, [target, reduceMotion, x, y, width, height]);

  const moveTo = useCallback((layout: LayoutRectangle) => {
    // Layout events repeat with the same numbers; only a real change moves the indicator.
    setTarget((current) => (current && sameLayout(current, layout) ? current : layout));
  }, []);
  const context = useMemo<SegmentedContextValue>(
    () => ({ moveTo, activeText: hue?.icon ?? "text-foreground", role: tabs ? "tab" : "button" }),
    [moveTo, hue, tabs],
  );

  const indicatorStyle = useAnimatedStyle(() => ({
    transform: [{ translateX: x.value }, { translateY: y.value }],
    width: width.value,
    height: height.value,
  }));

  return (
    <View role={tabs ? "tablist" : undefined} className={cn("flex-row gap-1 rounded-xl p-1", hue?.tile ?? "bg-muted", className)}>
      {/* NativeWind classes do not reach an Animated.View with an animated style,
          so the moving view only carries position and size, and the look sits inside. */}
      <Animated.View aria-hidden pointerEvents="none" style={[INDICATOR_POSITION, indicatorStyle, (!target || none) && HIDDEN]}>
        <View className="flex-1 rounded-lg bg-card shadow-sm shadow-black/10" />
      </Animated.View>
      <SegmentedContext.Provider value={context}>{children}</SegmentedContext.Provider>
    </View>
  );
}

function sameLayout(a: LayoutRectangle, b: LayoutRectangle): boolean {
  return a.x === b.x && a.y === b.y && a.width === b.width && a.height === b.height;
}

/**
 * One option of a Segmented control. The background of the chosen option is
 * the Segmented's sliding indicator; the button itself stays transparent.
 * Both states share the same `active:` and `hover:` classes: NativeWind wants
 * to remount a component whose CSS variables or pseudo-classes appear only
 * after the first render, which crashes the app in development on Android.
 */
export function KindButton({ label, active, onPress }: { label: string; active: boolean; onPress: () => void }) {
  const segmented = useContext(SegmentedContext);
  const moveIndicator = segmented?.moveTo;
  const layout = useRef<LayoutRectangle | null>(null);

  // Becoming the chosen option (or changing size while chosen) moves the indicator here.
  useEffect(() => {
    if (active && layout.current) {
      moveIndicator?.(layout.current);
    }
  }, [active, moveIndicator]);

  return (
    <Pressable
      role={segmented?.role ?? "button"}
      aria-selected={active}
      onPress={onPress}
      onLayout={(event) => {
        layout.current = event.nativeEvent.layout;
        if (active) {
          moveIndicator?.(layout.current);
        }
      }}
      className="h-10 flex-1 items-center justify-center rounded-lg px-2 active:bg-background/40 web:hover:bg-background/30">
      <Text className={cn("text-sm font-semibold", active ? (segmented?.activeText ?? "text-foreground") : "text-muted-foreground")} numberOfLines={1}>
        {label}
      </Text>
    </Pressable>
  );
}

/**
 * The part of a screen that belongs to the chosen option of a Segmented. It
 * fades in when the option changes; Reanimated skips that when the system
 * asks for reduced motion. Content inside is mounted anew with each option.
 */
export function SegmentContent({ segment, className, children }: { segment: string; className?: string; children: ReactNode }) {
  return (
    <Animated.View key={segment} entering={FadeIn.duration(SLIDE_MS)}>
      <View className={className}>{children}</View>
    </Animated.View>
  );
}
