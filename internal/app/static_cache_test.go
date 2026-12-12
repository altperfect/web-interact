package app

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A page that is served from cache cannot notice a redeploy, and the bundle it
// references keeps working because the old files stay behind in the image. The
// index therefore has to be revalidated on every visit, while the hashed
// bundles it names may be cached forever.
func TestServeStaticCachePolicy(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "assets"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "index.html"), []byte("<!doctype html><title>console</title>"), 0o644); err != nil {
		t.Fatal(err)
	}
	bundle := filepath.Join(root, "assets", "app-abc123.js")
	if err := os.WriteFile(bundle, []byte("console.log(1)"), 0o644); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name string
		path string
		want string
	}{
		{"console page", "/", "no-cache"},
		{"client route falls back to the index", "/share/slug/id", "no-cache"},
		// http.ServeFile answers a literal index.html with a redirect to "/",
		// which is served with the same no-cache policy.
		{"explicit index", "/index.html", "location"},
		{"hashed bundle", "/assets/app-abc123.js", "immutable"},
	}

	a := &App{cfg: Config{StaticDir: root}}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			a.serveStatic(rec, httptest.NewRequest(http.MethodGet, tc.path, nil))
			if tc.want == "location" {
				if rec.Code != http.StatusMovedPermanently || rec.Header().Get("Location") != "./" {
					t.Fatalf("status = %d location = %q, want 301 to ./", rec.Code, rec.Header().Get("Location"))
				}
				return
			}
			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, want 200", rec.Code)
			}
			cache := rec.Header().Get("Cache-Control")
			if !strings.Contains(cache, tc.want) {
				t.Fatalf("Cache-Control = %q, want it to contain %q", cache, tc.want)
			}
		})
	}
}
