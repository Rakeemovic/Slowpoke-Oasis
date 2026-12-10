import type { Course } from "@/api/types";

/**
 * The courses of the teahouse in menu order, each with the price the form
 * suggests for a new reward (decided 10.12.2026 in #65). The course only
 * groups the menu; the price stays free.
 */
export const COURSES: { course: Course; suggestedPrice: number }[] = [
  { course: "tea", suggestedPrice: 5 },
  { course: "meal", suggestedPrice: 20 },
  { course: "sweets", suggestedPrice: 50 },
];

/** Whole coins from 1 to 9999 (rule G8), or undefined. */
export function parsePrice(text: string): number | undefined {
  const price = Number(text.trim());
  return Number.isInteger(price) && price >= 1 && price <= 9999 ? price : undefined;
}
