import { useEffect, useRef, type RefObject } from "react";

export interface UseKeyboardNavOptions {
  searchInputRef: RefObject<HTMLInputElement | null>;
  resultCount: number;
  selectedIndex: number;
  previewOpen: boolean;
  onSelectIndex: (index: number) => void;
  onOpenSelected: () => void;
}

/**
 * Keyboard-first navigation:
 * - Cmd/Ctrl+K focuses and selects the search input
 * - ArrowDown / ArrowUp traverse search results (including from the search input)
 * - Enter opens preview for the highlighted result once the user has navigated
 *   with Arrow keys (or when focus is outside text inputs); otherwise submits search
 */
export function useKeyboardNav({
  searchInputRef,
  resultCount,
  selectedIndex,
  previewOpen,
  onSelectIndex,
  onOpenSelected,
}: UseKeyboardNavOptions): void {
  const arrowNavActiveRef = useRef(false);

  // Reset arrow-navigation flag when results list changes or empties.
  useEffect(() => {
    arrowNavActiveRef.current = false;
  }, [resultCount]);

  useEffect(() => {
    const handleKeyDown = (event: KeyboardEvent) => {
      if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === "k") {
        event.preventDefault();
        arrowNavActiveRef.current = false;
        searchInputRef.current?.focus();
        searchInputRef.current?.select();
        return;
      }

      if (previewOpen || resultCount === 0) return;

      const target = event.target as HTMLElement | null;
      const isTextInput =
        target?.tagName === "INPUT" ||
        target?.tagName === "TEXTAREA" ||
        target?.isContentEditable;
      const isSearchInput = target === searchInputRef.current;

      if (event.key === "ArrowDown" && (!isTextInput || isSearchInput)) {
        event.preventDefault();
        arrowNavActiveRef.current = true;
        const next = selectedIndex < 0 ? 0 : Math.min(selectedIndex + 1, resultCount - 1);
        onSelectIndex(next);
      } else if (event.key === "ArrowUp" && (!isTextInput || isSearchInput)) {
        event.preventDefault();
        arrowNavActiveRef.current = true;
        const prev = selectedIndex <= 0 ? 0 : selectedIndex - 1;
        onSelectIndex(prev);
      } else if (
        event.key === "Enter" &&
        selectedIndex >= 0 &&
        (!isTextInput || (isSearchInput && arrowNavActiveRef.current))
      ) {
        event.preventDefault();
        onOpenSelected();
      } else if (isSearchInput && event.key.length === 1) {
        // Resume normal submit-on-Enter while actively typing a new query.
        arrowNavActiveRef.current = false;
      }
    };

    window.addEventListener("keydown", handleKeyDown);
    return () => window.removeEventListener("keydown", handleKeyDown);
  }, [searchInputRef, resultCount, selectedIndex, previewOpen, onSelectIndex, onOpenSelected]);
}
