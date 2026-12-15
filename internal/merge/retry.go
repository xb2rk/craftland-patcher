package merge

import (
	"os"
	"path/filepath"
	"strings"
	"time"

	"craftland/internal/generation"
	"craftland/internal/scunion"
)

// SameCollection is the StringCollection byte-set comparison; the
// implementation lives in internal/generation (shared with
// isocompile without a cycle). Kept as a merge-local name for the
// existing call sites.
func SameCollection(prev, next []byte) string { return generation.SameCollection(prev, next) }

// The source scanner can reject a speculative merge, never authorize one.
func ChangedLiteralFile(root, prev string, modified []string) string {
	data, err := os.ReadFile(filepath.Join(prev, generation.StringCollectionName))
	if err != nil {
		return ""
	}
	entries, fake, err := scunion.Parse(data)
	if err != nil || fake {
		return ""
	}
	byFile := map[string][]scunion.Entry{}
	for _, e := range entries {
		f := scunion.FileOfPosition(e.Position)
		byFile[f] = append(byFile[f], e)
	}
	for _, rel := range modified {
		if !strings.HasSuffix(rel, ".fcg") || !filepath.IsLocal(rel) {
			continue
		}
		old := byFile[scunion.NormalizeFile(rel)]
		if len(old) == 0 {
			continue
		}
		src, err := os.ReadFile(filepath.Join(root, rel))
		if err != nil {
			continue
		}
		cur := map[string]int{}
		for _, e := range scunion.ExtractSource(src, rel) {
			cur[scunion.Key(e)]++
		}
		for _, e := range old {
			cur[scunion.Key(e)]--
			if cur[scunion.Key(e)] < 0 {
				return rel
			}
		}
	}
	return ""
}

// Limit only a second speculative compiler invocation. The authoritative
// full compiler and first isolated attempt have no deadline here.
const isoRetryLimit = 5 * time.Second

func SkipLargeRetry(graphs int, why string) bool {
	return graphs >= 128 && why == "stringcollection mismatch"
}
