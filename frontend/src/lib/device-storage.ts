// Small settings that belong to this device (color scheme, game terms, dismissed
// cards). In the browser they live in localStorage. Storage can be blocked
// (private mode, disabled site data); then reading gives null and the caller
// falls back to its default, and a stored choice only lasts until a reload.

export function readDeviceValue(key: string): string | null {
  try {
    return globalThis.localStorage?.getItem(key) ?? null;
  } catch {
    return null;
  }
}

export function storeDeviceValue(key: string, value: string): void {
  try {
    globalThis.localStorage?.setItem(key, value);
  } catch {
    // Not remembered; the choice still applies until the page is reloaded.
  }
}
