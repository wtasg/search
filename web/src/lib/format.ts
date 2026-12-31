export function formatBytes(bytes: number): string {
  if (!Number.isFinite(bytes) || bytes <= 0) return "0 B";
  const units = ["B", "KB", "MB", "GB", "TB"];
  const exponent = Math.min(Math.floor(Math.log(bytes) / Math.log(1024)), units.length - 1);
  const value = bytes / 1024 ** exponent;
  return `${exponent === 0 ? value : value.toFixed(1)} ${units[exponent]}`;
}

export function formatTimestamp(iso: string): string {
  if (!iso) return "Never";
  const date = new Date(iso);
  if (Number.isNaN(date.getTime())) return "Unknown";
  return date.toLocaleString(undefined, {
    dateStyle: "medium",
    timeStyle: "short",
  });
}

export function errorMessage(err: unknown, fallback: string): string {
  return err instanceof Error && err.message ? err.message : fallback;
}

export interface IndexStaleness {
  level: "fresh" | "aging" | "stale" | "unknown";
  label: string;
}

const HOUR_MS = 60 * 60 * 1000;
const DAY_MS = 24 * HOUR_MS;

/** Derives a lightweight staleness indicator from the last-indexed ISO timestamp. */
export function getIndexStaleness(indexedAt: string, nowMs = Date.now()): IndexStaleness {
  if (!indexedAt) {
    return { level: "unknown", label: "Not indexed" };
  }
  const time = new Date(indexedAt).getTime();
  if (Number.isNaN(time)) {
    return { level: "unknown", label: "Unknown" };
  }
  const ageMs = Math.max(0, nowMs - time);
  if (ageMs < DAY_MS) {
    return { level: "fresh", label: "Fresh" };
  }
  if (ageMs < 7 * DAY_MS) {
    const days = Math.floor(ageMs / DAY_MS);
    return { level: "aging", label: `${days}d old` };
  }
  const days = Math.floor(ageMs / DAY_MS);
  return { level: "stale", label: `Stale (${days}d)` };
}

export interface SnippetSegment {
  text: string;
  highlighted: boolean;
}

/**
 * Safely splits backend `<mark>...</mark>` snippet strings into typed segments
 * so React renders plain text nodes and `<mark>` elements with zero XSS risk.
 */
export function parseSnippetSegments(snippet: string): SnippetSegment[] {
  if (!snippet) return [];
  const segments: SnippetSegment[] = [];
  const regex = /<mark>([\s\S]*?)<\/mark>/g;
  let lastIndex = 0;
  let match: RegExpExecArray | null;

  while ((match = regex.exec(snippet)) !== null) {
    if (match.index > lastIndex) {
      segments.push({ text: snippet.slice(lastIndex, match.index), highlighted: false });
    }
    segments.push({ text: match[1], highlighted: true });
    lastIndex = regex.lastIndex;
  }

  if (lastIndex < snippet.length) {
    segments.push({ text: snippet.slice(lastIndex), highlighted: false });
  }

  return segments;
}

function escapeRegExp(value: string): string {
  return value.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
}

/** Extracts searchable literal terms from a user query string. */
export function extractHighlightTerms(query: string): string[] {
  const trimmed = query.trim();
  if (!trimmed) return [];
  const terms: string[] = [];
  const seen = new Set<string>();
  const regex = /"([^"]+)"|(\S+)/g;
  let match: RegExpExecArray | null;

  while ((match = regex.exec(trimmed)) !== null) {
    const term = (match[1] ?? match[2] ?? "").trim();
    const key = term.toLowerCase();
    if (term.length > 0 && !seen.has(key)) {
      seen.add(key);
      terms.push(term);
    }
  }

  // Prefer longer terms first so overlapping substrings highlight cleanly.
  return terms.sort((a, b) => b.length - a.length);
}

/** Safely splits a plain text line into highlighted and plain segments for query terms. */
export function highlightLineSegments(
  line: string,
  terms: string[],
  caseSensitive = false,
): SnippetSegment[] {
  if (!line || terms.length === 0) {
    return line ? [{ text: line, highlighted: false }] : [];
  }
  const flags = caseSensitive ? "g" : "gi";
  const pattern = new RegExp(`(${terms.map(escapeRegExp).join("|")})`, flags);
  const segments: SnippetSegment[] = [];
  let lastIndex = 0;
  let match: RegExpExecArray | null;

  while ((match = pattern.exec(line)) !== null) {
    if (match[0].length === 0) {
      pattern.lastIndex += 1;
      continue;
    }
    if (match.index > lastIndex) {
      segments.push({ text: line.slice(lastIndex, match.index), highlighted: false });
    }
    segments.push({ text: match[0], highlighted: true });
    lastIndex = pattern.lastIndex;
  }

  if (lastIndex < line.length) {
    segments.push({ text: line.slice(lastIndex), highlighted: false });
  }
  return segments;
}
