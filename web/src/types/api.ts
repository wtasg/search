/** Typed API contracts matching the Go backend (`internal/api/api.go`). */

export interface SearchResult {
  path: string;
  name: string;
  extension: string;
  size: number;
  snippet: string;
  rank: number;
}

export interface StatusResponse {
  totalFiles: number;
  totalSize: number;
  totalSizeHuman: string;
  indexSize: number;
  indexSizeHuman: string;
  indexedAt: string;
  extensions: Record<string, number>;
  databasePath: string;
}

export interface IndexStatus {
  indexing: boolean;
  indexPath: string;
  current: number;
  total: number;
  currentFile: string;
  /** Last indexing run failure, cleared when a new run starts (issue #42). */
  lastError?: string;
}

export interface SettingsResponse {
  databasePath: string;
}

export type SearchScopeKey = "caseSensitive" | "searchFilename" | "searchContent" | "searchPath";

export interface SearchOptions {
  caseSensitive: boolean;
  searchFilename: boolean;
  searchContent: boolean;
  searchPath: boolean;
  ext: string;
  pathPrefix: string;
  limit: number;
}

export interface SearchParams {
  query: string;
  options: SearchOptions;
  signal?: AbortSignal;
}

export class ApiError extends Error {
  readonly status: number;

  constructor(status: number, message: string) {
    super(message);
    this.name = "ApiError";
    this.status = status;
  }
}
