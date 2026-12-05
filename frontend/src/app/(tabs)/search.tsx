import { useFocusEffect } from "expo-router";
import { Search, SearchX } from "lucide-react-native";
import { useCallback, useRef, useState, type ComponentRef } from "react";
import { TextInput, View } from "react-native";

import { ledgers, pots as potsApi } from "@/api/endpoints";
import type { Category, Pot, SearchResult } from "@/api/types";
import { EmptyState } from "@/components/empty-state";
import { ErrorMessage } from "@/components/error-message";
import { ListSection } from "@/components/list";
import { Screen } from "@/components/screen";
import { TransactionRow } from "@/components/transaction-row";
import { Button } from "@/components/ui/button";
import { Icon } from "@/components/ui/icon";
import { Skeleton } from "@/components/ui/skeleton";
import { Text } from "@/components/ui/text";
import { useLoader } from "@/hooks/use-loader";
import { useSearch } from "@/hooks/use-search";
import { dayHeading } from "@/lib/dates";
import { loadMyLedgers } from "@/lib/ledgers";
import { cn } from "@/lib/utils";

/** What a search result needs from its ledger to be shown like in the ledger's own list. */
interface LedgerContext {
  kind: "personal" | "household";
  categories: Category[];
  pots: Pot[];
}

/** Categories and pots of every ledger, so rows from any ledger show their names. */
async function loadLedgerContexts(): Promise<Record<string, LedgerContext>> {
  const list = await loadMyLedgers();
  const entries = await Promise.all(
    list.map(async (ledger) => {
      const [categories, pots] = await Promise.all([ledgers.categories(ledger.id), potsApi.list(ledger.id)]);
      return [ledger.id, { kind: ledger.kind, categories, pots }] as const;
    }),
  );
  return Object.fromEntries(entries);
}

/** Search across the whole app. For now it finds bookings in all ledgers (rule X23). */
export default function SearchScreen() {
  const [input, setInput] = useState("");
  const [focused, setFocused] = useState(false);
  const search = useSearch(input);
  const contexts = useLoader(loadLedgerContexts);
  const field = useRef<ComponentRef<typeof TextInput>>(null);

  // Opening Search, e.g. from the field on Home, is a wish to type. With
  // results on screen, the keyboard would only cover them.
  const typed = useRef("");
  const type = (text: string) => {
    typed.current = text;
    setInput(text);
  };
  useFocusEffect(
    useCallback(() => {
      if (!typed.current) {
        field.current?.focus();
      }
    }, []),
  );

  const results = search.results ?? [];
  const settled = !search.pending && !search.loading;
  return (
    <Screen>
      {/* The frame shows where typing goes. Only its colour changes: classes that
          set CSS variables (ring-*, shadow-*) must not appear only in one state. */}
      <View
        className={cn(
          "flex-row items-center gap-2.5 rounded-xl border bg-card px-4",
          focused ? "border-ring" : "border-input",
        )}>
        <Icon as={Search} size={18} className="text-muted-foreground" />
        {/* A plain TextInput: the box around it is the field, with the icon inside. */}
        <TextInput
          ref={field}
          value={input}
          onChangeText={type}
          onFocus={() => setFocused(true)}
          onBlur={() => setFocused(false)}
          aria-label="Search bookings"
          placeholder="Search bookings…"
          autoCapitalize="none"
          autoCorrect={false}
          returnKeyType="search"
          className="h-12 flex-1 text-base text-foreground placeholder:text-muted-foreground web:outline-none"
        />
      </View>
      <ErrorMessage message={search.error ?? contexts.error} onRetry={search.retry} />
      {!search.query && !search.loading && (
        <EmptyState
          icon={Search}
          title="Search your bookings"
          text="Find bookings in all your ledgers by note, category, pot, person, or an exact amount such as 12,50."
        />
      )}
      {search.loading && !search.results && <Skeleton className="h-40 w-full rounded-2xl" />}
      {settled && !!search.query && results.length === 0 && (
        <EmptyState
          icon={SearchX}
          title={`No matches for “${search.query}”`}
          text="Try part of a word, or an amount exactly as booked."
        />
      )}
      {!!search.query && results.length > 0 && (
        <ListSection title={results.length === 1 ? "1 booking" : `${results.length}${search.hasMore ? "+" : ""} bookings`}>
          {results.map((result) => (
            <ResultRow key={result.id} result={result} context={contexts.data?.[result.ledger_id]} />
          ))}
        </ListSection>
      )}
      {!!search.query && search.hasMore && (
        <Button variant="outline" onPress={search.loadMore} disabled={search.loadingMore}>
          <Text>{search.loadingMore ? "Loading…" : "Load more"}</Text>
        </Button>
      )}
    </Screen>
  );
}

/** A result looks like a row in its ledger's list, led by the ledger's name and the day. */
function ResultRow({ result, context }: { result: SearchResult; context?: LedgerContext }) {
  const kind = context?.kind ?? "household";
  return (
    <TransactionRow
      tx={result}
      categories={context?.categories ?? []}
      pots={context?.pots ?? []}
      showAuthor={kind !== "personal"}
      kind={kind}
      place={`${result.ledger_name} · ${dayHeading(result.booked_on)}`}
    />
  );
}
