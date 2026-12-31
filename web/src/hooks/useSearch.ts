import { useCallback, useEffect, useRef, useState } from "react";
import type { SearchApiClient } from "../api";
import { ApiError, type SearchOptions, type SearchResult } from "../types/api";

const DEFAULT_DEBOUNCE_MS = 220;

export interface UseSearchState {
  results: SearchResult[];
  loading: boolean;
  error: string | null;
  errorStatus: number | null;
  hasSearched: boolean;
  lastQuery: string;
  executeSearch: (query: string, options: SearchOptions) => void;
  clear: () => void;
}

export function useSearch(
  client: SearchApiClient,
  query: string,
  options: SearchOptions,
  debounceMs = DEFAULT_DEBOUNCE_MS,
): UseSearchState {
  const [results, setResults] = useState<SearchResult[]>([]);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [errorStatus, setErrorStatus] = useState<number | null>(null);
  const [hasSearched, setHasSearched] = useState(false);
  const [lastQuery, setLastQuery] = useState("");
  const abortRef = useRef<AbortController | null>(null);

  const runSearch = useCallback(
    async (rawQuery: string, opts: SearchOptions) => {
      const trimmed = rawQuery.trim();
      abortRef.current?.abort();

      if (!trimmed) {
        setResults([]);
        setLoading(false);
        setError(null);
        setErrorStatus(null);
        setHasSearched(false);
        setLastQuery("");
        return;
      }

      const controller = new AbortController();
      abortRef.current = controller;
      setLoading(true);
      setError(null);
      setErrorStatus(null);

      try {
        const data = await client.search({
          query: trimmed,
          options: opts,
          signal: controller.signal,
        });
        if (controller.signal.aborted) return;
        setResults(data);
        setHasSearched(true);
        setLastQuery(trimmed);
      } catch (err) {
        if (controller.signal.aborted) return;
        if (err instanceof ApiError) {
          setError(err.message);
          setErrorStatus(err.status);
        } else if (err instanceof Error) {
          setError(err.message);
          setErrorStatus(null);
        } else {
          setError("Search request failed");
          setErrorStatus(null);
        }
        setResults([]);
        setHasSearched(true);
        setLastQuery(trimmed);
      } finally {
        if (!controller.signal.aborted) {
          setLoading(false);
        }
      }
    },
    [client],
  );

  // Debounced live search when query or options change.
  useEffect(() => {
    const timer = window.setTimeout(() => {
      void runSearch(query, options);
    }, debounceMs);
    return () => window.clearTimeout(timer);
  }, [
    query,
    options.ext,
    options.pathPrefix,
    options.limit,
    options.caseSensitive,
    options.searchFilename,
    options.searchContent,
    options.searchPath,
    debounceMs,
    runSearch,
  ]);

  // Cancel any in-flight request on unmount.
  useEffect(() => () => abortRef.current?.abort(), []);

  const clear = useCallback(() => {
    abortRef.current?.abort();
    setResults([]);
    setLoading(false);
    setError(null);
    setErrorStatus(null);
    setHasSearched(false);
    setLastQuery("");
  }, []);

  return {
    results,
    loading,
    error,
    errorStatus,
    hasSearched,
    lastQuery,
    executeSearch: (q, opts) => void runSearch(q, opts),
    clear,
  };
}
