import { ApiError } from "@/api/client";
import { households, shopping } from "@/api/endpoints";
import type { Aisle, Dimension, Product, Shop, ShoppingItem, ShoppingList, ShoppingTrip } from "@/api/types";
import { readDeviceValue, storeDeviceValue } from "@/lib/device-storage";
import { formatCents } from "@/lib/money";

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
 * which is a household's when the user has one. During a trip only its lists
 * count, so items added in the shop land on a list being shopped.
 */
export function listToOpen(scopes: ShoppingScope[], trip?: ShoppingTrip | null): OpenList | undefined {
  const all = activeLists(scopes);
  const lists = trip ? all.filter((l) => trip.lists.some((t) => t.id === l.list.id)) : all;
  const last = readDeviceValue(KEY);
  return lists.find((l) => l.list.id === last) ?? lists.find((l) => l.list.is_default) ?? lists[0];
}

/** The open shopping trip, or null without one. */
export async function loadTrip(): Promise<ShoppingTrip | null> {
  try {
    return await shopping.trip();
  } catch (e) {
    if (e instanceof ApiError && e.status === 404) {
      return null;
    }
    throw e;
  }
}

/** The lists a new trip starts with: every scope's default list (B1). */
export function defaultTripLists(scopes: ShoppingScope[]): string[] {
  return activeLists(scopes)
    .filter((l) => l.list.is_default)
    .map((l) => l.list.id);
}

/** An item of a trip list, with what it takes to change it and to mark it. */
export interface TripItem extends ShoppingItem {
  listId: string;
  householdId?: string;
  /** The household's name, or "Me". */
  marker: string;
}

/** The items of every list of the trip. */
export async function loadTripItems(trip: ShoppingTrip, scopes: ShoppingScope[]): Promise<TripItem[]> {
  const perList = await Promise.all(
    trip.lists.map(async (list) => {
      const householdId = list.household_id ?? undefined;
      const marker = householdId ? (scopes.find((s) => s.householdId === householdId)?.name ?? "Household") : "Me";
      const items = await shopping.items(householdId, list.id);
      return items.map((item) => ({ ...item, listId: list.id, householdId, marker }));
    }),
  );
  return perList.flat();
}

/**
 * The open items by aisle in walking order (rule C4), alphabetical inside an
 * aisle; items without an aisle join "Other" at the end.
 */
export function aisleGroups(items: TripItem[]): { aisle: Aisle; label: string; items: TripItem[] }[] {
  return AISLES.map(({ value, label }) => ({
    aisle: value,
    label,
    items: items.filter((i) => (itemAisle(i) ?? "other") === value).sort(byText),
  })).filter((g) => g.items.length > 0);
}

export function byText(a: ShoppingItem, b: ShoppingItem): number {
  return itemName(a).localeCompare(itemName(b));
}

/** What an item is called: its free text or its article's name. */
export function itemName(item: ShoppingItem): string {
  return item.free_text ?? item.article_name ?? "";
}

/** The item's own aisle, else its article's. */
export function itemAisle(item: ShoppingItem): Aisle | null {
  return item.aisle ?? item.article_aisle;
}

/** "2 l" for free text; "500 g · 2 packages" for an article item; empty without either. */
export function itemAmount(item: ShoppingItem): string {
  if (!item.article_dimension) {
    return item.quantity_note ?? "";
  }
  return [
    item.amount_needed !== null && formatPackage(item.amount_needed, item.article_dimension),
    item.packages !== null && (item.packages === 1 ? "1 package" : `${item.packages} packages`),
  ]
    .filter(Boolean)
    .join(" · ");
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

/** A package size in the article's base unit, e.g. "500 g", "1.5 l", "6 pcs". */
export function formatPackage(amount: number, dimension: Dimension): string {
  if (dimension === "count") {
    return `${amount} pcs`;
  }
  const [small, big] = dimension === "mass" ? ["g", "kg"] : ["ml", "l"];
  return amount >= 1000 ? `${(amount / 1000).toLocaleString()} ${big}` : `${amount} ${small}`;
}

/** "500 g · 1,29 € · Aldi · Default": size, price, shop and, if asked, the default mark. */
export function productText(product: Product, dimension: Dimension, shops: Shop[] = [], markDefault = false): string {
  const shop = product.shop_id && shops.find((s) => s.id === product.shop_id)?.name;
  return [
    formatPackage(product.package_amount, dimension),
    product.price_cents !== null && formatCents(product.price_cents),
    shop,
    markDefault && product.is_default && "Default",
    product.archived && "Archived",
  ]
    .filter(Boolean)
    .join(" · ");
}
