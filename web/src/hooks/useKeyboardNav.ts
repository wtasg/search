import { useEffect, type RefObject } from "react";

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
 * - Cmd/Ctrl+K focuses the search input
 * - ArrowDown / ArrowUp move through search results
 * - Enter opens preview for the highlighted result (when not typing in another control)
 */
export function useKeyboardNav({
  searchInputRef,
  resultCount,
  selectedIndex,
  previewOpen,
  onSelectIndex,
  onOpenSelected,
}: UseKeyboardNavOptions): void {
  useEffect(() => {
    const handleKeyDown = (event: KeyboardEvent) => {
      if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === "k") {
        event.preventDefault();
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
        const next = selectedIndex < 0 ? 0 : Math.min(selectedIndex + 1, resultCount - 1);
        onSelectIndex(next);
      } else if (event.key === "ArrowUp" && (!isTextInput || isSearchInput)) {
        event.preventDefault();
        const prev = selectedIndex <= 0 ? 0 : selectedIndex - 1;
        onSelectIndex(prev);
      } else if (event.key === "Enter" && !isTextInput && selectedIndex >= 0) {
        event.preventDefault();
        onOpenSelected();
      }
    };

    window.addEventListener("keydown", handleKeyDown);
    return () => window.removeEventListener("keydown", handleKeyDown);
  }, [searchInputRef, resultCount, selectedIndex, previewOpen, onSelectIndex, onOpenSelected]);
}
