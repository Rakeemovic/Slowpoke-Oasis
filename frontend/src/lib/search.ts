/**
 * Mirrors the server's rule for a search query (rule X23): at least two
 * characters, or an amount in euros such as "12", "12,5" or "12.50 €". The
 * screen only asks the server for queries it would accept.
 */
const AMOUNT = /^\d{1,9}(?:[.,]\d{1,2})?\s*€?$/;

export function isSearchable(query: string): boolean {
  const trimmed = query.trim();
  return [...trimmed].length >= 2 || AMOUNT.test(trimmed);
}
