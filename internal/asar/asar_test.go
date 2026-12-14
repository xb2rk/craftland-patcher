package asar

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"strings"
	"testing"
)

// makeFakeAsar hand-builds a small asar (header JSON + 3 files) without
// going through Build, mirroring the Python test helper: it pins the
// on-disk format independently of the implementation.
func makeFakeAsar(t *testing.T) ([]byte, map[string][]byte) {
	t.Helper()
	a := []byte("alpha ANCHOR omega\n" + strings.Repeat("padding-line\n", 200))
	b := []byte(strings.Repeat("function x(){return 'ANCHOR';}\n", 80))
	c := bytes.Repeat([]byte{0, 1, 2, 3, 4, 5, 6, 7}, 384)
	header := fmt.Sprintf(
		`{"files":{"a.txt":{"size":%d,"offset":"0"},`+
			`"js":{"files":{"b.js":{"size":%d,"offset":"%d"}}},`+
			`"c.bin":{"size":%d,"offset":"%d"}}}`,
		len(a), len(b), len(a), len(c), len(a)+len(b))
	js := []byte(header)
	aligned := align4(len(js))
	var pickle [16]byte
	binary.LittleEndian.PutUint32(pickle[0:4], 4)
	binary.LittleEndian.PutUint32(pickle[4:8], uint32(8+aligned))
	binary.LittleEndian.PutUint32(pickle[8:12], uint32(aligned+4))
	binary.LittleEndian.PutUint32(pickle[12:16], uint32(len(js)))
	out := append([]byte{}, pickle[:]...)
	out = append(out, js...)
	out = append(out, make([]byte, aligned-len(js))...)
	out = append(out, a...)
	out = append(out, b...)
	out = append(out, c...)
	return out, map[string][]byte{"a.txt": a, "js/b.js": b, "c.bin": c}
}

func TestParseAndUnchangedRepack(t *testing.T) {
	data, blobs := makeFakeAsar(t)
	p, err := Parse(data)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	got, err := p.ExtractBlobs(data)
	if err != nil {
		t.Fatalf("ExtractBlobs: %v", err)
	}
	for path, want := range blobs {
		if !bytes.Equal(got[path], want) {
			t.Fatalf("blob %s mismatch after extract", path)
		}
	}
	ok, err := VerifyUnchanged(data)
	if err != nil || !ok {
		t.Fatalf("VerifyUnchanged = %v, %v; want true, nil", ok, err)
	}
}

func TestBuildWithReplacementIntegrityOnlyOnReplaced(t *testing.T) {
	data, blobs := makeFakeAsar(t)
	p, err := Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	newB, err := ApplyTextReplacements(blobs["js/b.js"], []TextReplacement{
		{Find: "return 'ANCHOR'", Replace: "return 'PATCHED'", Count: 80},
	})
	if err != nil {
		t.Fatalf("ApplyTextReplacements: %v", err)
	}
	out, err := Build(p.Header, p.Order, blobs, map[string][]byte{"js/b.js": newB})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	p2, err := Parse(out)
	if err != nil {
		t.Fatalf("reparse: %v", err)
	}
	got, err := p2.ExtractBlobs(out)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got["js/b.js"], newB) {
		t.Fatal("replaced leaf mismatch")
	}
	if !bytes.Equal(got["a.txt"], blobs["a.txt"]) || !bytes.Equal(got["c.bin"], blobs["c.bin"]) {
		t.Fatal("unreplaced leaf changed")
	}
	if !p2.Leaves["js/b.js"].Has("integrity") {
		t.Fatal("replaced leaf must carry integrity")
	}
	integ := p2.Leaves["js/b.js"].Get("integrity").(*Object)
	sum := sha256.Sum256(newB)
	if integ.Get("hash") != hex.EncodeToString(sum[:]) {
		t.Fatalf("integrity hash = %v, want %x", integ.Get("hash"), sum)
	}
	if integ.Get("algorithm") != "SHA256" {
		t.Fatalf("integrity algorithm = %v", integ.Get("algorithm"))
	}
	for _, path := range []string{"a.txt", "c.bin"} {
		if p2.Leaves[path].Has("integrity") {
			t.Fatalf("%s must not gain integrity", path)
		}
	}
	// Header must not have been mutated by Build.
	if p.Leaves["js/b.js"].Has("integrity") {
		t.Fatal("Build mutated its input header")
	}
}

