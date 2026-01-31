# Search - Development Guide

## Requirements

### Build Dependencies

| Tool | Version | Purpose |
|------|---------|---------|
| Go | >= 1.21 | Compiler |
| GCC | Any recent | CGO compilation (Required for SQLite/FTS5) |
| Make | Any | Build automation |

> **Note**: Full-Text Search (FTS5) is a core dependency. You must build with `CGO_ENABLED=1` and appropriate SQLite flags.

### Runtime Dependencies

The binary is statically linked and has no runtime dependencies.

## Project Structure

```
search/
├── cmd/
│   ├── root.go          # CLI commands (index, query, status, version)
│   ├── serve.go         # Web server command
│   ├── api.go           # API server command
│   └── web/             # Embedded web assets
│       ├── index.html
│       ├── style.css
│       └── app.js
├── internal/
│   ├── api/
│   │   └── api.go       # REST API handlers
│   ├── db/
│   │   └── db.go        # SQLite database operations
│   ├── indexer/
│   │   └── indexer.go   # File indexing orchestration
│   ├── scanner/
│   │   └── scanner.go   # File system scanning
│   └── search/
│       └── search.go    # Search engine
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

Install dependencies:

```bash
go mod download
```

## Makefile Targets

| Target | Description |
|--------|-------------|
| `make build` | Build the binary |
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

### Frontend Stack

- **HTML5** - Semantic structure
- **CSS3** - Modern dark theme with CSS variables
- **Vanilla JS** - No frameworks, ES6+ features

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

### Asset Embedding

Web assets are embedded using Go's `embed` package:

```go
//go:embed all:web
var webAssets embed.FS
```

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

1. Fork the repository
2. Create a feature branch
3. Make changes and add tests
4. Run `make fmt` and `make vet`
5. Submit a pull request

## Version Management

Update version in these locations:

- `cmd/root.go`: `AppVersion` constant
- `Makefile`: `VERSION` variable
- `packaging/rpm/search.spec`: `Version` field
- `packaging/deb/DEBIAN/control`: `Version` field
