//go:build !js

package fetch

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// hosts mimic the two servers the demo meets. Pages honors Range with a 206.
// itch answers a ranged request with a 500 and a small HTML page, and
// serves .gz and .dz with Content-Encoding: gzip, so the browser hands over
// the inflated bytes.
func hosts(dir string) map[string]http.Handler {
	pages := http.StripPrefix("/data/", http.FileServer(http.Dir(dir)))
	itch := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Range") != "" {
			w.Header().Set("Content-Type", "text/html")
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte("<html>An error occurred while processing your request</html>")) //nolint:errcheck // a test server
			return
		}
		b, err := os.ReadFile(filepath.Join(dir, filepath.Base(filepath.Dir(r.URL.Path)), filepath.Base(r.URL.Path))) //nolint:gosec // a test fixture dir
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Encoding", "gzip")
		w.Header().Set("Content-Type", "application/octet-stream")
		_, _ = w.Write(b) //nolint:errcheck,gosec // a test server, fixed files
	})
	return map[string]http.Handler{"pages-206": pages, "itch-500": itch}
}

// TestHosts builds this package's js/wasm test, runs it under Node against
// each mimic host, and so exercises the real fetch and dictdb code.
func TestHosts(t *testing.T) {
	if testing.Short() {
		t.Skip("short")
	}
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not installed")
	}
	goroot, err := exec.Command("go", "env", "GOROOT").Output()
	if err != nil {
		t.Skip("no go toolchain")
	}
	root := filepath.Join(strings.TrimSpace(string(goroot)), "lib", "wasm", "go_js_wasm_exec")
	if _, err := os.Stat(root); err != nil {
		t.Skip("no go_js_wasm_exec")
	}
	_ = node
	dir, err := filepath.Abs("../../data")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "dictd", "gcide.dict.dz")); err != nil {
		t.Skip(err)
	}
	bin := filepath.Join(t.TempDir(), "fetch.test")
	build := exec.Command("go", "test", "-c", "-o", bin, ".") //nolint:gosec // fixed arguments
	build.Env = append(os.Environ(), "GOOS=js", "GOARCH=wasm", "CGO_ENABLED=0")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	for name, h := range hosts(dir) {
		t.Run(name, func(t *testing.T) {
			srv := httptest.NewServer(http.StripPrefix("", h))
			defer srv.Close()
			// the handlers expect /data/ in front, as the page asks for it
			cmd := exec.Command(root, bin, "-test.run=TestLookups", "-test.v") //nolint:gosec // a binary this test built
			cmd.Env = append(os.Environ(), "FETCH_TEST_URL="+srv.URL+"/data/")
			var out bytes.Buffer
			cmd.Stdout, cmd.Stderr = &out, &out
			done := make(chan error, 1)
			go func() { done <- cmd.Run() }()
			select {
			case err := <-done:
				if err != nil || strings.Contains(out.String(), "SKIP") {
					t.Fatalf("%v\n%s", err, out.String())
				}
			case <-time.After(3 * time.Minute):
				_ = cmd.Process.Kill() //nolint:errcheck // already timed out
				t.Fatalf("timed out\n%s", out.String())
			}
		})
	}
}
