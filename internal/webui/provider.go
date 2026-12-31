package webui

import (
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path"
	"strings"
)

// DefaultUIName is the fallback web UI provider name.
const DefaultUIName = "vanilla"

// AssetProvider supplies static filesystem assets for a web UI implementation.
type AssetProvider interface {
	Name() string
	FS() (fs.FS, error)
}

// DirProvider serves static assets from an explicit directory on disk.
type DirProvider struct {
	name string
	dir  string
}

// NewDirProvider creates an AssetProvider backed by a local directory.
func NewDirProvider(name, dir string) *DirProvider {
	return &DirProvider{name: name, dir: dir}
}

func (p *DirProvider) Name() string {
	return p.name
}

func (p *DirProvider) FS() (fs.FS, error) {
	info, err := os.Stat(p.dir)
	if err != nil {
		return nil, fmt.Errorf("ui directory %q unavailable: %w", p.dir, err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("ui path %q is not a directory", p.dir)
	}
	return os.DirFS(p.dir), nil
}

// Registry maps UI feature names to their AssetProvider implementations.
type Registry struct {
	providers map[string]AssetProvider
}

// NewRegistry creates an empty AssetProvider registry.
func NewRegistry() *Registry {
	return &Registry{providers: make(map[string]AssetProvider)}
}

// Register adds or replaces an AssetProvider by name.
func (r *Registry) Register(p AssetProvider) {
	r.providers[strings.ToLower(p.Name())] = p
}

// Get returns the AssetProvider registered under name.
func (r *Registry) Get(name string) (AssetProvider, error) {
	key := strings.ToLower(strings.TrimSpace(name))
	if key == "" {
		key = DefaultUIName
	}
	p, ok := r.providers[key]
	if !ok {
		return nil, fmt.Errorf("unknown web UI %q (available: %s)", key, strings.Join(r.Names(), ", "))
	}
	return p, nil
}

// Names returns registered provider names in unspecified order.
func (r *Registry) Names() []string {
	names := make([]string, 0, len(r.providers))
	for k := range r.providers {
		names = append(names, k)
	}
	return names
}

// SPAHandler serves static assets from fsys, falling back to index.html for
// extensionless client routes that do not exist as files.
func SPAHandler(fsys fs.FS) http.Handler {
	fileServer := http.FileServer(http.FS(fsys))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		clean := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if clean == "" || clean == "." {
			fileServer.ServeHTTP(w, r)
			return
		}
		if _, err := fs.Stat(fsys, clean); err == nil {
			fileServer.ServeHTTP(w, r)
			return
		}
		// Missing asset with an extension should return 404.
		if path.Ext(clean) != "" {
			http.NotFound(w, r)
			return
		}
		indexReq := r.Clone(r.Context())
		indexReq.URL.Path = "/"
		fileServer.ServeHTTP(w, indexReq)
	})
}
