# Search - Architecture

A comprehensive technical overview of the Search file indexer architecture.

> Contributor and agent architecture rules (modularity, interfaces, decoupling, feature flags) are documented in [AGENT.md](AGENT.md).

## System Overview

Search is a file indexing and full-text search application built in Go. It uses SQLite with FTS5 (Full-Text Search 5) for efficient text searching across indexed files.

```mermaid
graph TB
    subgraph "User Interfaces"
        CLI[CLI Commands]
        WEB[Web Interface]
        API[API Server]
    end
    
    subgraph "Application Layer"
        CMD[Command Handler<br/>cmd/root.go]
        WEBSRV[Web Server<br/>cmd/serve.go]
        APISRV[API Server<br/>cmd/api.go]
        HANDLER[REST Handlers<br/>internal/api]
    end
    
    subgraph "Core Services"
        IDX[Indexer<br/>internal/indexer]
        SCN[Scanner<br/>internal/scanner]
        SRC[Search Engine<br/>internal/search]
    end
    
    subgraph "Data Layer"
        DB[(SQLite + FTS5<br/>internal/db)]
    end
    
    CLI --> CMD
    WEB --> WEBSRV
    API --> APISRV
    WEBSRV --> HANDLER
    APISRV --> HANDLER
    CMD --> IDX
    CMD --> SRC
    HANDLER --> IDX
    HANDLER --> SRC
    IDX --> SCN
    IDX --> DB
    SRC --> DB
```

## Component Architecture

### CLI Layer (`cmd/`)

The command-line interface uses Cobra for command parsing and execution.

```mermaid
graph LR
    subgraph "Commands"
        ROOT[root.go<br/>Base command]
        INDEX[indexCmd<br/>Index files]
        QUERY[queryCmd<br/>Search files]
        STATUS[statusCmd<br/>Show stats]
        SERVE[serve.go<br/>Web server]
        APICMD[api.go<br/>API server]
        VER[versionCmd<br/>Version info]
    end
    
    ROOT --> INDEX
    ROOT --> QUERY
    ROOT --> STATUS
    ROOT --> SERVE
    ROOT --> APICMD
    ROOT --> VER
```

### Server Commands

| Command | File | Port | Purpose |
|---------|------|------|---------|
| `serve` | `cmd/serve.go` | 7979 | Web UI + full REST API |
| `api` | `cmd/api.go` | 7997 | Minimal `/q` endpoint only |

### Scanner Module (`internal/scanner`)

Responsible for file system traversal and file discovery.

```plantuml
@startuml
package "Scanner Module" {
    class ScanOptions {
        +ExcludePatterns: []string
        +MaxFileSize: int64
        +FollowSymlinks: bool
    }
    
    class FileInfo {
        +Path: string
        +Name: string
        +Extension: string
        +Size: int64
        +ModifiedAt: time.Time
        +IsDir: bool
    }
    
    class Scanner {
        +Scan(root, opts): chan FileInfo
        +IsTextFile(path): bool
        +ReadContent(path, maxSize): string
        +ComputeHash(path): string
    }
    
    Scanner --> ScanOptions
    Scanner --> FileInfo
}
@enduml
```

**Key Features:**
- Directory walking with `filepath.WalkDir`
- Pattern-based exclusions (globs) covering `.cache`, dev/build outputs, and package-manager caches
- `.gitignore` support (`internal/scanner/gitignore.go`) with nested scopes, negation (`!`), directory-only `/`, root anchoring, Unicode rune-safe globs, and segment-scoped `**`
- SHA256 content hashing for change detection
- Text file detection by extension

### Indexer Module (`internal/indexer`)

Orchestrates the indexing process.

```mermaid
sequenceDiagram
    participant U as User
    participant I as Indexer
    participant S as Scanner
    participant D as Database
    
    U->>I: Index(path)
    I->>S: Scan(path) - First pass
    S-->>I: File count
    I->>S: Scan(path) - Second pass
    loop For each file
        S-->>I: FileInfo
        I->>I: ComputeHash()
        I->>D: GetFileByPath()
        alt File changed
            I->>D: UpsertFile()
            I->>I: ReadContent()
            I->>D: UpdateFTSContent()
        else Unchanged
            I->>I: Skip
        end
        I-->>U: Progress callback
    end
    I-->>U: IndexResult
```

**Key Features:**
- Default two-pass sequential indexing (`Indexer.Index`: count then index)
- Optional single-pass parallel pipeline (`internal/indexer/pipeline.go`, feature flag `parallel_indexer`): bounded worker pool, optional `mtime + size` fast-path (`mtime_fast_path`, overridable via `--force-hash`), single-writer batched SQLite transactions (`db.BatchUpsertWithFTS`), serialized monotonic progress reporting, and categorized `ErrorCounts`
- Content-based change detection
- Root-scoped `CleanupMissing(root)` using literal `substr()` path matching (no `LIKE` wildcard surprises), exposed via `search index <path> --prune` (reported as `prunedFiles` in `--json` output)

### Database Layer (`internal/db`)

