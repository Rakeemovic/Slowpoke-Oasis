import * as SecureStore from "expo-secure-store";

// Small settings that belong to this device, kept with SecureStore, which the
// app already uses for the login token. Its synchronous API lets a saved
// setting apply before the first screen is drawn, so the app does not flash.

export function readDeviceValue(key: string): string | null {
  try {
    return SecureStore.getItem(key);
  } catch {
    return null;
  }
}

export function storeDeviceValue(key: string, value: string): void {
  try {
    SecureStore.setItem(key, value);
  } catch {
    // Not remembered; the choice still applies until the app restarts.
  }
}
