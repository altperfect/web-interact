package app

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A host under the capture zone is a capture surface, not the console. A name
// that names no webhook — an extra label the wildcard certificate cannot cover,
// or the zone apex — has to answer plainly; handing back the console is how a
// developer testing a callback ends up staring at the admin UI and wondering
// whose bug it is.
func TestZoneHostNeverServesTheConsole(t *testing.T) {
	root := t.TempDir()
	index := []byte("<!doctype html><title>console</title>")
	if err := os.WriteFile(filepath.Join(root, "index.html"), index, 0o644); err != nil {
		t.Fatal(err)
	}
	app := New(Config{DNSZone: "oob.altperfect.com", StaticDir: root}, nil)

	cases := []struct {
		name        string
		host        string
		wantStatus  int
		wantConsole bool
	}{
		{"two labels deep", "web.zenith-satellite-yq.oob.altperfect.com", http.StatusNotFound, false},
		{"the zone apex", "oob.altperfect.com", http.StatusNotFound, false},
		{"the console host", "webhooks.altperfect.com", http.StatusOK, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req.Host = tc.host
			app.ServeHTTP(rec, req)

			if rec.Code != tc.wantStatus {
				t.Fatalf("%s: status %d want %d (body %q)", tc.host, rec.Code, tc.wantStatus, rec.Body.String())
			}
			if got := strings.Contains(rec.Body.String(), "<!doctype html"); got != tc.wantConsole {
				t.Fatalf("%s: console html served = %v want %v (body %q)", tc.host, got, tc.wantConsole, rec.Body.String())
			}
			// A refusal must not pretend to be the callback answer: a 404 that
			// says "ok" tells the caller their payload landed.
			if !tc.wantConsole && rec.Body.String() != "error\n" {
				t.Fatalf("%s: refusal body = %q want %q", tc.host, rec.Body.String(), "error\n")
			}
		})
	}
}
