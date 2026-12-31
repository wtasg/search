# Search - Usage Guide

A fast file search indexer using SQLite FTS5 for full-text search capabilities.

## Installation

### Quick Install (Recommended)

```bash
# Clone the repository
git clone https://github.com/wtasg/search
cd search

# Install to ~/.local/bin
./scripts/install.sh

# Or install system-wide
sudo ./scripts/install.sh --system
```

### Package Installation

#### Debian/Ubuntu (.deb)

```bash
./scripts/build-deb.sh
sudo dpkg -i build/search_1.0.0_amd64.deb
```

#### Fedora/RHEL/CentOS (.rpm)

```bash
./scripts/build-rpm.sh
sudo rpm -i build/search-1.0.0-1.x86_64.rpm
```

#### Flatpak

```bash
./scripts/build-flatpak.sh
flatpak install --user build/com.wtasg.Search-1.0.0.flatpak
flatpak run com.wtasg.Search
```

### Manual Build

Build from source requires **Go 1.26+** and **GCC** (for CGO), and optionally **Node.js 22+** for the React client.

```bash
# Recommended: Use Makefile to ensure FTS5 support
make build
make install PREFIX=/usr/local

# Manual build with FTS5 enabled
CGO_ENABLED=1 CGO_CFLAGS="-DSQLITE_ENABLE_FTS5" go build -o search .
```

## Commands

### Index Files

Index a directory to make its contents searchable:

```bash
# Index your home directory
search index ~

# Index a specific project
search index /path/to/project

# Index with exclusions
search index ~/code --exclude node_modules --exclude .git

# Index and remove entries for files that no longer exist (scoped to the path)
search index ~/code --prune

# Silent mode (no progress output)
search index ~/documents --silent

# Set max file size for content indexing (default: 1MB)
search index ~/code --max-size 2097152
```

### Search Files

Search indexed files by content, filename, or path:

```bash
# Simple search
search query "hello world"

# Search for a function name
search query handleRequest

# Filter by file extension
search query TODO --ext .go

# Filter by path prefix
search query config --path /home/user/project

# Limit results
search query error --limit 10
```

### Check Status

View index statistics:

```bash
search status
```

Example output:

```
Search Index Status
  Database:     /home/user/.local/share/search/search.db
  Total files:  1523
  Files size:   45.2 MB
  Index size:   3.8 MB
  Last indexed: 2024-12-21 15:30:00

Top extensions:
  .go             523
  .js             312
  .md             189

Feature flags:
  react_ui        off  (default)
```

- **Files size** is the total size of tracked source files on disk.
- **Index size** is the actual size of the SQLite database file on disk.

### Web Interface

Start the web GUI for visual searching:

```bash
# Start on default port 7979 (vanilla UI)
search serve

# Use optional React + Vite + @wtasnorg/ui client (requires `make build-react` or `--ui-dir`)
search serve --ui react
SEARCH_UI=react search serve
search serve --ui-dir ./web/dist

# Custom port
search serve --port 3000

# Auto-open browser
search serve --open

# Custom database
search serve --db ~/projects.db
```

**Web Interface Features:**

- **Real-time search** with safe result highlighting (and keyboard navigation in React UI: `Cmd/Ctrl+K`, `↑`/`↓`, `Enter`)
- **Filters** for extension, path, field scope (name/content/path/case), and result limit
- **File preview** - click any result to view contents (with line numbers, match highlighting, and copy path in React UI)
- **Theme toggle** - light and dark modes in the React UI (defaults to OS preference)
- **Index trigger** - re-index directories from the UI with live progress
- **Status dashboard** - view file counts, files size, index size, and top extensions
- **Persistent indexing** - continues even if browser is closed

### API Server

Start a lightweight HTTP API server for integrations:

```bash
# Start on default port 7997
search api

# Custom port
search api --port 3001

# Custom database
search api --db ~/projects.db
```

**API Endpoint:**

```
GET /q?q=<query>&limit=<n>&ext=<extension>&path=<prefix>
```

| Parameter | Required | Description |
|-----------|----------|-------------|
| `q` | Yes | Search query |
| `limit` | No | Max results (default: 20) |
| `ext` | No | Filter by extension (e.g., `.go`) |
| `path` | No | Filter by path prefix |

**Example:**

```bash
curl "http://localhost:7997/q?q=TODO&limit=5&ext=.go"
```

**Response:**

```json
[
  {
    "path": "/home/user/project/main.go",
    "name": "main.go",
    "ext": ".go",
    "size": 1234,
    "snippet": "// TODO: implement...",
    "rank": -1.5
  }
]
```

## Configuration

### Database Location

By default, the database is stored at:

- `~/.local/share/search/search.db` (follows XDG Base Directory spec)

Override with the `--db` flag:

```bash
search index ~/project --db ~/custom.db
search query "test" --db ~/custom.db
search serve --db ~/custom.db
search api --db ~/custom.db
```

### Configuration File (XDG)

Defaults can be stored in `$XDG_CONFIG_HOME/search/config.toml` (or `~/.config/search/config.toml`), or overridden with `--config <path>`. Precedence is: `defaults < config file < env vars < CLI flags`.

