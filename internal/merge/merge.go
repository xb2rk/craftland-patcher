package merge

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

// ---------- contract normalization gate helpers (v1 main.go) ----------

// NormalizedContractHash is the contract gate's hash: SHA-256 hex of the
// contract text after comment stripping and whitespace collapsing
// (strings.Fields join). Empty string means the file could not be read;
// callers must treat that as "changed", never as equal. A comment-only
// or whitespace-only edit to a .fcc/.fcgt contract hashes identically
// to the snapshot copy, which is what lets tryMergeServe keep serving
// the snapshot assembly for such edits.
func NormalizedContractHash(cwd, rel string) string {
	data, err := os.ReadFile(filepath.Join(cwd, filepath.FromSlash(rel)))
	if err != nil {
		return ""
	}
	// Whitespace inside quoted defaults is part of the value.
	src := gen.StripComments(string(data))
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

// NormalizedContractHashes maps every .fcc/.fcgt under Assets to its normalized-text hash for the contract gate.
func NormalizedContractHashes(cwd string) map[string]string {
	out := map[string]string{}
	_ = filepath.WalkDir(filepath.Join(cwd, generation.AssetsDirName), func(p string, e os.DirEntry, err error) error {
		if err != nil || e.IsDir() {
			return nil
		}
		low := strings.ToLower(e.Name())
		if strings.HasSuffix(low, ".fcc") || strings.HasSuffix(low, ".fcgt") {
			rel, _ := filepath.Rel(cwd, p)
			rel = filepath.ToSlash(rel)
			if h := NormalizedContractHash(cwd, rel); h != "" {
				out[rel] = h
			}
		}
		return nil
	})
	return out
}

// LoadContractNorm loads contracts-normalized.json from a snapshot (empty map when absent).
func LoadContractNorm(prevDir string) map[string]string {
	out := map[string]string{}
	b, err := os.ReadFile(filepath.Join(prevDir, generation.ContractsNormalizedName))
	if err != nil {
		return out
	}
	_ = json.Unmarshal(b, &out)
	return out
}

// DiffHashes splits current vs previous input hashes into sorted modified/added/deleted lists.
func DiffHashes(cur, prev map[string]string) (modified, added, deleted []string) {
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
