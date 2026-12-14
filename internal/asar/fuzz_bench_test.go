package asar

import (
	"bytes"
	"testing"
)

// FuzzParse asserts Parse/Extract/Build never panic on arbitrary or
// mutated inputs (the stock header is untrusted-shaped data).
func FuzzParse(f *testing.F) {
	seed, _ := makeFakeAsar()
	f.Add(seed)
	f.Add([]byte{})
	f.Add([]byte{0, 0, 0, 0})
	f.Fuzz(func(t *testing.T, data []byte) {
		p, err := Parse(data)
		if err != nil {
			return
		}
		blobs, err := p.ExtractBlobs(data)
		if err != nil {
			t.Fatalf("extract after successful parse: %v", err)
		}
		if _, err := Build(p.Header, p.Order, blobs, nil); err != nil {
			t.Fatalf("build after successful parse+extract: %v", err)
		}
	})
}

func BenchmarkBuildFakeAsar(b *testing.B) {
	data, _ := makeFakeAsar()
	p, err := Parse(data)
	if err != nil {
		b.Fatal(err)
	}
	blobs, err := p.ExtractBlobs(data)
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		out, err := Build(p.Header, p.Order, blobs, nil)
		if err != nil {
			b.Fatal(err)
		}
		if !bytes.Equal(out, data) {
			b.Fatal("rebuild differs from stock")
		}
	}
}

func BenchmarkParseFakeAsar(b *testing.B) {
	data, _ := makeFakeAsar()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if _, err := Parse(data); err != nil {
			b.Fatal(err)
		}
	}
}
