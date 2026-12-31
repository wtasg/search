import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { ThemeProvider, type Theme } from "@wtasnorg/ui/theming";
import { HttpSearchApiClient, type SearchApiClient } from "./api";
import { FilePreviewModal } from "./components/FilePreviewModal";
import { Header } from "./components/Header";
import { ResultsList } from "./components/ResultsList";
import { Sidebar } from "./components/Sidebar";
import { useIndexStatus } from "./hooks/useIndexStatus";
import { useKeyboardNav } from "./hooks/useKeyboardNav";
import { useSearch } from "./hooks/useSearch";
import type { SearchOptions, SearchResult, SearchScopeKey } from "./types/api";

const THEME_STORAGE_KEY = "search.ui.theme";

const DEFAULT_OPTIONS: SearchOptions = {
  caseSensitive: false,
  searchFilename: true,
  searchContent: true,
  searchPath: true,
  ext: "",
  pathPrefix: "",
  limit: 20,
};

function readInitialTheme(): Theme {
  try {
    const saved = window.localStorage.getItem(THEME_STORAGE_KEY);
    if (saved === "light" || saved === "dark" || saved === "system") return saved;
  } catch {
    // Ignore storage errors in restricted environments.
  }
  return "system";
}

export interface AppProps {
  client?: SearchApiClient;
}

export function App({ client }: AppProps) {
  const apiClient = useMemo(() => client ?? new HttpSearchApiClient(), [client]);
  const [theme, setTheme] = useState<Theme>(readInitialTheme);
  const [query, setQuery] = useState("");
  const [options, setOptions] = useState<SearchOptions>(DEFAULT_OPTIONS);
  const [sidebarOpen, setSidebarOpen] = useState(true);
  const [selectedIndex, setSelectedIndex] = useState(-1);
  const [previewFile, setPreviewFile] = useState<SearchResult | null>(null);
  const searchInputRef = useRef<HTMLInputElement | null>(null);

  const search = useSearch(apiClient, query, options);
  const indexState = useIndexStatus(apiClient);

  useEffect(() => {
    try {
      window.localStorage.setItem(THEME_STORAGE_KEY, theme);
    } catch {
      // Ignore storage errors.
    }
  }, [theme]);

  // Reset keyboard selection when result list changes.
  useEffect(() => {
    setSelectedIndex(search.results.length > 0 ? 0 : -1);
  }, [search.results]);

  const handleToggleOption = useCallback((key: SearchScopeKey) => {
    setOptions((prev) => ({ ...prev, [key]: !prev[key] }));
  }, []);

  const handleOptionsChange = useCallback((patch: Partial<SearchOptions>) => {
    setOptions((prev) => ({ ...prev, ...patch }));
  }, []);

  const handleClearSearch = useCallback(() => {
    setQuery("");
    search.clear();
    searchInputRef.current?.focus();
  }, [search]);

  useKeyboardNav({
    searchInputRef,
    resultCount: search.results.length,
    selectedIndex,
    previewOpen: Boolean(previewFile),
    onSelectIndex: setSelectedIndex,
    onOpenSelected: () => {
      const target = search.results[selectedIndex];
      if (target) setPreviewFile(target);
    },
  });

  return (
    <ThemeProvider
      theme={theme}
      onThemeChange={setTheme}
      className="flex h-full min-h-screen flex-col"
    >
      <Header
        searchInputRef={searchInputRef}
        query={query}
        options={options}
        sidebarOpen={sidebarOpen}
        onQueryChange={setQuery}
        onSubmitSearch={() => search.executeSearch(query, options)}
        onClearSearch={handleClearSearch}
        onToggleOption={handleToggleOption}
        onToggleSidebar={() => setSidebarOpen((open) => !open)}
      />

      <div className="flex min-h-0 flex-1 flex-col md:flex-row">
        <Sidebar
          open={sidebarOpen}
          options={options}
          status={indexState.status}
          statusError={indexState.statusError}
          indexStatus={indexState.indexStatus}
          indexError={indexState.indexError}
          starting={indexState.starting}
          onOptionsChange={handleOptionsChange}
          onStartIndex={indexState.startIndexing}
          onSelectExtension={(ext) => handleOptionsChange({ ext })}
        />

        <ResultsList
          results={search.results}
          loading={search.loading}
          error={search.error}
          errorStatus={search.errorStatus}
          hasSearched={search.hasSearched}
          lastQuery={search.lastQuery}
          selectedIndex={selectedIndex}
          onSelectIndex={setSelectedIndex}
          onOpenResult={setPreviewFile}
        />
      </div>

      <FilePreviewModal
        client={apiClient}
        file={previewFile}
        query={search.lastQuery || query}
        caseSensitive={options.caseSensitive}
        onClose={() => setPreviewFile(null)}
      />
    </ThemeProvider>
  );
}
