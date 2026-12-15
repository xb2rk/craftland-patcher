package specs

import (
	"fmt"
	"strings"
	"testing"
)

func BenchmarkScanDuplicatesSynthetic(b *testing.B) {
	window := map[string]string{}
	for c := 0; c < 55; c++ {
		text := strings.Repeat(fmt.Sprintf("chunk %d 'distinctive literal %d' filler ", c, c%7), 2000)
		window[fmt.Sprintf("js/chunk%d.js", c)] = text
	}
	spec := &Spec{ID: "bench", Files: []FileEntry{{
		Path: "js/chunk0.js",
		Replacements: []Replacement{
			{Find: "f('distinctive literal 0');g('distinctive literal 1')", Replace: "x", Count: ptrInt(1)},
		},
	}}}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		results, _ := ScanDuplicates([]*Spec{spec}, window, 8, 6, nil)
		if len(results) != 1 {
			b.Fatal("expected one result")
		}
	}
}

func BenchmarkExtractStringLiterals(b *testing.B) {
	find := "fn('a long enough literal', \"another long literal\") + `template ${x} segment here`"
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = ExtractStringLiterals(find, 8)
	}
}

// FuzzExtractStringLiterals asserts the scanner always terminates.
func FuzzExtractStringLiterals(f *testing.F) {
	for _, s := range []string{"", "'", "`${", `\'`, "no quotes", "'unterminated", "`a${b}c`"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		_ = ExtractStringLiterals(s, 8)
	})
}
