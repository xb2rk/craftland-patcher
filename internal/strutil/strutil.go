// Package strutil holds small string/map micro-helpers shared by
// several packages (cli, ops, accept, and future callers) that were
// previously copied verbatim into each package. It is a stdlib-only
// leaf package: it imports nothing from craftland/internal, so any
// package may import it without creating an import cycle.
//
// Helpers move here only when every former copy is semantically
// identical; near-duplicates with deliberately different behaviour
// (for example the Python-repr formatters in specs, analyze, audit
// and loader, whose escaping rules differ) stay local to their
// packages rather than being forced into one shared variant.
package strutil

import (
	"sort"
	"strings"
)

// FirstLine returns s up to (but not including) the first newline,
// or s unchanged when it contains no newline.
func FirstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}

// SortedKeys returns the keys of m sorted in ascending order. The
// result is non-nil even when m is empty.
func SortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// TruncateStr caps s at n bytes for log/detail fields (v1 serve.go
// helper, ported for the delegate-direct args record).
func TruncateStr(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}

// Round1 rounds f to one decimal for log/detail fields.
func Round1(f float64) float64 {
	return float64(int(f*10+0.5)) / 10
}
