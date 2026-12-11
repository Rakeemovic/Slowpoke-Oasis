import { auth, households, ledgers, shopping } from "@/api/endpoints";
import type { Aisle, Article, Category, Dimension, Shop } from "@/api/types";

/** A scope's catalog with what its forms offer: shops and budget categories. */
export interface CatalogData {
  articles: Article[];
  shops: Shop[];
  /** The expense categories of the ledger the scope books into (rule C5). */
  categories: Category[];
}

export async function loadCatalog(householdId?: string): Promise<CatalogData> {
  const [articles, shops, ledgerId] = await Promise.all([
    shopping.articles(householdId),
    shopping.shops(householdId),
    scopeLedgerId(householdId),
  ]);
  const categories = ledgerId ? await ledgers.categories(ledgerId) : [];
  return { articles, shops, categories: categories.filter((c) => !c.is_income) };
}

/** The household's ledger, or the user's personal one. */
async function scopeLedgerId(householdId?: string): Promise<string | undefined> {
  if (householdId) {
    return (await households.list()).find((h) => h.id === householdId)?.ledger_id;
  }
  return (await auth.me()).personal_ledger_id ?? undefined;
}

/** The units a package size is typed in, and their factor to the base unit (rule C2). */
export const UNITS: { unit: string; dimension: Dimension; factor: number }[] = [
  { unit: "g", dimension: "mass", factor: 1 },
  { unit: "kg", dimension: "mass", factor: 1000 },
  { unit: "ml", dimension: "volume", factor: 1 },
  { unit: "l", dimension: "volume", factor: 1000 },
  { unit: "pcs", dimension: "count", factor: 1 },
];

export const BASE_UNIT: Record<Dimension, string> = { mass: "g", volume: "ml", count: "pcs" };

const MAX_PACKAGE = 10_000_000;

/** "1,5" kg → 1500; null unless a whole amount from 1 to 10,000,000 in the base unit (rule C7). */
export function toBaseAmount(input: string, unit: string): number | null {
  const factor = UNITS.find((u) => u.unit === unit)?.factor;
  const value = Number(input.trim().replace(",", "."));
  if (!factor || !input.trim() || !Number.isFinite(value)) {
    return null;
  }
  const base = Math.round(value * factor);
  return base >= 1 && base <= MAX_PACKAGE && Math.abs(base - value * factor) < 1e-6 ? base : null;
}

// Standard categories whose name says where in the shop their articles are.
const CATEGORY_AISLES: Record<string, Aisle> = {
  drugstore: "drugstore",
  pets: "pets",
  snacks: "snacks",
  household: "household",
};

/** The aisle suggested for an article of this category, if its name gives one. */
export function suggestedAisle(categoryName: string): Aisle | undefined {
  return CATEGORY_AISLES[categoryName.trim().toLowerCase()];
}

/** The article of that name, ignoring case like the backend (rule C1). */
export function articleNamed(articles: Article[], name: string): Article | undefined {
  const wanted = name.trim().toLowerCase();
  return articles.find((a) => a.name.toLowerCase() === wanted);
}

/** An active article together with the scope whose catalog holds it. */
export interface ScopedArticle {
  article: Article;
  householdId?: string;
  scopeName: string;
}

/** The active articles of every scope, in the order of the scopes. */
export async function loadAllArticles(scopes: { householdId?: string; name: string }[]): Promise<ScopedArticle[]> {
  const perScope = await Promise.all(scopes.map((s) => shopping.articles(s.householdId)));
  return scopes.flatMap((s, i) =>
    perScope[i].filter((a) => !a.archived).map((article) => ({ article, householdId: s.householdId, scopeName: s.name })),
  );
}

/**
 * Up to five articles whose name contains the text, ignoring case: names that
 * start with it first, each name once, preferring the target scope's article
 * so that it is used instead of a copy.
 */
export function suggestArticles(all: ScopedArticle[], text: string, householdId?: string): ScopedArticle[] {
  const wanted = text.trim().toLowerCase();
  if (!wanted) {
    return [];
  }
  const rank = (s: ScopedArticle) =>
    (s.article.name.toLowerCase().startsWith(wanted) ? 0 : 2) + (s.householdId === householdId ? 0 : 1);
  const seen = new Set<string>();
  return all
    .filter((s) => s.article.name.toLowerCase().includes(wanted))
    .sort((a, b) => rank(a) - rank(b) || a.article.name.localeCompare(b.article.name))
    .filter((s) => {
      const name = s.article.name.toLowerCase();
      return !seen.has(name) && seen.add(name);
    })
    .slice(0, 5);
}
