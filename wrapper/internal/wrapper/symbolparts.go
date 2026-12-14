package wrapper

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// symbolparts: EditorGenSymbol.json fingerprint parts —
// symbolFingerprintParts (the REA two-part stable/generation split),
// its projection helpers (symbolValueString, symbolEntryName/IDString,
// symbolSortKey, sortSymbolParts, isEResName, isVolatileSymbolName,
// symbolMemberCollections), symbolPartsOfEgen/generationTokenOfEgen,
// normalizeSymbolBytes and normalizedSymbolHash. normalizeSymbolBytes
// is a byte-for-byte port of v1 (wrapper/main.go);
// symbolFingerprintParts deliberately diverges from v1 (see its doc
// comment and README). Mechanically split out of fingerprint.go
// (behavior-preserving); key/egen/reg hashing stays in fingerprint.go.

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

// stripEResValues deletes Items[].Value from every ERes* entry in a
// parsed symbol tree (in place). Used by symbolCoreOfEgen: a
// mid-regeneration live symbol whose ERes values are not yet written
// must still core-match its completed snapshot generation.
func stripEResValues(v interface{}) {
	switch t := v.(type) {
	case map[string]interface{}:
		if name, ok := t["Name"].(string); ok && isEResName(name) {
			if items, ok2 := t["Items"].([]interface{}); ok2 {
				for _, it := range items {
					if im, ok3 := it.(map[string]interface{}); ok3 {
						delete(im, "Value")
					}
				}
			}
		}
		for _, val := range t {
			stripEResValues(val)
		}
	case []interface{}:
		for _, e := range t {
			stripEResValues(e)
		}
	}
}

// symbolCoreOfEgen returns the stable hash computed with ERes item
// Values stripped — the "core identity" of a generation, insensitive
// to whether the editor has finished writing ERes values yet. The
// bool result reports parseability (false on missing/unparseable).
func symbolCoreOfEgen(egenAbs string) (string, bool) {
	data, err := os.ReadFile(filepath.Join(egenAbs, editorGenSymbolName))
	if err != nil {
		return "", false
	}
	var root interface{}
	if json.Unmarshal(data, &root) != nil {
		return "", false
	}
	stripEResValues(root)
	stripped, err := json.Marshal(root)
	if err != nil {
		return "", false
	}
	stable, _ := symbolFingerprintParts(stripped)
	if stable == symbolStableUnparseable {
		return "", false
	}
	return stable, true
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
// the plain normalized-content hash. regFingerprint (fingerprint.go) does NOT
// use it (it uses the stable half of symbolFingerprintParts); this
// helper is kept for callers/tests that want raw normalized content.
func normalizedSymbolHash(data []byte) string {
	sh := sha256.Sum256(normalizeSymbolBytes(data))
	return hex.EncodeToString(sh[:])
}
