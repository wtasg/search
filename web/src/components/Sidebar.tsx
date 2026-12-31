import { useEffect, useState } from "react";
import { Database, FolderSync, HardDrive, RefreshCw } from "lucide-react";
import {
  Alert,
  AlertDescription,
  Badge,
  Button,
  Divider,
  Input,
  Label,
  Progress,
} from "@wtasnorg/ui";
import { formatTimestamp, getIndexStaleness } from "../lib/format";
import type { IndexStatus, SearchOptions, StatusResponse } from "../types/api";

export interface SidebarProps {
  open: boolean;
  options: SearchOptions;
  status: StatusResponse | null;
  statusError: string | null;
  indexStatus: IndexStatus | null;
  indexError: string | null;
  starting: boolean;
  onOptionsChange: (patch: Partial<SearchOptions>) => void;
  onStartIndex: (path: string) => Promise<void>;
  onSelectExtension: (ext: string) => void;
}

export function Sidebar({
  open,
  options,
  status,
  statusError,
  indexStatus,
  indexError,
  starting,
  onOptionsChange,
  onStartIndex,
  onSelectExtension,
}: SidebarProps) {
  const [indexPath, setIndexPath] = useState("");

  useEffect(() => {
    if (indexStatus?.indexPath && !indexPath) {
      setIndexPath(indexStatus.indexPath);
    }
  }, [indexStatus?.indexPath, indexPath]);

  if (!open) return null;

  const isIndexing = Boolean(indexStatus?.indexing);
  const progressValue =
    isIndexing && indexStatus && indexStatus.total > 0
      ? Math.round((indexStatus.current / indexStatus.total) * 100)
      : null;

  const extensionEntries = status?.extensions
    ? Object.entries(status.extensions)
        .sort((a, b) => b[1] - a[1])
        .slice(0, 10)
    : [];

  const staleness = status ? getIndexStaleness(status.indexedAt) : null;
  const stalenessVariant =
    staleness?.level === "fresh"
      ? "secondary"
      : staleness?.level === "stale"
        ? "destructive"
        : "outline";

  return (
    <aside
      aria-label="Filters and index status"
      className="flex w-full shrink-0 flex-col gap-5 border-b border-border bg-surface p-4 md:w-72 md:overflow-y-auto md:border-b-0 md:border-e"
    >
      {/* Filters */}
      <section aria-labelledby="filters-heading" className="space-y-3">
        <h2
          id="filters-heading"
          className="text-xs font-semibold uppercase tracking-wider text-muted-foreground"
        >
          Filters
        </h2>
        <div className="space-y-1.5">
          <Label htmlFor="ext-filter">Extension</Label>
          <Input
            id="ext-filter"
            type="text"
            value={options.ext}
            onChange={(e) => onOptionsChange({ ext: e.target.value })}
            placeholder=".go, .ts, .md"
          />
        </div>
        <div className="space-y-1.5">
          <Label htmlFor="path-filter">Path prefix</Label>
          <Input
            id="path-filter"
            type="text"
            value={options.pathPrefix}
            onChange={(e) => onOptionsChange({ pathPrefix: e.target.value })}
            placeholder="/home/user/project"
          />
        </div>
        <div className="space-y-1.5">
          <Label htmlFor="limit-filter">Result limit</Label>
          <Input
            id="limit-filter"
            type="number"
            min={1}
            max={100}
            value={options.limit}
            onChange={(e) => {
              const parsed = Number.parseInt(e.target.value, 10);
              onOptionsChange({
                limit: Number.isNaN(parsed) ? 20 : Math.min(Math.max(parsed, 1), 100),
              });
            }}
          />
        </div>
      </section>

      <Divider />

      {/* Indexing */}
      <section aria-labelledby="index-heading" className="space-y-3">
        <h2
          id="index-heading"
          className="text-xs font-semibold uppercase tracking-wider text-muted-foreground"
        >
          Index
        </h2>
        <form
          className="space-y-2.5"
          onSubmit={(e) => {
            e.preventDefault();
            void onStartIndex(indexPath);
          }}
        >
          <div className="space-y-1.5">
            <Label htmlFor="index-path">Directory to index</Label>
            <Input
              id="index-path"
              type="text"
              value={indexPath}
              onChange={(e) => setIndexPath(e.target.value)}
              placeholder="/path/to/directory"
              disabled={isIndexing || starting}
            />
          </div>
          <Button
            type="submit"
            className="w-full"
            disabled={isIndexing || starting}
          >
            <RefreshCw
              className={`h-4 w-4 ${isIndexing || starting ? "animate-spin" : ""}`}
              aria-hidden="true"
            />
            {isIndexing ? "Indexing..." : starting ? "Starting..." : "Index directory"}
          </Button>
        </form>

        {indexError ? (
          <Alert variant="destructive">
            <AlertDescription>{indexError}</AlertDescription>
          </Alert>
        ) : null}

        {isIndexing && indexStatus ? (
          <div className="space-y-1.5 rounded-lg border border-border bg-surface-muted/50 p-3">
            <div className="flex items-center justify-between text-xs text-muted-foreground">
              <span className="inline-flex items-center gap-1.5 font-medium text-foreground">
                <FolderSync className="h-3.5 w-3.5 text-primary-600" aria-hidden="true" />
                Scanning
              </span>
              <span className="tabular-nums">
                {indexStatus.current.toLocaleString()} /{" "}
                {indexStatus.total > 0 ? indexStatus.total.toLocaleString() : "..."}
              </span>
            </div>
            <Progress value={progressValue} aria-label="Indexing progress" />
            {indexStatus.currentFile ? (
              <p
                className="truncate font-mono text-[11px] text-muted-foreground"
                title={indexStatus.currentFile}
              >
                {indexStatus.currentFile}
              </p>
            ) : null}
          </div>
        ) : null}
      </section>

      <Divider />

      {/* Status */}
      <section aria-labelledby="status-heading" className="space-y-3">
        <h2
          id="status-heading"
          className="text-xs font-semibold uppercase tracking-wider text-muted-foreground"
        >
          Status
        </h2>

        {statusError ? (
          <Alert variant="destructive">
            <AlertDescription>{statusError}</AlertDescription>
          </Alert>
        ) : (
          <dl className="space-y-2 text-sm">
            <StatusRow
              label="Files"
              value={status ? status.totalFiles.toLocaleString() : "—"}
            />
            <StatusRow
              label="Files size"
              value={status?.totalSizeHuman || "—"}
            />
            <StatusRow
              label="Index size"
              value={status?.indexSizeHuman || "—"}
            />
            <StatusRow
              label="Last indexed"
              value={status ? formatTimestamp(status.indexedAt) : "—"}
            />
            {staleness ? (
              <div className="flex items-center justify-between gap-3">
                <dt className="text-muted-foreground">Freshness</dt>
                <dd>
                  <Badge variant={stalenessVariant} className="text-[11px]">
                    {staleness.label}
                  </Badge>
                </dd>
              </div>
            ) : null}
          </dl>
        )}

        {status?.databasePath ? (
          <div className="space-y-1">
            <p className="inline-flex items-center gap-1.5 text-xs text-muted-foreground">
              <Database className="h-3.5 w-3.5" aria-hidden="true" />
              Database path
            </p>
            <p
              className="break-all rounded-md border border-border bg-surface-muted/60 px-2.5 py-1.5 font-mono text-[11px] text-muted-foreground"
              title={status.databasePath}
            >
              {status.databasePath}
            </p>
          </div>
        ) : null}

        {extensionEntries.length > 0 ? (
          <div className="space-y-2">
            <p className="inline-flex items-center gap-1.5 text-xs text-muted-foreground">
              <HardDrive className="h-3.5 w-3.5" aria-hidden="true" />
              Top extensions
            </p>
            <div className="flex flex-wrap gap-1.5">
              {extensionEntries.map(([ext, count]) => {
                const filterable = ext !== "(no extension)";
                const isActive = filterable && options.ext === ext;
                return (
                  <button
                    key={ext}
                    type="button"
                    disabled={!filterable}
                    onClick={() => onSelectExtension(isActive ? "" : ext)}
                    className="focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary-500 rounded-md disabled:cursor-default"
                    title={filterable ? `Filter by ${ext}` : undefined}
                  >
                    <Badge
                      variant={isActive ? "default" : "secondary"}
                      className="font-mono text-[11px] tabular-nums"
                    >
                      {ext} · {count.toLocaleString()}
                    </Badge>
                  </button>
                );
              })}
            </div>
          </div>
        ) : null}
      </section>
    </aside>
  );
}

function StatusRow({ label, value }: { label: string; value: string }) {
  return (
    <div className="flex items-center justify-between gap-3">
      <dt className="text-muted-foreground">{label}</dt>
      <dd className="text-end font-medium text-foreground tabular-nums">{value}</dd>
    </div>
  );
}
