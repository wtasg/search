# Search - Development Guide

## Requirements

### Build Dependencies

| Tool | Version | Purpose |
|------|---------|---------|
| Go | >= 1.26 | Compiler |
| GCC | Any recent | CGO compilation (Required for SQLite/FTS5) |
| Make | Any | Build automation |
| Node.js / npm | >= 22 (optional) | Building the optional React + Vite + `@wtasnorg/ui` web client |

> **Note**: Full-Text Search (FTS5) is a core dependency. You must build with `CGO_ENABLED=1` and appropriate SQLite flags.

### Runtime Dependencies

The binary is statically linked and has no runtime dependencies.

## Project Structure

```
search/
├── cmd/
│   ├── root.go          # CLI commands (index, query, status, version, --features)
│   ├── root_test.go     # CLI helper unit tests
│   ├── features_test.go # Feature flag CLI wiring tests
│   ├── serve.go         # Web server command (--host, --ui, --ui-dir)
│   ├── server_security.go # Shared bind-host validation & Bearer token setup
│   ├── api.go           # API server command
│   ├── ui_vanilla.go    # Embedded vanilla web UI provider (default)
│   ├── ui_react.go      # Embedded React UI provider (-tags react_ui)
│   ├── ui_react_stub.go # Stub when built without react_ui tag
│   └── web/             # Embedded vanilla web assets
│       ├── index.html
│       ├── style.css
│       └── app.js
├── web/                 # Optional React + Vite + @wtasnorg/ui client
│   ├── package.json
│   ├── vite.config.ts
│   └── src/
│       ├── api/         # SearchApiClient interface + HTTP client
│       ├── components/  # Header, Sidebar, ResultCard, ResultsList, FilePreviewModal
│       ├── hooks/       # useSearch, useIndexStatus, useKeyboardNav
│       ├── lib/         # formatBytes, formatTimestamp, parseSnippetSegments
│       └── types/       # Typed API contracts
├── internal/
│   ├── api/
│   │   ├── api.go       # REST API handlers
│   │   └── api_test.go
│   ├── config/
│   │   ├── config.go    # XDG TOML ConfigProvider
│   │   └── config_test.go
│   ├── db/
│   │   ├── db.go        # SQLite + FTS5 database operations
│   │   ├── encryption.go # DBOpener, KeyProvider & 0700/0600 permissions
│   │   └── db_test.go
│   ├── features/
│   │   ├── features.go  # Feature-flag Registry & env/CSV parsing
│   │   └── features_test.go
│   ├── indexer/
│   │   ├── indexer.go   # Sequential indexing & scoped CleanupMissing
│   │   ├── pipeline.go  # Single-pass parallel indexer & batched transactions
│   │   ├── indexer_test.go
│   │   └── pipeline_test.go
│   ├── output/
│   │   ├── formatter.go # OutputFormatter interface (JSON / text)
│   │   └── formatter_test.go
│   ├── privacy/
│   │   ├── sensitivity.go # SensitivityFilter deny list & secret redaction
│   │   └── sensitivity_test.go
│   ├── queryparser/
│   │   ├── parser.go    # QueryParser interface & RichParser (inline operators)
│   │   └── parser_test.go
│   ├── scanner/
│   │   ├── scanner.go   # File system scanning & default excludes
│   │   ├── gitignore.go # .gitignore matcher
│   │   └── scanner_test.go
│   ├── search/
│   │   ├── search.go    # Search engine & FTS5 query sanitizer
│   │   └── search_test.go
│   ├── security/
│   │   ├── security.go  # PathAuthorizer, binary detection, HTTP middleware
│   │   └── security_test.go
│   └── webui/
│       ├── provider.go  # AssetProvider interface, Registry, SPAHandler
│       └── provider_test.go
├── .github/workflows/
│   └── ci.yml           # Go format/test/race/vet/build + web test/build CI
├── packaging/
│   ├── deb/             # Debian package config
│   ├── rpm/             # RPM spec file
│   └── flatpak/         # Flatpak manifest
├── scripts/
│   ├── build-deb.sh     # Build .deb package
│   ├── build-rpm.sh     # Build .rpm package
│   ├── build-flatpak.sh # Build Flatpak
│   └── install.sh       # Universal installer
├── main.go              # Entry point
├── Makefile             # Build targets
├── go.mod               # Go module definition
├── README.md            # Project overview
├── AGENT.md             # Architecture & contributor standards
├── Usage.md             # User documentation
├── Development.md       # This file
└── Architecture.md      # Technical design
```

## Building

### Quick Build

```bash
make build
```

The binary is output to `build/search`.

### Build Flags

The Makefile sets these important flags:

