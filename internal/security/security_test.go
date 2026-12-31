package security

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

type mapLookup map[string]bool

func (m mapLookup) Exists(path string) (bool, error) {
	return m[path], nil
}

func TestIndexPathAuthorizer(t *testing.T) {
	dir := t.TempDir()
	allowed := filepath.Join(dir, "allowed.txt")
	secret := filepath.Join(dir, "secret.txt")
	link := filepath.Join(dir, "link-to-secret.txt")

	if err := os.WriteFile(allowed, []byte("ok"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(secret, []byte("nope"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(secret, link); err != nil {
		t.Fatal(err)
	}

	resolvedAllowed, err := filepath.EvalSymlinks(allowed)
	if err != nil {
		t.Fatal(err)
	}

	// Pretend both allowed and the symlink path itself are in the index,
	// while the symlink TARGET (secret.txt) is NOT indexed.
	auth := NewIndexPathAuthorizer(mapLookup{
		resolvedAllowed: true,
		link:            true,
	})

	// Indexed file succeeds
	got, err := auth.Authorize(allowed)
	if err != nil {
		t.Fatalf("expected allowed file, got err: %v", err)
	}
	if got != resolvedAllowed {
		t.Fatalf("got %q, want %q", got, resolvedAllowed)
	}

	// Path traversal to unindexed file is rejected
	traversal := filepath.Join(dir, "sub", "..", "secret.txt")
	if _, err := auth.Authorize(traversal); !errors.Is(err, ErrPathNotAllowed) {
		t.Fatalf("expected ErrPathNotAllowed for traversal, got %v", err)
	}

	// Symlink escape to unindexed target is rejected
	if _, err := auth.Authorize(link); !errors.Is(err, ErrPathNotAllowed) {
		t.Fatalf("expected ErrPathNotAllowed for symlink escape, got %v", err)
	}

	// Missing file returns os.ErrNotExist
	if _, err := auth.Authorize(filepath.Join(dir, "missing.txt")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected os.ErrNotExist for missing file, got %v", err)
	}
}

func TestValidateBindHost(t *testing.T) {
	for _, host := range []string{"127.0.0.1", "localhost", "::1"} {
		if err := ValidateBindHost(host, false); err != nil {
			t.Errorf("expected loopback host %q allowed, got %v", host, err)
		}
	}
	if err := ValidateBindHost("0.0.0.0", false); !errors.Is(err, ErrExternalBindDisabled) {
		t.Errorf("expected ErrExternalBindDisabled for 0.0.0.0, got %v", err)
	}
	if err := ValidateBindHost("0.0.0.0", true); err != nil {
		t.Errorf("expected 0.0.0.0 allowed when allowExternal=true, got %v", err)
	}
}

func TestHostOriginMiddleware(t *testing.T) {
	okHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	h := Chain(okHandler, HostOriginMiddleware([]string{"search.local"}))

	tests := []struct {
		name   string
		host   string
		origin string
		want   int
	}{
		{"loopback host no origin", "127.0.0.1:7979", "", http.StatusOK},
		{"localhost host matching origin", "localhost:7979", "http://localhost:7979", http.StatusOK},
		{"allowed custom host", "search.local:7979", "http://search.local:7979", http.StatusOK},
		{"empty host rejected", "", "", http.StatusForbidden},
		{"invalid host (dns rebinding)", "evil.example.com:7979", "", http.StatusForbidden},
		{"cross-origin csrf", "127.0.0.1:7979", "https://evil.example.com", http.StatusForbidden},
		{"same host different port csrf", "localhost:7979", "http://localhost:3000", http.StatusForbidden},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/api/status", nil)
			req.Host = tt.host
			if tt.origin != "" {
				req.Header.Set("Origin", tt.origin)
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != tt.want {
				t.Errorf("status = %d, want %d", rec.Code, tt.want)
			}
		})
	}
}

func TestIsBinaryContent(t *testing.T) {
	if IsBinaryContent([]byte("plain utf-8 text")) {
		t.Fatal("expected plain text not binary")
	}
	if !IsBinaryContent([]byte{0x00, 0x01, 0x02}) {
		t.Fatal("expected NUL bytes detected as binary")
	}
	// Construct text where a 3-byte UTF-8 rune ("文") straddles byte 512.
	data := append([]byte(string(make([]byte, 511))), []byte("文 trailing text")...)
	for i := 0; i < 511; i++ {
		data[i] = 'a'
	}
	if IsBinaryContent(data) {
		t.Fatal("expected valid UTF-8 text straddling byte 512 not misclassified as binary")
	}
}

func TestBearerAuthEmptyTokenNoop(t *testing.T) {
	okHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	h := BearerAuthMiddleware("")(okHandler)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/status", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("empty token status = %d, want 200", rec.Code)
	}
}

func TestBearerAuthAndSecurityHeaders(t *testing.T) {
	okHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	h := Chain(okHandler, SecurityHeadersMiddleware(), BearerAuthMiddleware("secret-token"))

	// Missing token -> 401 + nosniff
	req := httptest.NewRequest(http.MethodGet, "/api/status", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("missing token status = %d, want 401", rec.Code)
	}
	if rec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatal("missing X-Content-Type-Options: nosniff")
	}

	// Wrong token -> 401
	req = httptest.NewRequest(http.MethodGet, "/api/status", nil)
	req.Header.Set("Authorization", "Bearer wrong")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("wrong token status = %d, want 401", rec.Code)
	}

	// Valid token -> 200
	req = httptest.NewRequest(http.MethodGet, "/api/status", nil)
	req.Header.Set("Authorization", "Bearer secret-token")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("valid token status = %d, want 200", rec.Code)
	}
}