func TestApplyTextReplacementsRules(t *testing.T) {
	data := []byte("alpha ANCHOR omega ANCHOR\n")
	out, err := ApplyTextReplacements(data, []TextReplacement{{Find: "ANCHOR", Replace: "PATCHED"}})
	// Default count 1 but there are 2 occurrences: must refuse.
	if err == nil {
		t.Fatalf("expected count mismatch, got %q", out)
	}
	out, err = ApplyTextReplacements(data, []TextReplacement{{Find: "ANCHOR", Replace: "PATCHED", Count: 2}})
	if err != nil {
		t.Fatal(err)
	}
	if string(out) != "alpha PATCHED omega PATCHED\n" {
		t.Fatalf("unexpected output %q", out)
	}
	if _, err := ApplyTextReplacements(data, []TextReplacement{{Find: "", Replace: "x"}}); err == nil {
		t.Fatal("empty find must be rejected")
	}
	// Cumulative application: the second rule sees the first rule's text.
	out, err = ApplyTextReplacements([]byte("a b"), []TextReplacement{
		{Find: "a", Replace: "b"},
		{Find: "b b", Replace: "c"},
	})
	if err != nil || string(out) != "c" {
		t.Fatalf("cumulative = %q, %v", out, err)
	}
}

// TestParseZeroSizeLeafAtSharedOffset pins the stable-sort behaviour:
// a zero-size leaf sharing its offset with the next leaf must still
// produce a contiguous layout (Python sorted() is stable).
func TestParseZeroSizeLeafAtSharedOffset(t *testing.T) {
	b := []byte("hello")
	header := fmt.Sprintf(`{"files":{"empty.txt":{"size":0,"offset":"0"},`+
		`"b.txt":{"size":%d,"offset":"0"},`+
		`"c.txt":{"size":2,"offset":"%d"}}}`, len(b), len(b))
	js := []byte(header)
	aligned := align4(len(js))
	var pickle [16]byte
	binary.LittleEndian.PutUint32(pickle[0:4], 4)
	binary.LittleEndian.PutUint32(pickle[4:8], uint32(8+aligned))
	binary.LittleEndian.PutUint32(pickle[8:12], uint32(aligned+4))
	binary.LittleEndian.PutUint32(pickle[12:16], uint32(len(js)))
	data := append([]byte{}, pickle[:]...)
	data = append(data, js...)
	data = append(data, make([]byte, aligned-len(js))...)
	data = append(data, b...)
	data = append(data, []byte("xy")...)
	p, err := Parse(data)
	if err != nil {
		t.Fatalf("zero-size leaf at shared offset must parse: %v", err)
	}
	if len(p.Order) != 3 || p.Order[0] != "empty.txt" {
		t.Fatalf("order = %v, want empty.txt first", p.Order)
	}
	ok, err := VerifyUnchanged(data)
	if err != nil || !ok {
		t.Fatalf("VerifyUnchanged = %v, %v", ok, err)
	}
}

func TestParseRejectsTruncatedAndGapped(t *testing.T) {
	data, _ := makeFakeAsar(t)
	if _, err := Parse(data[:20]); err == nil {
		t.Fatal("truncated header must be rejected")
	}
	if _, err := Parse([]byte("short")); err == nil {
		t.Fatal("tiny input must be rejected")
	}
	// Shift one leaf offset by editing the header JSON in place with an
	// equal-length header (replace offset digits, keep length).
	gapped := bytes.Replace(data, []byte(`"offset":"0"`), []byte(`"offset":"4"`), 1)
	if bytes.Equal(gapped, data) {
		t.Fatal("test setup failed to rewrite offset")
	}
	if _, err := Parse(gapped); err == nil {
		t.Fatal("non-contiguous layout must be rejected")
	}
}
