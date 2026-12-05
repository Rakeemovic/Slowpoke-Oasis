import { useFocusEffect } from "expo-router";
import { useCallback, useEffect, useRef, useState } from "react";

import { ledgers } from "@/api/endpoints";
import type { SearchResult } from "@/api/types";
import { errorMessage } from "@/lib/errors";
import { onRefreshRequest } from "@/lib/refresh";
import { isSearchable } from "@/lib/search";

/** How long typing must pause before the search starts, so not every key sends a request. */
const DEBOUNCE_MS = 300;
const PAGE_SIZE = 50;
/** The most the server returns per request. */
const MAX_PAGE_SIZE = 500;

interface SearchState {
  /** The query the shown results belong to. */
  query: string;
  results?: SearchResult[];
  /** True while the last page was full, so there may be more. */
  hasMore: boolean;
  loading: boolean;
  loadingMore: boolean;
  error?: string;
}

const IDLE: SearchState = { query: "", hasMore: false, loading: false, loadingMore: false };

/**
 * Searches the bookings of all the user's ledgers for `input` once typing
 * pauses. Answers to an older query are dropped, so a slow response cannot
 * replace the results of a newer one. While the screen is in view, the
 * search reruns when it comes back into view and on requestRefresh, so an
 * edited booking shows its new state.
 */
export function useSearch(input: string) {
  const query = useDebounced(input.trim(), DEBOUNCE_MS);
  const [state, setState] = useState<SearchState>(IDLE);
  // Counts the searches started; an answer only counts if no newer one started.
  const latest = useRef(0);
  const shown = useRef({ query: "", count: 0 });

  const search = useCallback(async () => {
    const run = ++latest.current;
    if (!isSearchable(query)) {
      shown.current = { query: "", count: 0 };
      setState(IDLE);
      return;
    }
    // A rerun of the same query keeps as many results as are shown, so the list does not shrink back.
    const keep = shown.current.query === query ? shown.current.count : 0;
    const limit = Math.min(Math.max(keep, PAGE_SIZE), MAX_PAGE_SIZE);
    setState((previous) => ({ ...previous, loading: true, error: undefined }));
    try {
      const results = await ledgers.search(query, { limit, offset: 0 });
      if (run !== latest.current) {
        return;
      }
      shown.current = { query, count: results.length };
      setState({ query, results, hasMore: results.length === limit, loading: false, loadingMore: false });
    } catch (error) {
      if (run === latest.current) {
        setState((previous) => ({ ...previous, error: errorMessage(error), loading: false }));
      }
    }
  }, [query]);

  const loadMore = useCallback(async () => {
    const run = latest.current;
    setState((previous) => ({ ...previous, loadingMore: true, error: undefined }));
    try {
      const page = await ledgers.search(query, { limit: PAGE_SIZE, offset: shown.current.count });
      if (run !== latest.current) {
        return;
      }
      setState((previous) => {
        // Bookings made meanwhile shift the offsets, so the same entry can arrive twice.
        const known = new Set(previous.results?.map((r) => r.id));
        const results = [...(previous.results ?? []), ...page.filter((r) => !known.has(r.id))];
        shown.current = { query, count: results.length };
        return { ...previous, results, hasMore: page.length === PAGE_SIZE, loadingMore: false };
      });
    } catch (error) {
      if (run === latest.current) {
        setState((previous) => ({ ...previous, error: errorMessage(error), loadingMore: false }));
      }
    }
  }, [query]);

  useFocusEffect(
    useCallback(() => {
      void search();
      return onRefreshRequest(() => void search());
    }, [search]),
  );

  return { ...state, pending: query !== input.trim(), retry: search, loadMore };
}

/** `value`, but only once it has stayed the same for `delay` milliseconds. */
function useDebounced<T>(value: T, delay: number): T {
  const [settled, setSettled] = useState(value);
  useEffect(() => {
    const timer = setTimeout(() => setSettled(value), delay);
    return () => clearTimeout(timer);
  }, [value, delay]);
  return settled;
}
