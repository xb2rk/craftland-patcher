package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
)

// fingerprint: pure content hashing and fingerprint derivations.
// computeKey, egenFingerprint, regFingerprint (via symbolSkeletonHash
// over normalizeSymbolBytes), registrationSuffix/remap-pair logic and
// normalizeSymbolBytes are byte-for-byte ports of v1 (fccompile-wrapper/
// main.go) so cache keys, RegHash values and gate inputs are identical
// against v1 snapshots. The incremental persistent index lives in
// fpindex.go; this file stays pure hashing.

// hashFileHex returns the SHA-256 hex digest of a file's contents.
func hashFileHex(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

type compilerHashCacheEntry struct {
	size        int64
	modTimeNano int64
	hash        string
}

var compilerHashCache = map[string]compilerHashCacheEntry{}
var compilerHashCacheMu sync.Mutex

// compilerHashOf returns the SHA-256 hex of the file at path, cached
// in-process keyed by path and invalidated when size or mtime changes.
// Empty string means the file could not be read; callers must treat
// that as a mismatch, never as equal. (v1 port, plus a mutex because
// v2 hashing helpers may run compilerHashOf near worker pools.)
func compilerHashOf(path string) string {
	if path == "" {
		return ""
	}
	info, err := os.Stat(path)
	if err != nil {
		return ""
	}
	compilerHashCacheMu.Lock()
	ent, ok := compilerHashCache[path]
	compilerHashCacheMu.Unlock()
	if ok && ent.size == info.Size() && ent.modTimeNano == info.ModTime().UnixNano() {
		return ent.hash
	}
	hx, err := hashFileHex(path)
	if err != nil {
		return ""
	}
	compilerHashCacheMu.Lock()
	compilerHashCache[path] = compilerHashCacheEntry{size: info.Size(), modTimeNano: info.ModTime().UnixNano(), hash: hx}
	compilerHashCacheMu.Unlock()
	return hx
}

// computeKey derives the snapshot cache key from cwd, args, Libraries,
// fcconfig and input hashes. Byte-for-byte v1 (main.go computeKey):
// changing this algorithm changes the whole keyspace.
func computeKey(cwd string, args []string, hashes map[string]string) string {
	h := sha256.New()
	fmt.Fprintf(h, "cwd:%s\n", cwd)
	fmt.Fprintf(h, "args:%s\n", strings.Join(args, string([]byte{0})))
	libDir := filepath.Join(cwd, librariesDirName)
	if entries, err := os.ReadDir(libDir); err == nil {
		names := []string{}
		for _, e := range entries {
			if strings.HasSuffix(strings.ToLower(e.Name()), ".library") {
				names = append(names, e.Name())
			}
		}
		sort.Strings(names)
		for _, n := range names {
			fmt.Fprintf(h, "lib:%s:", n)
			if hx, err2 := hashFileHex(filepath.Join(libDir, n)); err2 == nil {
				fmt.Fprint(h, hx+"\n")
			}
		}
	}
	if hx, err := hashFileHex(filepath.Join(cwd, fcConfigName)); err == nil {
		fmt.Fprint(h, "fcconfig:"+hx+"\n")
	}
	rels := make([]string, 0, len(hashes))
	for r := range hashes {
		rels = append(rels, r)
	}
	sort.Strings(rels)
	for _, r := range rels {
		fmt.Fprintf(h, "in:%s:%s\n", r, hashes[r])
	}
	return hex.EncodeToString(h.Sum(nil))
}

// egenFingerprint hashes only the editorGen .fcc stream files. The
// symbol file is excluded: the editor-written form differs byte-wise
// from the compiler-rewritten form, while the registration suffix
// itself is compared separately. (.fcc only -- v1 port.)
func egenFingerprint(egenAbs string) string {
	entries, err := os.ReadDir(egenAbs)
	if err != nil {
		return ""
	}
	h := sha256.New()
	names := []string{}
	for _, e := range entries {
		low := strings.ToLower(e.Name())
		if strings.HasSuffix(low, ".fcc") {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	for _, n := range names {
		fmt.Fprintf(h, "egen:%s:", n)
		if hx, err2 := hashFileHex(filepath.Join(egenAbs, n)); err2 == nil {
			fmt.Fprint(h, hx+"\n")
		}
	}
	return hex.EncodeToString(h.Sum(nil))
}

// registrationSuffix extracts the EDITOR_GEN_RESOURCE_REGISTERATION_ID
// suffix from an editorGen symbol file. The suffix is re-derived from
// the current registrable-asset set at export/compile time, so graphs
// compiled in an older generation embed a stale suffix and prefab
// registration breaks at runtime when that set changed since the
// snapshot.
func registrationSuffix(egenAbs string) string {
	data, err := os.ReadFile(filepath.Join(egenAbs, editorGenSymbolName))
	if err != nil {
		return ""
	}
	s := string(data)
	i := strings.Index(s, registrationIDPrefix)
	if i < 0 {
		return ""
	}
	rest := s[i+len(registrationIDPrefix):]
	j := 0
	for j < len(rest) {
		c := rest[j]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_' || c == '-' {
			j++
		} else {
			break
		}
	}
	return rest[:j]
}

// registrationIDOf returns the full registration ID (prefix+suffix)
// from an editorGen symbol file, or empty when absent.
func registrationIDOf(egenDir string) string {
	s := registrationSuffix(egenDir)
	if s == "" {
		return ""
	}
	return registrationIDPrefix + s
}

// registrationRemapPair compares snapshot vs current registration IDs.
// remap is true when they differ but share length (byte-safe remap);
// blocked is true when they differ with different lengths (must
// full-compile). The suffix is minted per editor session, so
// cross-session serving must remap it to the current session value.
func registrationRemapPair(oldEgenDir, newEgenDir string) (string, string, bool, bool) {
	oldID := registrationIDOf(oldEgenDir)
	newID := registrationIDOf(newEgenDir)
	if oldID == "" || newID == "" || oldID == newID {
		return oldID, newID, false, false
	}
	if len(oldID) != len(newID) {
		return oldID, newID, false, true
	}
	return oldID, newID, true, false
}

// registrationRemapBlocked reports whether a remap would be required
// but is length-unsafe.
func registrationRemapBlocked(oldEgenDir, newEgenDir string) bool {
	_, _, _, blocked := registrationRemapPair(oldEgenDir, newEgenDir)
	return blocked
}

// symbolSkeletonHash hashes the registration skeleton of
// EditorGenSymbol.json: namespace name, and per file space the sorted
// entry names with their sorted member names. All numeric/editor IDs
// are dropped: the editor and the real compiler assign IDs by their
// own iteration order for the same semantic content, so raw hashes
// never converge across writers, while the name skeleton is identical.
// Unparseable files fall back to the suffix-normalized raw hash.
func symbolSkeletonHash(data []byte) string {
	norm := normalizeSymbolBytes(data)
	var root map[string]interface{}
	if json.Unmarshal(norm, &root) != nil {
		sh := sha256.Sum256(norm)
		return "raw:" + hex.EncodeToString(sh[:])
	}
	cb, err := json.Marshal(projectSymbol(root))
	if err != nil {
		sh := sha256.Sum256(norm)
		return "raw:" + hex.EncodeToString(sh[:])
	}
	sh := sha256.Sum256(cb)
	return "skel:" + hex.EncodeToString(sh[:])
}

func projectSymbol(root map[string]interface{}) map[string]interface{} {
	out := map[string]interface{}{}
	if ns, ok := root["NameSpace"].(map[string]interface{}); ok {
		if n, ok2 := ns["Name"].(string); ok2 {
			out["NameSpace"] = n
		}
	}
	var spaces []interface{}
	if arr, ok := root["FileSpaces"].([]interface{}); ok {
		for _, e := range arr {
			fs, ok := e.(map[string]interface{})
			if !ok {
				continue
			}
			path, _ := fs["Path"].(string)
			sym, _ := fs["Symbol"].(map[string]interface{})
			spaces = append(spaces, map[string]interface{}{"Path": path, "Symbol": projectSymbolSection(sym)})
		}
	}
	sort.Slice(spaces, func(i, j int) bool {
		pi, _ := spaces[i].(map[string]interface{})["Path"].(string)
		pj, _ := spaces[j].(map[string]interface{})["Path"].(string)
		return pi < pj
	})
	out["FileSpaces"] = spaces
	return out
}

func projectSymbolSection(sym map[string]interface{}) map[string]interface{} {
	out := map[string]interface{}{}
	for secName, secVal := range sym {
		arr, ok := secVal.([]interface{})
		if !ok {
			continue
		}
		var parts []string
		for _, e := range arr {
			em, ok := e.(map[string]interface{})
			if !ok {
				continue
			}
			name, _ := em["Name"].(string)
			var mem []string
			for _, mk := range []string{"Props", "Funcs", "Vars", "Items", "Params", "Members"} {
				marr, ok2 := em[mk].([]interface{})
				if !ok2 {
					continue
				}
				for _, m := range marr {
					mm, ok3 := m.(map[string]interface{})
					if !ok3 {
						continue
					}
					if mv, ok4 := mm["Name"].(string); ok4 {
						mem = append(mem, mv)
					} else if vv, ok5 := mm["Value"].(string); ok5 {
						mem = append(mem, vv)
					}
				}
			}
			sort.Strings(mem)
			parts = append(parts, name+"("+strings.Join(mem, ",")+")")
		}
		sort.Strings(parts)
		out[secName] = parts
	}
	return out
}

// normalizeSymbolBytes rewrites every registration ID suffix to a
// constant, so EditorGenSymbol.json content compares equal across
// editor sessions (the suffix is minted per session; the rest is the
// registration content). Suffix characters consumed are [0-9A-Za-z]
// only (v1 behaviour, kept exactly).
func normalizeSymbolBytes(data []byte) []byte {
	out := make([]byte, 0, len(data))
	i := 0
	for i < len(data) {
		if bytes.HasPrefix(data[i:], []byte(registrationIDPrefix)) {
			out = append(out, registrationIDPrefix...)
			out = append(out, 'X')
			i += len(registrationIDPrefix)
			for i < len(data) {
				c := data[i]
				if (c >= '0' && c <= '9') || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') {
					i++
				} else {
					break
				}
			}
			continue
		}
		out = append(out, data[i])
		i++
	}
	return out
}

// normalizedSymbolHash is sha256(normalizeSymbolBytes(data)) hex.
// regFingerprint below uses the stricter symbolSkeletonHash (v1
// RegHash, frozen for snapshot compatibility); this helper is the
// plain normalized-content hash the design summary refers to.
func normalizedSymbolHash(data []byte) string {
	sh := sha256.Sum256(normalizeSymbolBytes(data))
	return hex.EncodeToString(sh[:])
}

// regFingerprint hashes the registrable-asset inputs
// (.prefab/.ui/.scene/.fab) whose change re-derives the registration
// suffix, plus the symbol skeleton hash. Media files are excluded:
// pixel/audio content changes do not affect registration identity.
// Byte-for-byte v1 ("reg3:" path-set lines + "symbol:" line), so
// Meta.RegHash values inter-operate with v1 snapshots.
func regFingerprint(cwd, egenAbs string) string {
	var rels []string
	_ = filepath.WalkDir(filepath.Join(cwd, assetsDirName), func(p string, e os.DirEntry, err error) error {
		if err != nil || e.IsDir() {
			return nil
		}
		if regFingerprintExts[strings.ToLower(filepath.Ext(e.Name()))] {
			if rel, err2 := filepath.Rel(cwd, p); err2 == nil {
				rels = append(rels, filepath.ToSlash(rel))
			}
		}
		return nil
	})
	sort.Strings(rels)
	h := sha256.New()
	for _, r := range rels {
		fmt.Fprintln(h, "reg3:"+r)
	}
	if data, err := os.ReadFile(filepath.Join(egenAbs, editorGenSymbolName)); err == nil {
		fmt.Fprintln(h, "symbol:"+symbolSkeletonHash(data))
	} else {
		fmt.Fprintln(h, "symbol:missing")
	}
	return hex.EncodeToString(h.Sum(nil))
}

// remapIDInBytes replaces all occurrences of oldID with newID in b.
func remapIDInBytes(b []byte, oldID, newID string) ([]byte, int) {
	n := bytes.Count(b, []byte(oldID))
	if n == 0 {
		return b, 0
	}
	return bytes.ReplaceAll(b, []byte(oldID), []byte(newID)), n
}
