package wrapper

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"craftland/internal/gen"
	"craftland/internal/generation"
)

// merge: remaining merge-gate helpers — mergeEligibility (the v1 run()
// MERGE-eligibility switch, design 2.2 M1-M5), the contract-normalization
// gate helpers and diffHashes. Ported from wrapper/serve.go +
// main.go (v1); mechanically split out of the original merge.go monolith
// (tryMergeServe/mergeFromIso moved to mergeiso.go, manifest/blob/index
// helpers to manifest.go), bodies v1-verbatim.

// ---------- merge eligibility (v1 run() switch, pure) ----------

// mergeEligibility evaluates the v1 MERGE-eligibility switch (design
// 2.2 M1-M5) in order. On failure it returns the exact v1 reason
// (merge:*) and ok=false; ok=true means tryMergeServe may run.
func mergeEligibility(inv Invocation, in *GateInput, prevDir string, hasPrev, bad bool) (string, bool) {
	if hasPrev {
		if prev, ok := loadMeta(prevDir); ok && prev.GraphSeal != "" {
			return "merge:graph-only", false
		}
	}
	switch {
	case !hasPrev:
		return "merge:no-prev", false
	case symbolBad(filepath.Join(prevDir, generation.EditorGenDirName)):
		return "merge:symbol-bad-prev", false
	default:
		// Snapshot-generation path: when the preserved editorGen
		// passes regInputOK and the live generation is the same
		// registrations (stable equal, or core-equal while
		// live-bad), the isolated compile runs against the
		// preserved copy (see compileEgenForMerge) — live token
		// drift, .fcc-stream regeneration and live badness no
		// longer block merge. This is the live-editor norm: the
		// editor regenerates editorGen before most spawns.
		if _, snapChosen, _ := compileEgenForMerge(prevDir, inv.Cwd, inv.EgenAbs); snapChosen {
			return "", true
		}
		if bad {
			return "merge:symbol-bad-current", false
		}
		fp := generation.EgenFingerprint(filepath.Join(prevDir, generation.EditorGenDirName))
		if fp == "" || fp != in.currentEgenFP() {
			return "merge:egen-fingerprint", false
		}
		if !regInputOK(prevDir, inv.Cwd, inv.EgenAbs) {
			return "merge:reggate", false
		}
	}
	return "", true
}

// ---------- contract normalization gate helpers (v1 main.go) ----------

// normalizedContractHash is the contract gate's hash: SHA-256 hex of the
// contract text after comment stripping and whitespace collapsing
// (strings.Fields join). Empty string means the file could not be read;
// callers must treat that as "changed", never as equal. A comment-only
// or whitespace-only edit to a .fcc/.fcgt contract hashes identically
// to the snapshot copy, which is what lets tryMergeServe keep serving
// the snapshot assembly for such edits.
func normalizedContractHash(cwd, rel string) string {
	data, err := os.ReadFile(filepath.Join(cwd, filepath.FromSlash(rel)))
	if err != nil {
		return ""
	}
	// Whitespace inside quoted defaults is part of the value.
	src := stripComments(string(data))
	var quoted strings.Builder
	for i := 0; i < len(src); {
		if src[i] != '"' {
			i++
			continue
		}
		end := gen.SkipStringAt(src, i)
		quoted.WriteString(src[i:end])
		quoted.WriteByte(0)
		i = end
	}
	normalized := strings.Join(strings.Fields(src), " ") + "\x00" + quoted.String()
	sum := sha256.Sum256([]byte(normalized))
	return hex.EncodeToString(sum[:])
}

// normalizedContractHashes maps every .fcc/.fcgt under Assets to its normalized-text hash for the contract gate.
func normalizedContractHashes(cwd string) map[string]string {
	out := map[string]string{}
	_ = filepath.WalkDir(filepath.Join(cwd, assetsDirName), func(p string, e os.DirEntry, err error) error {
		if err != nil || e.IsDir() {
			return nil
		}
		low := strings.ToLower(e.Name())
		if strings.HasSuffix(low, ".fcc") || strings.HasSuffix(low, ".fcgt") {
			rel, _ := filepath.Rel(cwd, p)
			rel = filepath.ToSlash(rel)
			if h := normalizedContractHash(cwd, rel); h != "" {
				out[rel] = h
			}
		}
		return nil
	})
	return out
}

// loadContractNorm loads contracts-normalized.json from a snapshot (empty map when absent).
func loadContractNorm(prevDir string) map[string]string {
	out := map[string]string{}
	b, err := os.ReadFile(filepath.Join(prevDir, generation.ContractsNormalizedName))
	if err != nil {
		return out
	}
	_ = json.Unmarshal(b, &out)
	return out
}

// diffHashes splits current vs previous input hashes into sorted modified/added/deleted lists.
func diffHashes(cur, prev map[string]string) (modified, added, deleted []string) {
	for k, v := range cur {
		if pv, ok := prev[k]; !ok {
			added = append(added, k)
		} else if pv != v {
			modified = append(modified, k)
		}
	}
	for k := range prev {
		if _, ok := cur[k]; !ok {
			deleted = append(deleted, k)
		}
	}
	sort.Strings(modified)
	sort.Strings(added)
	sort.Strings(deleted)
	return
}