```makefile
CGO_CFLAGS  := -DSQLITE_ENABLE_FTS5   # Enable FTS5 module
CGO_LDFLAGS := -lm                     # Link math library (for BM25)
GOFLAGS     := -ldflags="-s -w"        # Strip debug info
```

### Manual Build

```bash
CGO_ENABLED=1 \
CGO_CFLAGS="-DSQLITE_ENABLE_FTS5" \
CGO_LDFLAGS="-lm" \
go build -ldflags="-s -w" -o search .
```

## Dependencies

### Go Modules

| Module | Purpose |
|--------|---------|
| `github.com/spf13/cobra` | CLI framework |
| `github.com/mattn/go-sqlite3` | SQLite driver with CGO |
| `github.com/schollz/progressbar/v3` | Progress bar |
| `github.com/rivo/uniseg` | Display-cell width for progress bar truncation/padding |

Install dependencies:

```bash
go mod download
```

## Makefile Targets

| Target | Description |
|--------|-------------|
| `make build` | Build the binary (vanilla UI) |
| `make web-build` | Type-check and build the optional React client (`web/dist`) |
| `make build-react` | Build React client and Go binary with `-tags react_ui` |
| `make clean` | Remove build artifacts |
| `make install` | Install to PREFIX (default: /usr/local) |
| `make uninstall` | Remove installation |
| `make test` | Run tests |
| `make fmt` | Format code |
| `make vet` | Run go vet |
| `make package-deb` | Build .deb package |
| `make package-rpm` | Build .rpm package |
| `make package-flatpak` | Build Flatpak |

## Packaging

### Building All Packages

```bash
# DEB (Debian/Ubuntu)
./scripts/build-deb.sh
# Output: build/search_1.0.0_amd64.deb

# RPM (Fedora/RHEL)
./scripts/build-rpm.sh
# Output: build/search-1.0.0-1.x86_64.rpm

# Flatpak
./scripts/build-flatpak.sh
# Output: build/com.wtasg.Search-1.0.0.flatpak
```

### Package Dependencies

| Package Type | Build Tool | Install Command |
|--------------|------------|-----------------|
| DEB | dpkg-deb | `sudo apt install dpkg-dev` |
| RPM | rpmbuild | `sudo apt install rpm` (Ubuntu) |
| Flatpak | flatpak-builder | `sudo apt install flatpak-builder` |

## Web Interface Development

### Frontend Stacks

1. **Vanilla UI (`cmd/web/`, default):** HTML5, CSS3 variables, ES6+ JavaScript — zero build step.
2. **React UI (`web/`, optional via `--ui react`):** React 19, Vite, TypeScript, Tailwind CSS v4, `@wtasnorg/ui` (installed from npm), Lucide icons.

### Local Dev for React UI

```bash
# Terminal 1: start Go API backend
./build/search serve

# Terminal 2: start Vite dev server (proxies /api and /q to :7979)
cd web && npm install && npm run dev
```

Or serve a production build directly without rebuilding Go:

```bash
make web-build
./build/search serve --ui-dir ./web/dist
```

### Web API Endpoints (serve command)

| Endpoint | Method | Description |
|----------|--------|-------------|
| `/api/search` | GET | Search files with advanced options |
| `/api/status` | GET | Index statistics |
| `/api/file` | GET | File content preview |
| `/api/index` | GET/POST | Index status/trigger |
| `/api/settings` | GET | Current settings |

### API Server Endpoint (api command)

| Endpoint | Method | Description |
|----------|--------|-------------|
| `/q` | GET | Simple search query |

### Asset Embedding & Providers

Web assets are abstracted behind `internal/webui.AssetProvider` and served via `webui.SPAHandler`:

- `cmd/ui_vanilla.go` embeds `cmd/web` as the default `"vanilla"` provider.
- `cmd/ui_react.go` (`//go:build react_ui`) embeds `cmd/react_dist` (copied from `web/dist` by `make build-react`) as the optional `"react"` provider.
- `--ui-dir` wraps any local directory in `webui.NewDirProvider`.

## Testing

```bash
# Run all tests
make test

# Run with verbose output
go test -v ./...

# Run specific package tests
go test -v ./internal/scanner/...
```

## Contributing

See [AGENT.md](AGENT.md) for module boundary, interface, decoupling, feature-flag, and testing standards.

1. Fork the repository
2. Create a feature branch
3. Make changes and add tests
4. Run `make fmt`, `make vet`, and `make test`
5. Submit a pull request

## Version Management

Version, commit SHA, and build date are injected at build time via `-ldflags` into `cmd.AppVersion`, `cmd.GitCommit`, and `cmd.BuildDate` (configured in `Makefile`, `scripts/build-deb.sh`, and `scripts/install.sh`). Packaging metadata files still carry release versions:

- `packaging/rpm/search.spec`: `Version` field
- `packaging/deb/DEBIAN/control`: `Version` field
