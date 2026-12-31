import { useEffect, useMemo, useState } from "react";
import { AlertCircle, Check, Copy } from "lucide-react";
import {
  Alert,
  AlertDescription,
  Button,
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
  Spinner,
} from "@wtasnorg/ui";
import type { SearchApiClient } from "../api";
import {
  errorMessage,
  extractHighlightTerms,
  formatBytes,
  highlightLineSegments,
} from "../lib/format";
import type { SearchResult } from "../types/api";

export interface FilePreviewModalProps {
  client: SearchApiClient;
  file: SearchResult | null;
  query: string;
  caseSensitive?: boolean;
  onClose: () => void;
}

export function FilePreviewModal({
  client,
  file,
  query,
  caseSensitive = false,
  onClose,
}: FilePreviewModalProps) {
  const [content, setContent] = useState<string>("");
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [copied, setCopied] = useState(false);

  useEffect(() => {
    if (!file) {
      setContent("");
      setError(null);
      setCopied(false);
      return;
    }

    const controller = new AbortController();
    setLoading(true);
    setError(null);
    setCopied(false);

    client
      .getFilePreview(file.path, controller.signal)
      .then((text) => {
        if (!controller.signal.aborted) setContent(text);
      })
      .catch((err) => {
        if (controller.signal.aborted) return;
        setError(errorMessage(err, "Failed to load file preview"));
      })
      .finally(() => {
        if (!controller.signal.aborted) setLoading(false);
      });

    return () => controller.abort();
  }, [client, file]);

  const handleCopyPath = async () => {
    if (!file) return;
    try {
      await navigator.clipboard.writeText(file.path);
      setCopied(true);
      window.setTimeout(() => setCopied(false), 1800);
    } catch {
      // Clipboard API may be unavailable in non-secure contexts.
    }
  };

  const lines = content ? content.split("\n") : [];
  const highlightTerms = useMemo(() => extractHighlightTerms(query), [query]);

  return (
    <Dialog open={Boolean(file)} onOpenChange={(open) => !open && onClose()}>
      <DialogContent className="flex max-h-[85vh] max-w-4xl flex-col gap-4 overflow-hidden">
        <DialogHeader className="pe-6">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <DialogTitle className="truncate">{file?.name ?? "File Preview"}</DialogTitle>
            {file ? (
              <Button
                type="button"
                variant="outline"
                size="sm"
                onClick={() => void handleCopyPath()}
              >
                {copied ? (
                  <>
                    <Check className="h-3.5 w-3.5" aria-hidden="true" />
                    Copied
                  </>
                ) : (
                  <>
                    <Copy className="h-3.5 w-3.5" aria-hidden="true" />
                    Copy path
                  </>
                )}
              </Button>
            ) : null}
          </div>
          {file ? (
            <DialogDescription className="break-all font-mono text-xs">
              {file.path} · {formatBytes(file.size)}
            </DialogDescription>
          ) : null}
        </DialogHeader>

        <div className="min-h-0 flex-1 overflow-auto rounded-lg border border-border bg-surface-muted/50">
          {loading ? (
            <div className="flex items-center justify-center gap-2 py-16 text-sm text-muted-foreground">
              <Spinner />
              Loading preview...
            </div>
          ) : error ? (
            <div className="p-4">
              <Alert variant="destructive">
                <AlertCircle className="h-4 w-4" aria-hidden="true" />
                <AlertDescription>{error}</AlertDescription>
              </Alert>
            </div>
          ) : (
            <pre className="p-4 font-mono text-xs leading-relaxed text-foreground">
              <code>
                {lines.map((line, i) => {
                  const segments = highlightLineSegments(line, highlightTerms, caseSensitive);
                  return (
                    <div key={i} className="grid grid-cols-[auto_1fr] gap-4">
                      <span className="select-none text-end text-muted-foreground tabular-nums">
                        {i + 1}
                      </span>
                      <span className="whitespace-pre-wrap break-words">
                        {segments.length > 0
                          ? segments.map((seg, idx) =>
                              seg.highlighted ? (
                                <mark key={idx} className="search-highlight">
                                  {seg.text}
                                </mark>
                              ) : (
                                <span key={idx}>{seg.text}</span>
                              ),
                            )
                          : " "}
                      </span>
                    </div>
                  );
                })}
              </code>
            </pre>
          )}
        </div>
      </DialogContent>
    </Dialog>
  );
}
