import { colorScheme } from "nativewind";

import { readDeviceValue, storeDeviceValue } from "@/lib/device-storage";

export type Scheme = "light" | "dark";

const KEY = "color-scheme";

/** The app is dark unless the user switched to light; it does not follow the system. */
export function savedScheme(): Scheme {
  return readDeviceValue(KEY) === "light" ? "light" : "dark";
}

/** Applies the saved scheme. Called once when the app starts. */
export function applySavedScheme(): void {
  colorScheme.set(savedScheme());
}

/** Switches the scheme and remembers the choice for the next start. */
export function chooseScheme(scheme: Scheme): void {
  colorScheme.set(scheme);
  storeDeviceValue(KEY, scheme);
}
