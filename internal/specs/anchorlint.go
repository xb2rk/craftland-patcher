// Anchor lint (builder B7): short replacement anchors are fragile
// because a Studio update can silently re-point them at a different
// copy of a repeated code fragment. Apply already enforces the exact
// occurrence count inside the resolved target chunk, but that proves
// nothing about other chunks or renamed-local copies. The lint
// therefore fails (in strict mode) on any find shorter than
// AnchorLintMinLen runes that is not explicitly allowlisted with a
// reason in anchor-allowlist.json beside the specs. Allowlist entries
// are keyed by (spec id, authored path, SHA-256 of the find text), so
// editing a grandfathered anchor invalidates its entry and re-triggers
// the lint instead of silently inheriting the blessing.
package specs

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// AnchorLintMinLen is the default minimum find length (in runes) for
// the B7 anchor lint.
const AnchorLintMinLen = 40

// AnchorAllowEntry grandfathers one short find. Reason is required:
// an unexplained exemption is exactly the silent risk the lint exists
// to surface.
type AnchorAllowEntry struct {
	SpecID     string `json:"specId"`
	Path       string `json:"path"`
	FindSHA256 string `json:"findSha256"`
	Reason     string `json:"reason"`
}

// AnchorIssue is one short find with no matching allowlist entry.
type AnchorIssue struct {
	SpecID     string
	Path       string
	Index      int
	Length     int
	FindSHA256 string
	Find       string
}

// FindSHA256 returns the hex SHA-256 of a find text, the identity an
// allowlist entry binds to.
func FindSHA256(find string) string {
	sum := sha256.Sum256([]byte(find))
	return hex.EncodeToString(sum[:])
}

// LoadAnchorAllowlist reads dir/anchor-allowlist.json. present is
// false when the file does not exist (callers then lint in warn-only
// mode); a present-but-malformed file is an error.
func LoadAnchorAllowlist(dir string) ([]AnchorAllowEntry, bool, error) {
	path := filepath.Join(dir, "anchor-allowlist.json")
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil, false, nil
	}
	if err != nil {
		return nil, true, err
	}
	var doc struct {
		Entries []AnchorAllowEntry `json:"entries"`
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
		key := e.SpecID + "\x00" + e.Path + "\x00" + e.FindSHA256
		switch {
		case e.SpecID == "":
			return nil, true, fmt.Errorf("%s: entries[%d]: missing specId", path, i)
		case e.Path == "":
			return nil, true, fmt.Errorf("%s: entries[%d]: missing path", path, i)
		case !isHex64(e.FindSHA256):
			return nil, true, fmt.Errorf("%s: entries[%d]: findSha256 must be 64 hex chars", path, i)
		case e.Reason == "":
			return nil, true, fmt.Errorf("%s: entries[%d] (%s %s): missing reason", path, i, e.SpecID, e.Path)
		case seen[key]:
			return nil, true, fmt.Errorf("%s: duplicate allowlist entry for %s %s", path, e.SpecID, e.Path)
		}
		seen[key] = true
	}
	return doc.Entries, true, nil
}

func isHex64(s string) bool {
	if len(s) != 64 {
		return false
	}
	for _, c := range s {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}

// CountShortAnchors counts replacements with find shorter than minLen
// runes in the selected specs.
func CountShortAnchors(selected []*Spec, minLen int) int {
	n := 0
	for _, spec := range selected {
		for _, entry := range spec.Files {
			for _, r := range entry.Replacements {
				if len([]rune(r.Find)) < minLen {
					n++
				}
			}
		}
	}
	return n
}

// LintAnchors returns every short find that has no allowlist entry,
// in spec/file/index order (deterministic for reports and tests).
func LintAnchors(selected []*Spec, allow []AnchorAllowEntry, minLen int) []AnchorIssue {
	allowed := map[string]bool{}
	for _, e := range allow {
		allowed[e.SpecID+"\x00"+e.Path+"\x00"+strings.ToLower(e.FindSHA256)] = true
	}
	var issues []AnchorIssue
	for _, spec := range selected {
		for _, entry := range spec.Files {
			for idx, r := range entry.Replacements {
				n := len([]rune(r.Find))
				if n >= minLen {
					continue
				}
				sha := FindSHA256(r.Find)
				if allowed[spec.ID+"\x00"+entry.Path+"\x00"+sha] {
					continue
				}
				issues = append(issues, AnchorIssue{
					SpecID: spec.ID, Path: entry.Path, Index: idx,
					Length: n, FindSHA256: sha, Find: r.Find,
				})
			}
		}
	}
	return issues
}

// PrintAnchorLintReport writes the B7 report and returns the number
// of unallowlisted short finds.
func PrintAnchorLintReport(out io.Writer, selected []*Spec, allow []AnchorAllowEntry, minLen int) int {
	shorts := CountShortAnchors(selected, minLen)
	issues := LintAnchors(selected, allow, minLen)
	fmt.Fprintf(out, "anchor lint: %d find(s) < %d chars, %d allowlisted, %d unallowlisted\n",
		shorts, minLen, shorts-len(issues), len(issues))
	for _, is := range issues {
		preview := is.Find
		if r := []rune(preview); len(r) > 60 {
			preview = string(r[:60]) + "..."
		}
		fmt.Fprintf(out, "  SHORT-UNALLOWED [%s] %s#%d len=%d sha256=%s find=%q\n",
			is.SpecID, is.Path, is.Index, is.Length, is.FindSHA256[:12], preview)
	}
	return len(issues)
}

// SortAnchorAllowEntries orders entries deterministically (spec,
// path, hash) for stable generated files.
func SortAnchorAllowEntries(entries []AnchorAllowEntry) {
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].SpecID != entries[j].SpecID {
			return entries[i].SpecID < entries[j].SpecID
		}
		if entries[i].Path != entries[j].Path {
			return entries[i].Path < entries[j].Path
		}
		return entries[i].FindSHA256 < entries[j].FindSHA256
	})
}
