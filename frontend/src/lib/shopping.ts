import { households, shopping } from "@/api/endpoints";
import type { Aisle, ShoppingList } from "@/api/types";
import { readDeviceValue, storeDeviceValue } from "@/lib/device-storage";

/** Where shopping lists live: a household, or the user alone (rule S1). */
export interface ShoppingScope {
  /** Unset for the user's own lists. */
  householdId?: string;
  /** The household's name, or "Personal". */
  name: string;
  lists: ShoppingList[];
}

/** A list together with its scope, enough to reach it through the API. */
export interface OpenList {
  list: ShoppingList;
  householdId?: string;
  scopeName: string;
}

/**
 * The lists of all scopes: the households first, as their lists are shared,
 * then the personal ones. Reading creates each scope's default list (S6).
 */
export async function loadShoppingScopes(): Promise<ShoppingScope[]> {
  const mine = await households.list();
  const scopes = [...mine.map((h) => ({ householdId: h.id, name: h.name })), { householdId: undefined, name: "Personal" }];
  const lists = await Promise.all(scopes.map((s) => shopping.lists(s.householdId)));
  return scopes.map((s, i) => ({ ...s, lists: lists[i] }));
}

/** Every active list with its scope, in the order of loadShoppingScopes. */
export function activeLists(scopes: ShoppingScope[]): OpenList[] {
  return scopes.flatMap((s) =>
    s.lists.filter((l) => !l.archived).map((list) => ({ list, householdId: s.householdId, scopeName: s.name })),
  );
}

// The module opens the list used last on this device, like Money its ledger.
const KEY = "last-shopping-list";

export function storeLastShoppingList(listId: string): void {
  storeDeviceValue(KEY, listId);
}

/**
 * The list the module and the "+" sheet start with: the one used last on this
 * device while it is still active and the user's, else the first default list,
 * which is a household's when the user has one.
 */
export function listToOpen(scopes: ShoppingScope[]): OpenList | undefined {
  const lists = activeLists(scopes);
  const last = readDeviceValue(KEY);
  return lists.find((l) => l.list.id === last) ?? lists.find((l) => l.list.is_default) ?? lists[0];
}

/** The fixed aisles in walking order (rule C4) with their labels. */
export const AISLES: { value: Aisle; label: string }[] = [
  { value: "produce", label: "Produce" },
  { value: "bakery", label: "Bakery" },
  { value: "dairy", label: "Dairy" },
  { value: "meat_fish", label: "Meat & fish" },
  { value: "pantry_goods", label: "Pantry" },
  { value: "snacks", label: "Snacks" },
  { value: "drinks", label: "Drinks" },
  { value: "frozen", label: "Frozen" },
  { value: "drugstore", label: "Drugstore" },
  { value: "household", label: "Household" },
  { value: "pets", label: "Pets" },
  { value: "other", label: "Other" },
];

export function aisleLabel(aisle: Aisle): string {
  return AISLES.find((a) => a.value === aisle)?.label ?? aisle;
}