SQLite database with FTS5 for full-text search.

```plantuml
@startuml
entity files {
    *id : INTEGER <<PK>>
    --
    *path : TEXT <<UNIQUE>>
    *name : TEXT
    extension : TEXT
    size : INTEGER
    modified_at : DATETIME
    indexed_at : DATETIME
    content_hash : TEXT
}

entity files_fts <<FTS5>> {
    path : TEXT
    name : TEXT
    content : TEXT
    --
    tokenize='porter unicode61'
}

files ||--|| files_fts : "rowid"
@enduml
```

**Schema Details:**

| Table | Type | Purpose |
|-------|------|---------|
| `files` | Regular | File metadata storage |
| `files_fts` | FTS5 Virtual | Full-text search index |

**FTS5 Features Used:**
- `porter` tokenizer for stemming
- `unicode61` for Unicode support
- `snippet()` for result highlighting
- `bm25()` for relevance ranking

### Query Parser (`internal/queryparser`)

Defines the `QueryParser` interface, `RichParser` implementation, typed `ParsedQuery` AST, sentinel errors (`ErrInvalidQuery`, `ErrInvalidOperator`), and shared FTS5 quoting/tokenization helpers (`QuoteFTS5Term`, `HasSearchableChar`, `SplitQuotedTerms`). Gated behind feature flag `query_syntax` (default `false`); supports `ext:`, `path:`, `size:`, `modified:`, `-term`, quoted phrases, and AND-joined bare terms translated to parameterized SQL filters via `db.SearchFiltered`.

### Search Engine (`internal/search`)

Query processing and result formatting.

```mermaid
flowchart LR
    A[User Query] --> B[Sanitize]
    B --> C[Add Wildcards]
    C --> D[Build FTS5 Query]
    D --> E[Execute Search]
    E --> F[Format Results]
    F --> G[Highlighted Snippets]
```

**Query Processing (`SanitizeQuery`):**
1. Parse input into bare tokens and explicit double-quoted phrases
2. Drop tokens containing no letters or digits (returning `ErrInvalidQuery` -> HTTP `400` if empty)
3. Double-quote every term (escaping internal `"` as `""`) so punctuation (e.g., `console.log`) and FTS5 keywords (`AND`, `OR`, `NOT`, `NEAR`) never cause syntax errors
4. Join multiple terms with `AND` without automatic `*` prefix wildcards so words are not broken
5. Parenthesize column-filtered queries in `db.SearchAdvanced` (`{cols}: (query)`) so filters apply to all `AND` terms

### REST API (`internal/api`)

HTTP API for web interface.

```mermaid
graph TB
    subgraph "Full API (serve command)"
        SEARCH["/api/search<br/>GET"]
        STATUS["/api/status<br/>GET"]
        FILE["/api/file<br/>GET"]
        INDEX["/api/index<br/>GET/POST"]
        SETTINGS["/api/settings<br/>GET"]
    end
    
    subgraph "Simple API (api command)"
        Q["/q<br/>GET"]
    end
```

**Full API Endpoints (serve):**

| Endpoint | Method | Request | Response |
|----------|--------|---------|----------|
| `/api/search` | GET | `?q=&ext=&path=&limit=` | `SearchResult[]` |
| `/api/status` | GET | - | `StatusResponse` |
| `/api/file` | GET | `?path=` | File content |
| `/api/index` | GET | - | `IndexStatus` |
| `/api/index` | POST | `{path: string}` | `{status: "started"}` |

**Simple API Endpoint (api command):**

| Endpoint | Method | Request | Response |
|----------|--------|---------|----------|
| `/q` | GET | `?q=&limit=&ext=&path=` | `SearchResult[]` (includes `extension` and legacy `ext` alias) |

Both `search serve` (`RegisterAPIRoutes`) and `search api` (`RegisterQuickRoutes`) share the single handler implementation in `internal/api` (including `<mark>`/`</mark>` snippet highlighting on `/q`).

### Configuration & Output (`internal/config`, `internal/output`)

- `internal/config`: `ConfigProvider` interface + `FileProvider` reading `$XDG_CONFIG_HOME/search/config.toml` with env overlay (`ApplyEnv`) and `defaults < config < env < CLI` precedence.
- `internal/output`: `OutputFormatter` / `JSONFormatter` producing clean, ANSI-free JSON for `search query`, `search status`, and `search index`.

### Feature Flags (`internal/features`)

