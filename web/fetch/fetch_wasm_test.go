//go:build js && wasm

package fetch

import (
	"os"
	"strings"
	"testing"
)

// Run by TestHosts in fetch_host_test.go, which serves the dictionaries the
// way a given host does and says where in FETCH_TEST_URL. Alone it skips.
func TestLookups(t *testing.T) {
	base := os.Getenv("FETCH_TEST_URL")
	if base == "" {
		t.Skip("FETCH_TEST_URL not set; run through TestHosts")
	}
	fetch := Dictionaries(base)
	for _, c := range []struct{ db, word, want string }{
		{"gcide", "A", "A \\A\\"},
		{"gcide", "Gripe", `Gripe \Gripe\`},
		{"gcide", "Gastropoda", `Gastropoda`},
		{"wn", "serendipity", `serendipity`},
		{"wn", "apple", `apple`},
	} {
		db, err := fetch(c.db, "dictd/"+c.db+".index.gz", "dictd/"+c.db+".dict.dz")
		if err != nil {
			t.Fatalf("%s: %v", c.db, err)
		}
		got, err := db.Lookup(c.word)
		if err != nil || len(got) == 0 {
			t.Fatalf("%s %q: %q, %v", c.db, c.word, got, err)
		}
		if !strings.Contains(got[0], c.want) {
			t.Errorf("%s %q: entry does not contain %q: %.100q", c.db, c.word, c.want, got[0])
		}
	}
}
