import { useEffect, useRef } from "react";
import { AlertCircle, FolderSearch, SearchX } from "lucide-react";
import {
  Alert,
  AlertDescription,
  AlertTitle,
  EmptyState,
  Skeleton,
} from "@wtasnorg/ui";
import { ResultCard } from "./ResultCard";
import type { SearchResult } from "../types/api";

export interface ResultsListProps {
  results: SearchResult[];
  loading: boolean;
  error: string | null;
  errorStatus: number | null;
  hasSearched: boolean;
  lastQuery: string;
  selectedIndex: number;
  onSelectIndex: (index: number) => void;
  onOpenResult: (result: SearchResult) => void;
}

export function ResultsList({
  results,
  loading,
  error,
  errorStatus,
  hasSearched,
  lastQuery,
  selectedIndex,
  onSelectIndex,
  onOpenResult,
}: ResultsListProps) {
  const itemRefs = useRef<Array<HTMLDivElement | null>>([]);

  useEffect(() => {
    if (selectedIndex >= 0) {
      itemRefs.current[selectedIndex]?.scrollIntoView({ block: "nearest" });
    }
  }, [selectedIndex]);

  const headerText = loading
    ? "Searching..."
    : error
      ? errorStatus === 400
        ? "Invalid query"
        : "Search error"
      : !hasSearched
        ? "Enter a search query"
        : results.length === 0
          ? `No results for "${lastQuery}"`
          : `Found ${results.length} result${results.length === 1 ? "" : "s"} for "${lastQuery}"`;

  return (
    <main className="flex min-w-0 flex-1 flex-col overflow-hidden bg-background">
      <div className="flex items-center justify-between border-b border-border bg-surface/60 px-4 py-2.5 md:px-6">
        <p className="text-xs font-medium text-muted-foreground" aria-live="polite">
          {headerText}
        </p>
        {hasSearched && results.length > 0 && !loading ? (
          <p className="hidden text-[11px] text-muted-foreground sm:block">
            Use <kbd className="rounded border border-border bg-surface-muted px-1 font-mono">↑</kbd>{" "}
            <kbd className="rounded border border-border bg-surface-muted px-1 font-mono">↓</kbd> and{" "}
            <kbd className="rounded border border-border bg-surface-muted px-1 font-mono">Enter</kbd>{" "}
            to preview
          </p>
        ) : null}
      </div>

      <div className="flex-1 overflow-y-auto p-4 md:p-6">
        {loading ? (
          <div className="mx-auto max-w-4xl space-y-3" role="status" aria-label="Loading search results">
            {Array.from({ length: 4 }).map((_, i) => (
              <div
                key={i}
                className="space-y-3 rounded-xl border border-border bg-surface p-4"
              >
                <div className="flex items-center justify-between gap-4">
                  <Skeleton className="h-4 w-48" />
                  <Skeleton className="h-5 w-20" />
                </div>
                <Skeleton className="h-3 w-72" />
                <Skeleton className="h-14 w-full" />
              </div>
            ))}
          </div>
        ) : error ? (
          <div className="mx-auto max-w-2xl py-6">
            <Alert variant="destructive">
              <AlertCircle className="h-4 w-4" aria-hidden="true" />
              <AlertTitle>
                {errorStatus === 400 ? "Query could not be parsed" : "Search failed"}
              </AlertTitle>
              <AlertDescription>{error}</AlertDescription>
            </Alert>
          </div>
        ) : !hasSearched ? (
          <EmptyState
            size="lg"
            icon={<FolderSearch className="h-6 w-6" aria-hidden="true" />}
            title="Search your indexed files"
            description="Type a keyword, filename, or quoted phrase. Press Cmd/Ctrl+K anytime to jump to the search bar."
          />
        ) : results.length === 0 ? (
          <EmptyState
            size="lg"
            icon={<SearchX className="h-6 w-6" aria-hidden="true" />}
            title="No matching files"
            description="Try fewer terms, remove quotes, or adjust your extension and path filters."
          />
        ) : (
          <div className="mx-auto max-w-4xl space-y-3" role="listbox" aria-label="Search results">
            {results.map((result, idx) => (
              <div
                key={result.path}
                ref={(el) => {
                  itemRefs.current[idx] = el;
                }}
              >
                <ResultCard
                  result={result}
                  selected={idx === selectedIndex}
                  onSelect={() => onSelectIndex(idx)}
                  onOpen={() => onOpenResult(result)}
                />
              </div>
            ))}
          </div>
        )}
      </div>
    </main>
  );
}
