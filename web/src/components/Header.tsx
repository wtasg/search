import type { RefObject } from "react";
import {
  FileText,
  FolderOpen,
  Moon,
  PanelLeft,
  Search,
  Sun,
  TextSearch,
  X,
} from "lucide-react";
import { Button, Input } from "@wtasnorg/ui";
import { useTheme } from "@wtasnorg/ui/theming";
import type { SearchOptions } from "../types/api";

export interface HeaderProps {
  searchInputRef: RefObject<HTMLInputElement | null>;
  query: string;
  options: SearchOptions;
  sidebarOpen: boolean;
  onQueryChange: (query: string) => void;
  onSubmitSearch: () => void;
  onClearSearch: () => void;
  onToggleOption: (key: "caseSensitive" | "searchFilename" | "searchContent" | "searchPath") => void;
  onToggleSidebar: () => void;
}

export function Header({
  searchInputRef,
  query,
  options,
  sidebarOpen,
  onQueryChange,
  onSubmitSearch,
  onClearSearch,
  onToggleOption,
  onToggleSidebar,
}: HeaderProps) {
  const { resolvedTheme, toggleTheme } = useTheme();

  return (
    <header className="sticky top-0 z-30 border-b border-border bg-surface/95 backdrop-blur supports-[backdrop-filter]:bg-surface/85">
      <div className="flex flex-wrap items-center gap-3 px-4 py-3 md:flex-nowrap md:px-5">
        <div className="flex items-center gap-2 shrink-0">
          <Button
            type="button"
            variant="ghost"
            size="icon"
            onClick={onToggleSidebar}
            aria-label={sidebarOpen ? "Collapse sidebar" : "Expand sidebar"}
            aria-expanded={sidebarOpen}
            title={sidebarOpen ? "Collapse sidebar" : "Expand sidebar"}
          >
            <PanelLeft className="h-4 w-4" aria-hidden="true" />
          </Button>
          <div className="flex items-center gap-2">
            <span className="flex h-8 w-8 items-center justify-center rounded-lg bg-primary-600 text-white shadow-subtle">
              <Search className="h-4 w-4" aria-hidden="true" />
            </span>
            <span className="text-base font-semibold tracking-tight text-foreground">Search</span>
          </div>
        </div>

        <form
          className="order-3 flex w-full flex-1 items-center gap-2 md:order-2 md:max-w-2xl"
          role="search"
          onSubmit={(e) => {
            e.preventDefault();
            onSubmitSearch();
          }}
        >
          <div className="relative flex-1">
            <Search
              className="pointer-events-none absolute start-3 top-1/2 h-4 w-4 -translate-y-1/2 text-muted-foreground"
              aria-hidden="true"
            />
            <Input
              ref={searchInputRef}
              type="search"
              value={query}
              onChange={(e) => onQueryChange(e.target.value)}
              placeholder="Search indexed files, paths, or content..."
              aria-label="Search indexed files"
              autoFocus
              className="ps-9 pe-20"
            />
            <div className="absolute end-2 top-1/2 flex -translate-y-1/2 items-center gap-1">
              {query ? (
                <button
                  type="button"
                  onClick={onClearSearch}
                  aria-label="Clear search"
                  className="inline-flex h-6 w-6 items-center justify-center rounded text-muted-foreground transition-colors hover:bg-surface-muted hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary-500"
                >
                  <X className="h-3.5 w-3.5" aria-hidden="true" />
                </button>
              ) : (
                <kbd className="hidden rounded border border-border bg-surface-muted px-1.5 py-0.5 font-mono text-[11px] text-muted-foreground sm:inline-block">
                  ⌘K
                </kbd>
              )}
            </div>
          </div>
          <Button type="submit" className="shrink-0">
            Search
          </Button>
        </form>

        <div className="order-2 ms-auto flex items-center gap-1 md:order-3">
          <div
            className="hidden items-center gap-1 rounded-lg border border-border bg-surface-muted/60 p-1 sm:flex"
            role="group"
            aria-label="Search scope options"
          >
            <ToggleChip
              active={options.searchFilename}
              onClick={() => onToggleOption("searchFilename")}
              label="Search filenames"
              title="Search filenames"
            >
              <FileText className="h-3.5 w-3.5" aria-hidden="true" />
              <span className="hidden lg:inline">Name</span>
            </ToggleChip>
            <ToggleChip
              active={options.searchContent}
              onClick={() => onToggleOption("searchContent")}
              label="Search file content"
              title="Search file content"
            >
              <TextSearch className="h-3.5 w-3.5" aria-hidden="true" />
              <span className="hidden lg:inline">Content</span>
            </ToggleChip>
            <ToggleChip
              active={options.searchPath}
              onClick={() => onToggleOption("searchPath")}
              label="Search file paths"
              title="Search file paths"
            >
              <FolderOpen className="h-3.5 w-3.5" aria-hidden="true" />
              <span className="hidden lg:inline">Path</span>
            </ToggleChip>
            <ToggleChip
              active={options.caseSensitive}
              onClick={() => onToggleOption("caseSensitive")}
              label="Match case"
              title="Match case"
            >
              <span className="font-mono text-xs font-semibold">Aa</span>
            </ToggleChip>
          </div>

          <Button
            type="button"
            variant="ghost"
            size="icon"
            onClick={toggleTheme}
            aria-label={`Switch to ${resolvedTheme === "dark" ? "light" : "dark"} mode`}
            title={`Switch to ${resolvedTheme === "dark" ? "light" : "dark"} mode`}
          >
            {resolvedTheme === "dark" ? (
              <Sun className="h-4 w-4" aria-hidden="true" />
            ) : (
              <Moon className="h-4 w-4" aria-hidden="true" />
            )}
          </Button>
        </div>
      </div>
    </header>
  );
}

interface ToggleChipProps {
  active: boolean;
  label: string;
  title: string;
  onClick: () => void;
  children: React.ReactNode;
}

function ToggleChip({ active, label, title, onClick, children }: ToggleChipProps) {
  return (
    <button
      type="button"
      onClick={onClick}
      aria-pressed={active}
      aria-label={label}
      title={title}
      className={
        active
          ? "inline-flex h-7 items-center gap-1.5 rounded-md bg-primary-600 px-2 text-xs font-medium text-white shadow-subtle transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary-500"
          : "inline-flex h-7 items-center gap-1.5 rounded-md px-2 text-xs font-medium text-muted-foreground transition-colors hover:bg-surface hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary-500"
      }
    >
      {children}
    </button>
  );
}
