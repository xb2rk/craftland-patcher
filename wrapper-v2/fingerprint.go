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
// computeKey, egenFingerprint, registrationSuffix/remap-pair logic and
// normalizeSymbolBytes are byte-for-byte ports of v1 (fccompile-wrapper/
// main.go). regFingerprint deliberately diverges: its symbol line is
// the REA two-part stable hash (symbolFingerprintParts), not v1.0.17's
// name skeleton (the previous v2 skeleton) nor v1.0.21's whole-symbol
// canonical hash -- see symbolFingerprintParts and README. The volatile
// half of that split is NOT in RegHash; it travels separately as
// Meta.GenerationToken. The incremental persistent index lives in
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

// Unparseable-symbol fallback markers for symbolFingerprintParts.
// Valid parts are always "<kind>:<64 lowercase hex>", so these strings
// can never collide with a valid part; the reg gate additionally
// treats them as a hard mismatch via symbolPartsParseable (two
// identical unparseable symbols must never pass as equal).
const (
	symbolStableUnparseable     = "stable:unparseable"
	symbolGenerationUnparseable = "generation:unparseable"
)

// symbolMemberCollections are the entry-level member arrays whose
// (collection, Name, ID) triples enter the stable projection for
// non-ERes entries.
var symbolMemberCollections = []string{"Props", "Funcs", "Vars", "Items", "Params", "Members", "APIs"}

// symbolValueString renders a JSON value canonically (Go marshal:
// object keys sorted, numbers via float64) for fingerprinting. A
// missing key renders as "<missing>", distinct from null/0/"".
func symbolValueString(v interface{}, present bool) string {
	if !present {
		return "<missing>"
	}
	b, err := json.Marshal(v)
	if err != nil {
		return fmt.Sprintf("%#v", v)
	}
	return string(b)
}

func symbolEntryName(m map[string]interface{}) string {
	if s, ok := m["Name"].(string); ok {
		return s
	}
	return ""
}

func symbolEntryIDString(m map[string]interface{}) string {
	v, present := m["ID"]
	return symbolValueString(v, present)
}

func symbolSortKey(v interface{}) string {
	b, err := json.Marshal(v)
	if err != nil {
		return fmt.Sprintf("%#v", v)
	}
	return string(b)
}

func sortSymbolParts(parts []interface{}) {
	sort.SliceStable(parts, func(i, j int) bool {
		return symbolSortKey(parts[i]) < symbolSortKey(parts[j])
	})
}

// isEResName matches the volatile resource enums: the static ERes*
// enums and the graph-map EResKey* enums (the latter also carry the
// ERes prefix, so one prefix check covers both families).
func isEResName(name string) bool { return strings.HasPrefix(name, "ERes") }

// isVolatileSymbolName matches every entry whose ID the editor
// rerandomizes per regeneration: ERes*, EResKey* and the Res graph.
func isVolatileSymbolName(name string) bool {
	return strings.HasPrefix(name, "ERes") || name == "Res"
}

