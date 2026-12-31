import { FileCode2 } from "lucide-react";
import { Badge } from "@wtasnorg/ui";
import { formatBytes, parseSnippetSegments } from "../lib/format";
import type { SearchResult } from "../types/api";

export interface ResultCardProps {
  result: SearchResult;
  selected: boolean;
  onSelect: () => void;
  onOpen: () => void;
}

export function ResultCard({ result, selected, onSelect, onOpen }: ResultCardProps) {
  const segments = parseSnippetSegments(result.snippet);

  return (
    <article
      className={
        selected
          ? "group rounded-xl border border-primary-500 bg-surface p-4 shadow-subtle ring-2 ring-primary-500/20 transition-all"
          : "group rounded-xl border border-border bg-surface p-4 transition-all hover:border-primary-400/70 hover:shadow-subtle"
      }
      aria-selected={selected}
    >
      <button
        type="button"
        onClick={onOpen}
        onMouseEnter={onSelect}
        className="w-full space-y-2.5 text-start focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary-500 rounded-lg"
      >
        <div className="flex flex-wrap items-start justify-between gap-2">
          <div className="min-w-0 flex-1 space-y-0.5">
            <div className="flex items-center gap-2">
              <FileCode2
                className="h-4 w-4 shrink-0 text-primary-600"
                aria-hidden="true"
              />
              <span className="truncate text-sm font-semibold text-foreground group-hover:text-primary-600">
                {result.name}
              </span>
            </div>
            <p className="break-all font-mono text-xs text-muted-foreground">
              {result.path}
            </p>
          </div>
          <div className="flex shrink-0 items-center gap-1.5">
            <Badge variant="outline" className="font-mono text-[11px]">
              {result.extension || "no ext"}
            </Badge>
            <Badge variant="secondary" className="text-[11px] tabular-nums">
              {formatBytes(result.size)}
            </Badge>
          </div>
        </div>

        {segments.length > 0 ? (
          <pre className="overflow-x-auto whitespace-pre-wrap break-words rounded-lg border border-border bg-surface-muted/60 px-3 py-2 font-mono text-xs leading-relaxed text-foreground/90">
            {segments.map((seg, idx) =>
              seg.highlighted ? (
                <mark key={idx} className="search-highlight">
                  {seg.text}
                </mark>
              ) : (
                <span key={idx}>{seg.text}</span>
              ),
            )}
          </pre>
        ) : null}
      </button>
    </article>
  );
}
