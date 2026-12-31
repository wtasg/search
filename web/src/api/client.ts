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

  private async request(path: string, init?: RequestInit): Promise<Response> {
    const response = await fetch(`${this.baseUrl}${path}`, init);
    if (!response.ok) {
      throw new ApiError(response.status, await readErrorMessage(response));
    }
    return response;
  }

  private async requestJson<T>(path: string, init?: RequestInit): Promise<T> {
    const response = await this.request(path, init);
    return response.json() as Promise<T>;
  }

  search({ query, options, signal }: SearchParams): Promise<SearchResult[]> {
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

    return this.requestJson<SearchResult[]>(`/api/search?${params.toString()}`, { signal });
  }

  getStatus(signal?: AbortSignal): Promise<StatusResponse> {
    return this.requestJson<StatusResponse>("/api/status", { signal });
  }

  async getFilePreview(path: string, signal?: AbortSignal): Promise<string> {
    const response = await this.request(`/api/file?path=${encodeURIComponent(path)}`, { signal });
    return response.text();
  }

  getIndexStatus(signal?: AbortSignal): Promise<IndexStatus> {
    return this.requestJson<IndexStatus>("/api/index", { signal });
  }

  async startIndex(path: string): Promise<void> {
    await this.request("/api/index", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ path }),
    });
  }

  getSettings(signal?: AbortSignal): Promise<SettingsResponse> {
    return this.requestJson<SettingsResponse>("/api/settings", { signal });
  }
}
