package merge

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"

	"craftland/internal/generation"
	"craftland/internal/scunion"
)

// Only the top-level Collection order may differ. Preserve duplicates,
// exact positions and every other field. Never combine partial collections.
func SameCollection(prev, next []byte) string {
	if bytes.Equal(prev, next) {
		return "exact"
	}
	parse := func(data []byte) map[string]int {
		var obj map[string]json.RawMessage
		if json.Unmarshal(data, &obj) != nil || len(obj) != 1 {
			return nil
		}
		var rows []json.RawMessage
		if json.Unmarshal(obj["Collection"], &rows) != nil || rows == nil {
			return nil
		}
		counts := make(map[string]int, len(rows))
		for _, row := range rows {
			var entry map[string]json.RawMessage
			if json.Unmarshal(row, &entry) != nil || len(entry) != 2 || entry["Position"] == nil || entry["Input"] == nil {
				return nil
			}
			counts[string(row)]++
		}
		return counts
	}
	a, b := parse(prev), parse(next)
	if a == nil || b == nil || len(a) != len(b) {
		return "different"
	}
	for k, n := range a {
		if b[k] != n {
			return "different"
		}
	}
	return "reordered"
}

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
