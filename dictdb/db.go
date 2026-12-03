package dictdb

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"fmt"
	"io"
	"sort"
	"strings"
)

// b64 is the alphabet dictd uses for the offsets and lengths in an .index
// file. It looks like base64 but encodes a plain big-endian number, not a byte
// stream, so it needs its own decoder.
const b64 = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/"

var b64val [256]int8

func init() {
	for i := range b64val {
		b64val[i] = -1
	}
	for i := 0; i < len(b64); i++ {
		b64val[b64[i]] = int8(i)
	}
}

func decodeB64(s string) (int64, error) {
	if s == "" {
		return 0, fmt.Errorf("empty number")
	}
	var n int64
	for i := 0; i < len(s); i++ {
		v := b64val[s[i]]
		if v < 0 {
			return 0, fmt.Errorf("invalid digit %q", s[i])
		}
		n = n<<6 | int64(v)
	}
	return n, nil
}

type entry struct {
	word   string // lower-cased headword, for matching
	orig   string // the headword as the index spells it
	offset int64
	length int64
}

// DB is one dictionary: an index of headwords over a dictzip body.
type DB struct {
	name    string // short id, e.g. "gcide"
	title   string // human-readable, from the 00databaseshort entry
	entries []entry
	z       body
}

// Name returns the short id of the dictionary.
func (d *DB) Name() string { return d.name }

// Title returns its human-readable name.
func (d *DB) Title() string { return d.title }

// ReaderAtSizer is what a dictionary body must provide: random access and a
// known size. Both an *os.File and a bytes.Reader over embedded data qualify.
type ReaderAtSizer interface {
	io.ReaderAt
}

// body is a dictionary's text, addressed by uncompressed offset.
type body interface {
	get(off, length int64) ([]byte, error)
}

// plain is a body that is not compressed at all.
type plain struct{ r io.ReaderAt }

func (p plain) get(off, length int64) ([]byte, error) {
	if off < 0 || length < 0 {
		return nil, fmt.Errorf("dict: negative offset or length")
	}
	b := make([]byte, length)
	n, err := p.r.ReadAt(b, off)
	if n == 0 && err != nil && length > 0 {
		return nil, err
	}
	return b[:n], nil
}

// openBody picks the reader for a body: dictzip when it starts with the gzip
// magic, plain text otherwise. A host that serves a .dz with Content-Encoding:
// gzip has the browser inflate it before anyone sees it, and what arrives is
// the .dict itself.
func openBody(r io.ReaderAt) (body, error) {
	var magic [2]byte
	n, err := r.ReadAt(magic[:], 0)
	if n == 2 && magic != [2]byte{0x1f, 0x8b} {
		return plain{r}, nil
	}
	if n < 2 && err != nil {
		return nil, fmt.Errorf("dict: short file: %w", err)
	}
	return newDictzip(r)
}

// Open builds a DB from the contents of a .index file and a .dict.dz body.
func Open(name string, index io.Reader, data io.ReaderAt) (*DB, error) {
	z, err := openBody(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	db := &DB{name: name, z: z}

	sc := bufio.NewScanner(index)
	sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	for sc.Scan() {
		line := sc.Text()
		f := strings.Split(line, "\t")
		if len(f) < 3 {
			continue
		}
		off, err1 := decodeB64(f[1])
		length, err2 := decodeB64(f[2])
		if err1 != nil || err2 != nil {
			continue
		}
		// Entries beginning 00database are dictd's own metadata, not words.
		if strings.HasPrefix(f[0], "00database") {
			if f[0] == "00databaseshort" {
				if b, err := z.get(off, length); err == nil {
					db.title = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(string(b)), "00databaseshort"))
				}
			}
			continue
		}
		db.entries = append(db.entries, entry{strings.ToLower(f[0]), f[0], off, length})
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("%s index: %w", name, err)
	}
	if len(db.entries) == 0 {
		return nil, fmt.Errorf("%s: index holds no entries", name)
	}

	// dictd sorts its index with a collation this code does not reproduce, so
	// re-sort on the lower-cased headword to make binary search valid.
	sort.SliceStable(db.entries, func(i, j int) bool { return db.entries[i].word < db.entries[j].word })
	if db.title == "" {
		db.title = name
	}
	return db, nil
}

// Len reports how many headwords the dictionary holds.
func (d *DB) Len() int { return len(d.entries) }

// Lookup returns every definition filed under exactly this headword, matched
// without regard to case. A word can have several, so all are returned.
func (d *DB) Lookup(word string) ([]string, error) {
	w := strings.ToLower(word)
	i := sort.Search(len(d.entries), func(i int) bool { return d.entries[i].word >= w })

	var hits []entry
	for ; i < len(d.entries) && d.entries[i].word == w; i++ {
		hits = append(hits, d.entries[i])
	}
	// GCIDE files entries for other words under lower-case "a", "gripe" and
	// the like. Folding case made those lead for "A" and "Gripe", so the
	// entries spelled as asked for go first.
	sort.SliceStable(hits, func(a, b int) bool { return hits[a].orig == word && hits[b].orig != word })

	var out []string
	for _, e := range hits {
		b, err := d.z.get(e.offset, e.length)
		if err != nil {
			return nil, err
		}
		out = append(out, string(bytes.TrimRight(b, "\n")))
	}
	return out, nil
}

// Has reports whether the headword is present, without decompressing.
func (d *DB) Has(word string) bool {
	w := strings.ToLower(word)
	i := sort.Search(len(d.entries), func(i int) bool { return d.entries[i].word >= w })
	return i < len(d.entries) && d.entries[i].word == w
}

// IndexReader reads a downloaded .index, which is gzipped unless the host
// (or the browser, on one that sends Content-Encoding: gzip) has already
// inflated it. The gzip magic tells which.
func IndexReader(b []byte) (io.Reader, error) {
	if len(b) >= 2 && b[0] == 0x1f && b[1] == 0x8b {
		return gzip.NewReader(bytes.NewReader(b))
	}
	return bytes.NewReader(b), nil
}
