package loader

import (
	"fmt"
	"sort"
	"strings"

	"craftland/internal/asar"
	"craftland/internal/specs"
)

// GenerateSyntheticStock builds a minimal synthetic stock asar from a
// specs directory: every leaf referenced by the specs gets content
// made of its replacement `find` strings (each repeated `count`
// times, separated by unique synthetic markers), so applying the
// specs with the real builder succeeds by construction. This lets CI
// exercise the builder + extracted-reading harnesses without the
// proprietary stock app.asar. It is a plumbing smoke, not an anchor
// check against the real stock (only the full verify can prove that).
//
// Construction simulates cumulative application per leaf in spec
// order; if a later find already occurs the expected number of times
// in the simulated text, no new copy is appended. replace_file
// entries are unsupported (there are none in the production set).
func GenerateSyntheticStock(specsDir string) ([]byte, error) {
	all, err := specs.LoadSpecs(specsDir)
	if err != nil {
		return nil, err
	}
	type leafSeq struct {
		specID  string
		find    string
		replace string
		count   int
	}
	leaves := map[string][]leafSeq{}
	var leafOrder []string
	for _, spec := range all {
		for _, entry := range spec.Files {
			if entry.ReplaceFile != nil {
				return nil, fmt.Errorf("synthetic stock: unsupported replace_file in spec %s (%s)", spec.ID, entry.Path)
			}
			if _, ok := leaves[entry.Path]; !ok {
				leafOrder = append(leafOrder, entry.Path)
			}
			for _, r := range entry.Replacements {
				leaves[entry.Path] = append(leaves[entry.Path], leafSeq{spec.ID, r.Find, r.Replace, r.CountOrDefault()})
			}
		}
	}
	sort.Strings(leafOrder)

	blobs := map[string][]byte{}
	for _, path := range leafOrder {
		stock, current := "", ""
		for idx, seq := range leaves[path] {
			expected := seq.count
			have := strings.Count(current, seq.find)
			if have > expected {
				return nil, fmt.Errorf("synthetic stock %s: spec %s replacement %d find occurs %d times (want %d) before application", path, seq.specID, idx, have, expected)
			}
			for k := have; k < expected; k++ {
				sep := fmt.Sprintf("\n/*__synthetic_stock_sep_%s_%d_%d__*/\n", path, idx, k)
				if strings.Contains(seq.find, sep) || strings.Contains(seq.replace, sep) {
					return nil, fmt.Errorf("synthetic stock %s: separator collision at replacement %d", path, idx)
				}
				stock += sep + seq.find
				current += sep + seq.find
			}
			if c := strings.Count(current, seq.find); c != expected {
				return nil, fmt.Errorf("synthetic stock %s: spec %s replacement %d count %d != expected %d after construction", path, seq.specID, idx, c, expected)
			}
			current = strings.Replace(current, seq.find, seq.replace, expected)
		}
		_ = current
		blobs[path] = []byte(stock)
	}

	// Header tree mirroring the leaf paths.
	rootFiles := asar.NewObject()
	for _, p := range leafOrder {
		parts := strings.Split(p, "/")
		node := rootFiles
		for _, dir := range parts[:len(parts)-1] {
			child, ok := node.Get(dir).(*asar.Object)
			if !ok {
				child = asar.NewObject()
				child.Set("files", asar.NewObject())
				node.Set(dir, child)
			}
			node = child.Get("files").(*asar.Object)
		}
		leaf := asar.NewObject()
		leaf.Set("size", nil)
		leaf.Set("offset", "0")
		node.Set(parts[len(parts)-1], leaf)
	}
	header := asar.NewObject()
	header.Set("files", rootFiles)
	return asar.Build(header, leafOrder, blobs, nil)
}
