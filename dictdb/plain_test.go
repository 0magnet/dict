package dictdb_test

import (
	"bytes"
	"compress/gzip"
	"io"
	"os"
	"testing"

	"github.com/0magnet/dict/dictdb"
)

// A host that serves .dz and .index.gz with Content-Encoding: gzip has the
// browser hand over the inflated bytes. Both forms must open the same way.
func TestOpenSniffsGzip(t *testing.T) {
	dz, err := os.ReadFile("../data/dictd/elements.dict.dz")
	if err != nil {
		t.Skip(err)
	}
	idx, err := os.ReadFile("../data/dictd/elements.index.gz")
	if err != nil {
		t.Skip(err)
	}
	inflate := func(b []byte) []byte {
		zr, err := gzip.NewReader(bytes.NewReader(b))
		if err != nil {
			t.Fatal(err)
		}
		out, err := io.ReadAll(zr)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	open := func(index, body []byte) *dictdb.DB {
		r, err := dictdb.IndexReader(index)
		if err != nil {
			t.Fatal(err)
		}
		db, err := dictdb.Open("elements", r, bytes.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		return db
	}
	want := open(idx, dz)
	got := open(inflate(idx), inflate(dz))
	if want.Len() != got.Len() || want.Len() < 10 {
		t.Fatalf("entries: dictzip %d, plain %d", want.Len(), got.Len())
	}
	for _, w := range []string{"hydrogen", "iron", "gold"} {
		a, aerr := want.Lookup(w)
		b, berr := got.Lookup(w)
		if aerr != nil || berr != nil || len(a) == 0 || len(a) != len(b) || a[0] != b[0] {
			t.Errorf("%s: dictzip %q (%v), plain %q (%v)", w, a, aerr, b, berr)
		}
	}
}