// symbolFingerprintParts splits EditorGenSymbol.json content into the
// two REA-recommended parts (docs/audits/regid-permutation.md
// section 5):
//
//   - stableHash ("stable:<hex>"): NameSpace Name+ID (UIDSeed
//     excluded), plus per FileSpace (sorted by Path) and section
//     (sorted by name) the sorted entries. Non-ERes entries contribute
//     (Name, ID, sorted member (collection, Name, ID) triples);
//     ERes*/EResKey* entries contribute (Name, sorted Items
//     (Name, Value) pairs) and NEVER their IDs -- the editor assigns
//     those with Math.random() on every regeneration, while
//     stable-section IDs are persisted IntValues.
//   - generationToken ("generation:<hex>"): sha256 over the sorted
//     (Name, ID) pairs of the volatile entries (ERes*, EResKey* and
//     the Res graph). It identifies the exact editor generation a
//     compile consumed; storeSnapshot persists it in Meta from the
//     symbol copy stored in the snapshot's editorGen.
//
// Both parts are computed from suffix-normalized bytes
// (normalizeSymbolBytes before parsing), so a registration-suffix-only
// change (new editor session; the Res graph ID) leaves stableHash AND
// the token unchanged -- the suffix is byte-remapped on HIT serve, it
// is not part of generation identity here. Key/array serialization
// order across writers is normalized away by sorted maps/slices at
// every level, so editor-format and compiler-format serializations of
// the same generation converge in both parts.
//
// Parse failure returns the *-unparseable fallback markers, distinct
// from every valid part; callers must treat them as mismatches, never
// as equal (symbolPartsParseable). Fields outside this projection
// (UIDSeed, unknown top-level/entry/member keys, non-array sections)
// are deliberately not fingerprinted -- a divergence from v1.0.21's
// whole-symbol canonical hash, documented in README.
func symbolFingerprintParts(data []byte) (string, string) {
	norm := normalizeSymbolBytes(data)
	var root map[string]interface{}
	if json.Unmarshal(norm, &root) != nil {
		return symbolStableUnparseable, symbolGenerationUnparseable
	}
	nsName := ""
	nsID := "<missing>"
	if ns, ok := root["NameSpace"].(map[string]interface{}); ok {
		nsName = symbolEntryName(ns)
		nsID = symbolEntryIDString(ns)
	}
	type fileSpace struct {
		path string
		sym  map[string]interface{}
	}
	var spaces []fileSpace
	if arr, ok := root["FileSpaces"].([]interface{}); ok {
		for _, e := range arr {
			fs, ok := e.(map[string]interface{})
			if !ok {
				continue
			}
			path, _ := fs["Path"].(string)
			sym, _ := fs["Symbol"].(map[string]interface{})
			spaces = append(spaces, fileSpace{path: path, sym: sym})
		}
	}
	sort.SliceStable(spaces, func(i, j int) bool {
		if spaces[i].path != spaces[j].path {
			return spaces[i].path < spaces[j].path
		}
		return symbolSortKey(spaces[i].sym) < symbolSortKey(spaces[j].sym)
	})
	stableSpaces := []interface{}{}
	tokenPairs := []interface{}{}
	for _, sp := range spaces {
		secNames := make([]string, 0, len(sp.sym))
		for secName, secVal := range sp.sym {
			if _, ok := secVal.([]interface{}); ok {
				secNames = append(secNames, secName)
			}
		}
		sort.Strings(secNames)
		secProj := map[string]interface{}{}
		for _, secName := range secNames {
			arr := sp.sym[secName].([]interface{})
			entries := []interface{}{}
			for _, e := range arr {
				em, ok := e.(map[string]interface{})
				if !ok {
					entries = append(entries, []interface{}{"raw", symbolValueString(e, true)})
					continue
				}
				name := symbolEntryName(em)
				if isVolatileSymbolName(name) {
					tokenPairs = append(tokenPairs, []interface{}{name, symbolEntryIDString(em)})
				}
				if isEResName(name) {
					items := []interface{}{}
					if iarr, ok2 := em["Items"].([]interface{}); ok2 {
						for _, it := range iarr {
							if im, ok3 := it.(map[string]interface{}); ok3 {
								vv, present := im["Value"]
								items = append(items, []interface{}{symbolEntryName(im), symbolValueString(vv, present)})
							} else {
								items = append(items, []interface{}{"", symbolValueString(it, true)})
							}
						}
					}
					sortSymbolParts(items)
					entries = append(entries, []interface{}{"eres", name, items})
					continue
				}
				members := []interface{}{}
				for _, coll := range symbolMemberCollections {
					marr, ok2 := em[coll].([]interface{})
					if !ok2 {
						continue
					}
					for _, m := range marr {
						if mm, ok3 := m.(map[string]interface{}); ok3 {
							members = append(members, []interface{}{coll, symbolEntryName(mm), symbolEntryIDString(mm)})
						} else {
							members = append(members, []interface{}{coll, "", symbolValueString(m, true)})
						}
					}
				}
				sortSymbolParts(members)
				entries = append(entries, []interface{}{"entry", name, symbolEntryIDString(em), members})
			}
			sortSymbolParts(entries)
			secProj[secName] = entries
		}
		stableSpaces = append(stableSpaces, map[string]interface{}{"Path": sp.path, "Symbol": secProj})
	}
	stableProj := map[string]interface{}{
		"NameSpace":  []interface{}{nsName, nsID},
		"FileSpaces": stableSpaces,
	}
	cb, err := json.Marshal(stableProj)
	if err != nil {
		return symbolStableUnparseable, symbolGenerationUnparseable
	}
	sh := sha256.Sum256(cb)
	stableHash := "stable:" + hex.EncodeToString(sh[:])
	sortSymbolParts(tokenPairs)
	tb, err := json.Marshal(tokenPairs)
	if err != nil {
		return symbolStableUnparseable, symbolGenerationUnparseable
	}
	th := sha256.Sum256(tb)
	return stableHash, "generation:" + hex.EncodeToString(th[:])
}

// symbolPartsParseable reports whether both parts came from a
// parseable symbol (neither empty nor an unparseable fallback). The
// reg gate requires this in addition to equality: two identical
// unparseable symbols must never pass as "equal".
func symbolPartsParseable(stableHash, generationToken string) bool {
	return stableHash != "" && generationToken != "" &&
		stableHash != symbolStableUnparseable && generationToken != symbolGenerationUnparseable
}

// symbolPartsOfEgen reads EditorGenSymbol.json under egenAbs and
// returns its fingerprint parts; a missing/unreadable file yields the
// unparseable fallbacks.
func symbolPartsOfEgen(egenAbs string) (string, string) {
	data, err := os.ReadFile(filepath.Join(egenAbs, editorGenSymbolName))
	if err != nil {
		return symbolStableUnparseable, symbolGenerationUnparseable
	}
	return symbolFingerprintParts(data)
}

// generationTokenOfEgen is the generation-token half of
// symbolPartsOfEgen, for store-time persistence into Meta.
func generationTokenOfEgen(egenAbs string) string {
	_, token := symbolPartsOfEgen(egenAbs)
	return token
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

// normalizedSymbolHash is sha256(normalizeSymbolBytes(data)) hex:
// the plain normalized-content hash. regFingerprint below does NOT
// use it (it uses the stable half of symbolFingerprintParts); this
// helper is kept for callers/tests that want raw normalized content.
func normalizedSymbolHash(data []byte) string {
	sh := sha256.Sum256(normalizeSymbolBytes(data))
	return hex.EncodeToString(sh[:])
}

// regFingerprint hashes the registrable-asset inputs
// (.prefab/.ui/.scene/.fab) whose change re-derives the registration
// suffix, plus the stable half of the symbol fingerprint
// (symbolFingerprintParts over normalizeSymbolBytes). Media files are
// excluded: pixel/audio content changes do not affect registration
// identity. The "reg3:" path-set lines are unchanged from v1; the
// "symbol:" line now carries the stable hash, so RegHash is a
// deliberate keyspace break vs both v1.0.17 skeleton and v1.0.21
// canonical snapshots (one full compile re-baselines a project).
// RegHash equality is exactly path-set equality + stable equality;
// the volatile generation token is checked separately by the reg
// gate against Meta.GenerationToken.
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
		stable, _ := symbolFingerprintParts(data)
		fmt.Fprintln(h, "symbol:"+stable)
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
