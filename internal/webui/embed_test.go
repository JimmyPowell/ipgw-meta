package webui

import (
	"bytes"
	"errors"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
)

// Test the actual embedded bytes after the production build. A missing module
// can otherwise look like a successful request because of the SPA fallback.
func TestEmbeddedFrontendModules(t *testing.T) {
	index, err := embeddedDist.ReadFile("dist/index.html")
	if errors.Is(err, fs.ErrNotExist) {
		t.Skip("run npm run build in web first")
	}
	if err != nil {
		t.Fatal(err)
	}
	h := spaFileHandler()
	for _, route := range []string{"/", "/tray"} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, route, nil))
		if w.Code != 200 || !bytes.Equal(w.Body.Bytes(), index) {
			t.Fatalf("unexpected app shell at %s", route)
		}
	}
	refs := regexp.MustCompile(`(?:assets/|\./)([A-Za-z0-9_-]+\.(?:js|css))["']`)
	seen := make(map[string]bool)
	todo := [][]byte{index}
	for len(todo) > 0 {
		file := todo[0]
		todo = todo[1:]
		for _, m := range refs.FindAllSubmatch(file, -1) {
			name := string(m[1])
			if seen[name] {
				continue
			}
			seen[name] = true
			target := "/assets/" + name
			want, err := embeddedDist.ReadFile("dist" + target)
			if err != nil {
				t.Fatal(err)
			}
			w := httptest.NewRecorder()
			h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, target, nil))
			mime := w.Header().Get("Content-Type")
			if w.Code != 200 || !bytes.Equal(w.Body.Bytes(), want) || len(want) == 0 {
				t.Fatalf("missing or incorrect asset %s", target)
			}
			if strings.HasSuffix(name, ".js") {
				if !strings.Contains(mime, "javascript") {
					t.Fatalf("%s served as %s", target, mime)
				}
				todo = append(todo, want)
			} else if !strings.HasPrefix(mime, "text/css") {
				t.Fatalf("%s served as %s", target, mime)
			}
		}
	}
	if len(seen) == 0 {
		t.Fatal("no built assets referenced by app shell")
	}
}
