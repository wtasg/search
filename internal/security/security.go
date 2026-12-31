package security

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

// Sentinel errors returned by security checks.
var (
	ErrPathNotAllowed       = errors.New("path is not allowed")
	ErrExternalBindDisabled = errors.New("external bind is disabled")
	ErrUnauthorized         = errors.New("unauthorized")
)

// PathAuthorizer validates whether a requested file path may be read/previewed
// and returns the canonical resolved path on disk.
type PathAuthorizer interface {
	Authorize(rawPath string) (string, error)
}

// FileLookup checks whether a canonical path exists in the search index.
type FileLookup interface {
	Exists(path string) (bool, error)
}

// IndexPathAuthorizer allows reading only regular files that exist in the index
// after resolving absolute paths and symlinks.
type IndexPathAuthorizer struct {
	lookup FileLookup
}

// NewIndexPathAuthorizer creates a PathAuthorizer backed by lookup.
func NewIndexPathAuthorizer(lookup FileLookup) *IndexPathAuthorizer {
	return &IndexPathAuthorizer{lookup: lookup}
}

// Authorize resolves rawPath (including symlinks) and confirms the target exists
// in the backing index. Missing files return os.ErrNotExist; unindexed paths or
// symlink escapes return ErrPathNotAllowed.
func (a *IndexPathAuthorizer) Authorize(rawPath string) (string, error) {
	if strings.TrimSpace(rawPath) == "" {
		return "", fmt.Errorf("%w: empty path", ErrPathNotAllowed)
	}
	absPath, err := filepath.Abs(rawPath)
	if err != nil {
		return "", fmt.Errorf("%w: invalid path: %v", ErrPathNotAllowed, err)
	}
	resolved, err := filepath.EvalSymlinks(absPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", err
		}
		return "", fmt.Errorf("%w: %v", ErrPathNotAllowed, err)
	}

	if a.lookup == nil {
		return "", fmt.Errorf("%w: no authorizer configured", ErrPathNotAllowed)
	}

	ok, err := a.lookup.Exists(resolved)
	if err != nil {
		return "", err
	}
	if !ok {
		return "", fmt.Errorf("%w: file is not indexed", ErrPathNotAllowed)
	}
	return resolved, nil
}

// IsLoopbackHost reports whether host refers exclusively to the local loopback interface.
func IsLoopbackHost(host string) bool {
	h := strings.TrimSpace(strings.ToLower(host))
	if h == "localhost" {
		return true
	}
	ip := net.ParseIP(h)
	return ip != nil && ip.IsLoopback()
}

// ValidateBindHost ensures non-loopback bind addresses require allowExternal.
func ValidateBindHost(host string, allowExternal bool) error {
	h := strings.TrimSpace(host)
	if h == "" {
		return fmt.Errorf("%w: empty bind host", ErrExternalBindDisabled)
	}
	if IsLoopbackHost(h) || allowExternal {
		return nil
	}
	return fmt.Errorf("%w: %q (enable feature allow_external_bind to bind outside loopback)", ErrExternalBindDisabled, h)
}

// GenerateToken generates a 32-byte cryptographically random hex bearer token.
func GenerateToken() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

// Middleware wraps an http.Handler with additional checks or headers.
type Middleware func(http.Handler) http.Handler

// Chain composes middlewares so the first middleware executes outermost.
func Chain(handler http.Handler, middlewares ...Middleware) http.Handler {
	wrapped := handler
	for i := len(middlewares) - 1; i >= 0; i-- {
		if middlewares[i] != nil {
			wrapped = middlewares[i](wrapped)
		}
	}
	return wrapped
}

// SecurityHeadersMiddleware adds baseline hardening headers to all responses.
func SecurityHeadersMiddleware() Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("X-Content-Type-Options", "nosniff")
			next.ServeHTTP(w, r)
		})
	}
}

// HostOriginMiddleware validates Host and Origin headers against loopback and
// any explicitly allowed hosts to mitigate DNS rebinding and cross-origin CSRF.
func HostOriginMiddleware(allowedHosts []string) Middleware {
	allowed := make(map[string]bool, len(allowedHosts))
	for _, h := range allowedHosts {
		if trimmed := strings.TrimSpace(strings.ToLower(h)); trimmed != "" {
			allowed[trimmed] = true
		}
	}

	isAllowedHost := func(hostHeader string) bool {
		hostname := extractHostname(hostHeader)
		if hostname == "" {
			return false
		}
		if IsLoopbackHost(hostname) {
			return true
		}
		return allowed[hostname]
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Host != "" && !isAllowedHost(r.Host) {
				http.Error(w, "Invalid Host header", http.StatusForbidden)
				return
			}
			if origin := r.Header.Get("Origin"); origin != "" {
				u, err := url.Parse(origin)
				if err != nil || u.Host == "" || !isAllowedHost(u.Host) {
					http.Error(w, "Cross-origin request forbidden", http.StatusForbidden)
					return
				}
			}
			next.ServeHTTP(w, r)
		})
	}
}

// BearerAuthMiddleware requires a matching Authorization: Bearer <token> header.
// If token is empty, the middleware is a no-op.
func BearerAuthMiddleware(token string) Middleware {
	expected := []byte(token)
	return func(next http.Handler) http.Handler {
		if len(expected) == 0 {
			return next
		}
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			auth := r.Header.Get("Authorization")
			provided, ok := strings.CutPrefix(auth, "Bearer ")
			if !ok || subtle.ConstantTimeCompare([]byte(provided), expected) != 1 {
				w.Header().Set("WWW-Authenticate", `Bearer realm="search"`)
				http.Error(w, "Unauthorized", http.StatusUnauthorized)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func extractHostname(hostport string) string {
	h := strings.TrimSpace(hostport)
	if h == "" {
		return ""
	}
	if host, _, err := net.SplitHostPort(h); err == nil {
		return strings.ToLower(strings.Trim(host, "[]"))
	}
	return strings.ToLower(strings.Trim(h, "[]"))
}
