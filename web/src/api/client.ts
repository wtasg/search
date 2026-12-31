import {
  ApiError,
  type IndexStatus,
  type SearchParams,
  type SearchResult,
  type SettingsResponse,
  type StatusResponse,
} from "../types/api";

/** Narrow interface decoupling UI hooks/components from transport details. */
export interface SearchApiClient {
  search(params: SearchParams): Promise<SearchResult[]>;
  getStatus(signal?: AbortSignal): Promise<StatusResponse>;
  getFilePreview(path: string, signal?: AbortSignal): Promise<string>;
  getIndexStatus(signal?: AbortSignal): Promise<IndexStatus>;
  startIndex(path: string): Promise<void>;
  getSettings(signal?: AbortSignal): Promise<SettingsResponse>;
}

async function readErrorMessage(response: Response): Promise<string> {
  try {
    const text = (await response.text()).trim();
    if (text) return text;
  } catch {
    // Fall back to HTTP status text.
  }
  return response.statusText || `HTTP ${response.status}`;
}

export class HttpSearchApiClient implements SearchApiClient {
  private readonly baseUrl: string;

  constructor(baseUrl = "") {
    this.baseUrl = baseUrl.replace(/\/+$/, "");
  }

  async search({ query, options, signal }: SearchParams): Promise<SearchResult[]> {
    const params = new URLSearchParams({
      q: query,
      limit: String(options.limit || 20),
      caseSensitive: String(options.caseSensitive),
      searchFilename: String(options.searchFilename),
      searchContent: String(options.searchContent),
      searchPath: String(options.searchPath),
    });

    if (options.ext.trim()) params.set("ext", options.ext.trim());
    if (options.pathPrefix.trim()) params.set("path", options.pathPrefix.trim());

    const response = await fetch(`${this.baseUrl}/api/search?${params.toString()}`, { signal });
    if (!response.ok) {
      throw new ApiError(response.status, await readErrorMessage(response));
    }
    return response.json() as Promise<SearchResult[]>;
  }

  async getStatus(signal?: AbortSignal): Promise<StatusResponse> {
    const response = await fetch(`${this.baseUrl}/api/status`, { signal });
    if (!response.ok) {
      throw new ApiError(response.status, await readErrorMessage(response));
    }
    return response.json() as Promise<StatusResponse>;
  }

  async getFilePreview(path: string, signal?: AbortSignal): Promise<string> {
    const response = await fetch(
      `${this.baseUrl}/api/file?path=${encodeURIComponent(path)}`,
      { signal },
    );
    if (!response.ok) {
      throw new ApiError(response.status, await readErrorMessage(response));
    }
    return response.text();
  }

  async getIndexStatus(signal?: AbortSignal): Promise<IndexStatus> {
    const response = await fetch(`${this.baseUrl}/api/index`, { signal });
    if (!response.ok) {
      throw new ApiError(response.status, await readErrorMessage(response));
    }
    return response.json() as Promise<IndexStatus>;
  }

  async startIndex(path: string): Promise<void> {
    const response = await fetch(`${this.baseUrl}/api/index`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ path }),
    });
    if (!response.ok) {
      throw new ApiError(response.status, await readErrorMessage(response));
    }
  }

  async getSettings(signal?: AbortSignal): Promise<SettingsResponse> {
    const response = await fetch(`${this.baseUrl}/api/settings`, { signal });
    if (!response.ok) {
      throw new ApiError(response.status, await readErrorMessage(response));
    }
    return response.json() as Promise<SettingsResponse>;
  }
}
