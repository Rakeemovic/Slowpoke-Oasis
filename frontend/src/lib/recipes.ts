import type { Article, Dimension, RecipeIngredient, RecipeUnit } from "@/api/types";

/** The units a recipe amount is typed in and their factor to the base unit (rules O1, O2). */
export const RECIPE_UNITS: { unit: RecipeUnit; label: string; dimension: Dimension; factor: number }[] = [
  { unit: "g", label: "g", dimension: "mass", factor: 1 },
  { unit: "kg", label: "kg", dimension: "mass", factor: 1000 },
  { unit: "ml", label: "ml", dimension: "volume", factor: 1 },
  { unit: "l", label: "l", dimension: "volume", factor: 1000 },
  { unit: "tbsp", label: "tbsp", dimension: "volume", factor: 15 },
  { unit: "tsp", label: "tsp", dimension: "volume", factor: 5 },
  { unit: "pc", label: "pcs", dimension: "count", factor: 1 },
];

export function servingsText(servings: number): string {
  return servings === 1 ? "1 serving" : `${servings} servings`;
}

/** The units an article's amount can be typed in: its dimension's, plus pieces ↔ grams with grams per piece (O2). */
export function unitsFor(article: Pick<Article, "dimension" | "piece_grams">): RecipeUnit[] {
  return RECIPE_UNITS.filter((u) => factorOf(u.unit, article) !== undefined).map((u) => u.unit);
}

/** How many base units one `unit` is for the article; undefined if it does not fit. */
export function factorOf(unit: RecipeUnit, article: Pick<Article, "dimension" | "piece_grams">): number | undefined {
  const u = RECIPE_UNITS.find((x) => x.unit === unit);
  if (!u) {
    return undefined;
  }
  if (u.dimension === article.dimension) {
    return u.factor;
  }
  if (article.piece_grams && u.unit === "pc" && article.dimension === "mass") {
    return article.piece_grams;
  }
  if (article.piece_grams && u.unit === "g" && article.dimension === "count") {
    return 1 / article.piece_grams;
  }
  return undefined;
}

export function unitLabel(unit: RecipeUnit): string {
  return RECIPE_UNITS.find((u) => u.unit === unit)?.label ?? unit;
}

const BASE_LABEL: Record<Dimension, string> = { mass: "g", volume: "ml", count: "pcs" };

/**
 * An ingredient's amount as typed, e.g. "2 tbsp" or "1.5 kg", "to taste" for 0.
 * Without the article (or a fitting unit) it shows the base unit, or only the number.
 */
export function ingredientAmount(ing: Pick<RecipeIngredient, "amount" | "unit">, article?: Article): string {
  if (ing.amount === 0) {
    return "to taste";
  }
  const factor = ing.unit && article ? factorOf(ing.unit, article) : undefined;
  if (ing.unit && factor) {
    return `${round(ing.amount / factor).toLocaleString()} ${unitLabel(ing.unit)}`;
  }
  return article ? `${ing.amount.toLocaleString()} ${BASE_LABEL[article.dimension]}` : ing.amount.toLocaleString();
}

function round(n: number): number {
  return Math.round(n * 100) / 100;
}

const BASE_UNIT: Record<Dimension, RecipeUnit> = { mass: "g", volume: "ml", count: "pc" };

/** The unit an article's amounts are stored in. */
export function baseUnit(article: Pick<Article, "dimension">): RecipeUnit {
  return BASE_UNIT[article.dimension];
}