Feature flags are managed by a thread-safe `features.Registry` supporting defaults, config-map overrides (for future #20 config loading), environment variables (`SEARCH_FEATURE_<NAME>` auto-derived when `Flag.EnvVar` is omitted, plus `SEARCH_FEATURES`), and CLI overrides (`--features`). Active flags and their resolved sources are displayed in `search status`.

### Web Frontends (`internal/webui/`, `cmd/web/`, `web/`)

Static assets are resolved through the `webui.AssetProvider` interface and `webui.Registry`, with `webui.SPAHandler` providing client-side fallback routing:

1. **Vanilla UI (`cmd/web/`, default):** Plain HTML/CSS/JS embedded via `cmd/ui_vanilla.go`.
2. **React UI (`web/`, optional via `--ui react` / `SEARCH_UI=react`):** React 19 + Vite + TypeScript + Tailwind CSS v4 + `@wtasnorg/ui` (npm package), embedded when built with `-tags react_ui` (`make build-react`) or served from disk via `--ui-dir`. Uses a typed `SearchApiClient` interface, debounced/abortable search hook, keyboard navigation (`Cmd/Ctrl+K`, `↑`/`↓`, `Enter`), safe snippet & preview match highlighting (no `dangerouslySetInnerHTML`), Radix Dialog preview with line numbers, and light/dark themes (defaulting to OS preference).

## Data Flow

### Indexing Flow

```mermaid
flowchart TB
    START([Start]) --> VALIDATE[Validate path]
    VALIDATE --> SCAN1[Scan for file count]
    SCAN1 --> SCAN2[Scan for indexing]
    SCAN2 --> CHECK{File exists<br/>in DB?}
    CHECK -->|No| INSERT[Insert file record]
    CHECK -->|Yes| HASH[Compare hash]
    HASH -->|Changed| UPDATE[Update record]
    HASH -->|Same| SKIP[Skip file]
    INSERT --> ISTEXT{Is text file?}
    UPDATE --> ISTEXT
    ISTEXT -->|Yes| EXTRACT[Extract content]
    ISTEXT -->|No| FTSEMPTY[Update FTS empty]
    EXTRACT --> FTSUPDATE[Update FTS index]
    SKIP --> NEXT{More files?}
    FTSEMPTY --> NEXT
    FTSUPDATE --> NEXT
    NEXT -->|Yes| SCAN2
    NEXT -->|No| DONE([Complete])
```

### Search Flow

```mermaid
flowchart LR
    QUERY[User query] --> SANITIZE[Sanitize input]
    SANITIZE --> BUILD[Build FTS5 query]
    BUILD --> EXECUTE[Execute SQL]
    EXECUTE --> JOIN[Join with files table]
    JOIN --> SNIPPET[Generate snippets]
    SNIPPET --> RANK[Sort by BM25]
    RANK --> FORMAT[Format results]
    FORMAT --> RESPONSE[JSON response]
```

## Packaging Architecture

```plantuml
@startuml
package "Source" {
    [Go Source] as SRC
    [Makefile] as MAKE
}

package "Build Artifacts" {
    [Binary] as BIN
}

package "Packages" {
    [DEB Package] as DEB
    [RPM Package] as RPM
    [Flatpak Bundle] as FLAT
}

SRC --> MAKE : make build
MAKE --> BIN

BIN --> DEB : build-deb.sh
BIN --> RPM : build-rpm.sh
BIN --> FLAT : build-flatpak.sh
@enduml
```

**Package Details:**

| Package | Format | Target |
|---------|--------|--------|
| DEB | `.deb` | Debian, Ubuntu |
| RPM | `.rpm` | Fedora, RHEL, CentOS |
| Flatpak | `.flatpak` | Universal Linux |

## Security Considerations

1. **Read-Only File Preview**: API only reads files, no write operations.
2. **Path Containment (`internal/security`)**: `/api/file` authorizes paths via `PathAuthorizer` (`IndexPathAuthorizer`), resolving symlinks with `filepath.EvalSymlinks` and requiring index membership (`403`/`404` otherwise).
3. **Preview Safety**: File previews are capped at 1 MB, reject binary content (`IsBinaryContent`), and send `X-Content-Type-Options: nosniff`.
4. **Loopback Default**: `search serve` and `search api` bind to `127.0.0.1` by default (`--host`). Binding outside loopback requires feature flag `allow_external_bind`.
5. **Host/Origin Protection**: `HostOriginMiddleware` blocks DNS rebinding (invalid `Host`) and cross-origin CSRF (including mismatched ports on `Origin`).
6. **Optional Bearer Auth**: Feature flag `api_auth_token` enables constant-time `BearerAuthMiddleware` using `SEARCH_API_TOKEN` or a generated token printed on startup.
7. **Privacy Safeguards (`internal/privacy`, `internal/db/encryption.go`)**: Default `SensitivityFilter` skips common credential/key files (`.env`, `.ssh/`, `id_rsa`, `*.pem`, `*.key`, etc.) unless `--include-sensitive` is passed. Database directories/files enforce `0700`/`0600` permissions. Optional `secret_redaction` redacts common high-entropy token formats before FTS indexing. `DBOpener` / `KeyProvider` define the boundary for future SQLCipher builds (`encrypted_db` fails fast with `db.ErrEncryptionUnavailable` on default builds).

## Performance Optimizations

1. **Incremental Indexing**: SHA256 hash comparison skips unchanged files
2. **FTS5 BM25**: Efficient relevance ranking
3. **Streaming Results**: Channel-based file scanning
4. **Embedded Assets**: No external file I/O for web content
5. **Progress Callbacks**: Non-blocking UI updates
