// Literal-level duplicate dispositions (the dupscan half of builder
// strict-dupes): ScanDuplicates flags replacements whose distinctive
// literals or exact find also occur in other chunks that no selected
// replacement covers. Some of those candidates are genuine distinct
// code (a shared vocabulary literal, a perf-only copy the patch
// deliberately does not port), and blocking every production build on
// them would teach builders to ignore the scan. Instead each
// uncovered candidate must be either covered by a sharing selected
// replacement (the scan's patched-target disposition) or recorded in
// dupscan-allowlist.json beside the specs with a reason, keyed by
// (spec id, authored path, SHA-256 of the find, candidate chunk
// address). Editing the find, re-addressing the candidate chunk, or
// a new stock copy of the fragment re-triggers the gate. Entries for
// specs outside the current selection are ignored (selections
// legitimately differ between production and trial builds), mirroring
// the anchor allowlist.
package specs

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// DupAllowEntry records one accepted uncovered dupscan candidate.
type DupAllowEntry struct {
	SpecID         string `json:"specId"`
	Path           string `json:"path"`
	FindSHA256     string `json:"findSha256"`
	CandidateChunk string `json:"candidateChunk"`
	Reason         string `json:"reason"`
}

// DupUnallowedWarning is one uncovered dupscan candidate with no
// allowlist entry.
type DupUnallowedWarning struct {
	SpecID           string
	Path             string
	ResolvedPath     string
	Index            int
	CandidateLeaf    string
	CandidateAddress string
	MatchedLiterals  []string
	Exact            bool
}

// LoadDupAllowlist reads dir/dupscan-allowlist.json. present is false
// when the file does not exist; a present-but-malformed file is an
// error.
func LoadDupAllowlist(dir string) ([]DupAllowEntry, bool, error) {
	path := filepath.Join(dir, "dupscan-allowlist.json")
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil, false, nil
	}
	if err != nil {
		return nil, true, err
	}
	var doc struct {
		Entries []DupAllowEntry `json:"entries"`
	}
	dec := json.NewDecoder(strings.NewReader(string(data)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&doc); err != nil {
		return nil, true, fmt.Errorf("%s: %w", path, err)
	}
	seen := map[string]bool{}
	for i := range doc.Entries {
		e := &doc.Entries[i]
		e.FindSHA256 = strings.ToLower(e.FindSHA256)
		key := e.SpecID + "\x00" + e.Path + "\x00" + e.FindSHA256 + "\x00" + e.CandidateChunk
		switch {
		case e.SpecID == "":
			return nil, true, fmt.Errorf("%s: entries[%d]: missing specId", path, i)
		case e.Path == "":
			return nil, true, fmt.Errorf("%s: entries[%d]: missing path", path, i)
		case !isHex64(e.FindSHA256):
			return nil, true, fmt.Errorf("%s: entries[%d]: findSha256 must be 64 hex chars", path, i)
		case e.CandidateChunk == "":
			return nil, true, fmt.Errorf("%s: entries[%d]: missing candidateChunk", path, i)
		case e.Reason == "":
			return nil, true, fmt.Errorf("%s: entries[%d] (%s %s): missing reason", path, i, e.SpecID, e.Path)
		case seen[key]:
			return nil, true, fmt.Errorf("%s: duplicate allowlist entry for %s %s candidate %s", path, e.SpecID, e.Path, e.CandidateChunk)
		}
		seen[key] = true
	}
	return doc.Entries, true, nil
}

// WindowTexts extracts the window-JS leaves of a stock blob map as
// strings (the dupscan input shape).
func WindowTexts(blobs map[string][]byte) map[string]string {
	out := make(map[string]string, len(blobs))
	for p, b := range blobs {
		if IsWindowJS(p) {
			out[p] = string(b)
		}
	}
	return out
}

// PathResolver returns a ScanDuplicates resolver mapping authored
// spec paths to stock leaves via the chunk map; unresolvable paths
// fall back to themselves (Apply remains the authority that reports
// resolution errors).
func PathResolver(blobs map[string][]byte, chunks map[string]string) func(string) string {
	return func(p string) string {
		leaf, err := ResolvePath(p, blobs, chunks)
		if err != nil {
			return p
		}
		return leaf
	}
}

// ChunkAddressOf renders the stable spec-style address of a leaf:
// chunk:<id> via the runtime map when known, else name:<prefix>,
// else the leaf path itself.
func ChunkAddressOf(leaf string, chunks map[string]string) string {
	return chunkAddressOf(leaf, chunks)
}

func dupAllowKey(spec, path, sha, candidate string) string {
	return spec + "\x00" + path + "\x00" + sha + "\x00" + candidate
}

// DupscanUnallowed returns every uncovered dupscan candidate that has
// no allowlist entry, in result order. chunks is the ChunkMap of the
// scanned blobs (candidate addresses are matched under chunk:, name:
// and leaf spellings).
func DupscanUnallowed(results []DupResult, allow []DupAllowEntry, chunks map[string]string) []DupUnallowedWarning {
	allowed := map[string]bool{}
	for _, e := range allow {
		allowed[dupAllowKey(e.SpecID, e.Path, strings.ToLower(e.FindSHA256), e.CandidateChunk)] = true
	}
	var out []DupUnallowedWarning
	for _, r := range results {
		if r.Disposition != "duplicate-found-unpatched" {
			continue
		}
		sha := FindSHA256(r.Find)
		for _, c := range r.Candidates {
			if len(c.CoveredBy) > 0 {
				continue
			}
			addr := chunkAddressOf(c.Chunk, chunks)
			hit := false
			for _, cand := range []string{addr, c.Chunk, nameAddressOf(c.Chunk)} {
				if allowed[dupAllowKey(r.SpecID, r.Path, sha, cand)] {
					hit = true
					break
				}
			}
			if hit {
				continue
			}
			out = append(out, DupUnallowedWarning{
				SpecID: r.SpecID, Path: r.Path, ResolvedPath: r.ResolvedPath, Index: r.Index,
				CandidateLeaf: c.Chunk, CandidateAddress: addr,
				MatchedLiterals: c.MatchedLiterals, Exact: c.Exact,
			})
		}
	}
	return out
}

// PrintDuplicateGateReport writes the compact strict-dupes gate
// summary (used by both builder paths) and returns the number of
// unallowlisted uncovered candidates.
func PrintDuplicateGateReport(out io.Writer, results []DupResult, allow []DupAllowEntry, chunks map[string]string) int {
	unpatched, uncovered := 0, 0
	for _, r := range results {
		if r.Disposition != "duplicate-found-unpatched" {
			continue
		}
		unpatched++
		for _, c := range r.Candidates {
			if len(c.CoveredBy) == 0 {
				uncovered++
			}
		}
	}
	bad := DupscanUnallowed(results, allow, chunks)
	fmt.Fprintf(out, "dupscan gate: %d replacement(s) duplicate-found-unpatched, %d uncovered candidate(s), %d allowlisted, %d unallowlisted\n",
		unpatched, uncovered, uncovered-len(bad), len(bad))
	for _, w := range bad {
		fmt.Fprintf(out, "  DUP-UNALLOWED [%s] %s#%d candidate=%s (%s) exact=%v matched=%s\n",
			w.SpecID, w.Path, w.Index, w.CandidateAddress, w.CandidateLeaf, w.Exact, pyReprList(w.MatchedLiterals))
	}
	return len(bad)
}