```toml
db_path = "/home/user/.local/share/search/search.db"
excludes = [".cache", "node_modules"]
max_file_size = 1048576

[server]
host = "127.0.0.1"
port = 7979

[api]
host = "127.0.0.1"
port = 7997

[features]
react_ui = false
api_auth_token = false
allow_external_bind = false
```

Supported environment variables (override `config.toml`): `SEARCH_DB_PATH`, `SEARCH_EXCLUDES` (comma-separated), `SEARCH_MAX_FILE_SIZE`, `SEARCH_SERVE_HOST`, `SEARCH_SERVE_PORT`, `SEARCH_API_HOST`, `SEARCH_API_PORT`.

### JSON Output

`search query`, `search status`, and `search index` accept `--json` for machine-readable stdout (no ANSI escapes or progress bar noise):

- `search query --json`: array of `{ path, name, extension, size, snippet, rank }`
- `search status --json`: `{ databasePath, totalFiles, filesSize, filesSizeHuman, indexSize, indexSizeHuman, lastIndexed?, extensions?, features? }`
- `search index --json`: `{ path, totalFiles, indexedFiles, skippedFiles, errors, errorCounts?, filesSize, filesSizeHuman, indexSize, indexSizeHuman, prunedFiles }`

```bash
search query "TODO" --json | jq '.[].path'
search status --json
search index ~/code --json
```

### Shell Completions

Cobra provides built-in completion generators:

```bash
# Bash
search completion bash | sudo tee /etc/bash_completion.d/search > /dev/null

# Zsh
search completion zsh > "${fpath[1]}/_search"

# Fish
search completion fish > ~/.config/fish/completions/search.fish
```

### Feature Flags

Global feature flags can be inspected in `search status` and overridden via `config.toml`, environment variables, or the persistent `--features` flag (precedence: `default < config < env < CLI`):

```bash
# Enable the React UI via feature flag
search serve --features react_ui
SEARCH_FEATURES=react_ui search serve
SEARCH_FEATURE_REACT_UI=true search serve

# Disable a flag
search status --features -react_ui

# Optional server security flags (defaults: both off, bind 127.0.0.1)
search serve --features api_auth_token          # prints generated Bearer token (or uses SEARCH_API_TOKEN)
search serve --host 0.0.0.0 --features allow_external_bind

# Privacy safeguards (sensitive files skipped by default; DB dir 0700 / file 0600)
search index ~/code --allow-sensitive .env.example
search index ~/code --include-sensitive         # disable entire sensitive-file deny list
search index ~/code --features secret_redaction # redact common key/token formats in content
# Parallel single-pass indexer with mtime+size fast-path (optional feature flags)
search index ~/code --features parallel_indexer,mtime_fast_path
search index ~/code --features parallel_indexer --force-hash
# Inline query syntax (optional feature flag query_syntax)
search query 'ext:go,.ts path:internal/ size:>1KB modified:<7d hello -deprecated' --features query_syntax
search status --show-sensitive                  # inspect active sensitive-file deny patterns
```

### Default Exclusions

`scanner.Scan` respects local `.gitignore` files (including nested `.gitignore` scopes, negation `!`, directory-only `/`, anchoring, and `**` segment globs) and excludes these patterns by default:

- **Version control:** `.git`, `.svn`, `.hg`
- **Dependencies & package caches:** `node_modules`, `bower_components`, `vendor`, `.npm`, `.yarn`, `.pnpm-store`, `.bun`, `.pip`, `.cargo`, `.rustup`, `.gradle`, `.m2`
- **Python environments & caches:** `__pycache__`, `.venv`, `venv`, `.pytest_cache`, `.mypy_cache`, `.ruff_cache`, `.tox`, `.nox`
- **Tool & general caches:** `.cache`, `.parcel-cache`, `.turbo`, `.eslintcache`, `.terraform`
- **Build outputs:** `dist`, `build`, `out`, `target`, `coverage`, `.next`, `.nuxt`, `.svelte-kit`, `.angular`
- **Editors & OS metadata:** `.idea`, `.vscode`, `.DS_Store`
- **Databases:** `*.db`, `*.sqlite`, `*.sqlite3`

### Indexed File Types

Text content is indexed for these file types:

- **Code**: `.go`, `.py`, `.js`, `.ts`, `.java`, `.c`, `.cpp`, `.rs`, `.rb`, `.php`
- **Config**: `.json`, `.yaml`, `.yml`, `.toml`, `.xml`, `.ini`, `.env`
- **Web**: `.html`, `.css`, `.scss`, `.vue`, `.svelte`
- **Docs**: `.md`, `.txt`, `.rst`, `.adoc`, `.org`
- **Data**: `.csv`, `.tsv`

## Tips

1. **Re-index for updates**: Run `search index` again to update changed files (unchanged files are skipped)

2. **Exact-word & phrase search**: Multi-word queries require all terms (`AND`) and avoid automatic prefix wildcards so words aren't broken up. Punctuated terms like `console.log` and reserved words (`AND`, `OR`, `NOT`, `NEAR`) are safely quoted. Use quotes for explicit phrases: `search query "exact phrase"`.

3. **Filter for precision**: Combine `--ext` and `--path` for targeted searches

4. **Multiple databases**: Use `--db` to maintain separate indexes for different projects

5. **Background indexing**: Start `search serve`, trigger indexing from UI, and continue searching while it runs

6. **API integration**: Use `search api` for editor plugins, scripts, or other tools
