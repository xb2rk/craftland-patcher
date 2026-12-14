package main

import (
	"bytes"
	crand "crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	mrand "math/rand"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"
)

// symbol: registration-suffix handling, symbol synthesis/repair and
// ID-drift application. Split from main.go (mechanical move).

// ---------- registration suffix ----------

func isSuffixByte(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_' || c == '-'
}

func suffixFromSymbol(data []byte) string {
	i := bytes.Index(data, []byte(regIDPrefix))
	if i < 0 {
		return ""
	}
	rest := data[i+len(regIDPrefix):]
	j := 0
	for j < len(rest) && isSuffixByte(rest[j]) {
		j++
	}
	return string(rest[:j])
}

// mintSuffix returns a random 9-char base36 suffix, like the editor's
// Math.random().toString(36).substr(2,9) but fixed length 9.
func mintSuffix() string {
	const digits = "0123456789abcdefghijklmnopqrstuvwxyz"
	out := make([]byte, 9)
	for i := range out {
		for {
			var b [1]byte
			if _, err := crand.Read(b[:]); err != nil {
				// Fallback: derive from time+pid (still 9 base36 chars).
				h := sha256.Sum256([]byte(fmt.Sprintf("%d-%d-%d", time.Now().UnixNano(), os.Getpid(), i)))
				out[i] = digits[int(h[0])%len(digits)]
				break
			}
			if b[0] < 252 { // rejection sampling: 252 = 36*7
				out[i] = digits[int(b[0])%36]
				break
			}
		}
	}
	return string(out)
}

// resolveSuffix: env override wins (literal "random" forces a fresh mint);
// otherwise preserve the incoming suffix (real compiler behaviour);
// otherwise mint.
func resolveSuffix(cfg fakeConfig, incoming []byte) string {
	if cfg.sessionSuffix == "random" {
		return mintSuffix()
	}
	if cfg.sessionSuffix != "" {
		return cfg.sessionSuffix
	}
	if s := suffixFromSymbol(incoming); s != "" {
		return s
	}
	return mintSuffix()
}

// replaceSuffixRuns rewrites the [A-Za-z0-9_-] run after every registration
// prefix occurrence to suffix (one pass over the original bytes).
func replaceSuffixRuns(b []byte, suffix string) []byte {
	prefix := []byte(regIDPrefix)
	var out []byte
	i := 0
	for i < len(b) {
		idx := bytes.Index(b[i:], prefix)
		if idx < 0 {
			out = append(out, b[i:]...)
			break
		}
		start := i + idx
		out = append(out, b[i:start+len(prefix)]...)
		out = append(out, suffix...)
		j := start + len(prefix)
		for j < len(b) && isSuffixByte(b[j]) {
			j++
		}
		i = j
	}
	return out
}

// ---------- EditorGenSymbol.json construction ----------

func parseSymbolObject(data []byte) map[string]any {
	if len(data) == 0 {
		return nil
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil
	}
	m, _ := v.(map[string]any)
	return m
}

func synthSymbol(suffix string) map[string]any {
	num := func(s string) json.Number { return json.Number(s) }
	return map[string]any{
		"NameSpace": map[string]any{"Name": "ns", "ID": num("0"), "UIDSeed": num("100010")},
		"FileSpaces": []any{
			map[string]any{
				"Path": "EditorGenLib.fcc",
				"Symbol": map[string]any{
					"Components": []any{map[string]any{"ID": num("14"), "Name": "FakeComp", "Props": []any{map[string]any{"ID": num("100008"), "Name": "Arg0"}}}},
					"Enums":      []any{map[string]any{"ID": num("-5"), "Name": "EResKey", "Items": []any{map[string]any{"Name": "Res0", "Value": "fake-res-0"}}}},
					"Events":     []any{map[string]any{"ID": num("100007"), "Name": "OnFake"}},
					"Graphs":     []any{map[string]any{"ID": regIDPrefix + suffix, "Name": "Res", "Props": []any{map[string]any{"ID": "EDITOR_GEN_Resourceui", "Name": "UI"}}}},
				},
			},
		},
	}
}

// ensureSymbolSection returns FileSpaces[0].Symbol, creating it if needed.
func ensureSymbolSection(root map[string]any) map[string]any {
	fss, ok := root["FileSpaces"].([]any)
	if !ok || len(fss) == 0 {
		first := map[string]any{"Path": "EditorGenLib.fcc", "Symbol": map[string]any{}}
		root["FileSpaces"] = []any{first}
		return first["Symbol"].(map[string]any)
	}
	first, ok := fss[0].(map[string]any)
	if !ok {
		first = map[string]any{"Path": "EditorGenLib.fcc", "Symbol": map[string]any{}}
		fss[0] = first
		root["FileSpaces"] = fss
	}
	sym, ok := first["Symbol"].(map[string]any)
	if !ok {
		sym = map[string]any{}
		first["Symbol"] = sym
	}
	return sym
}

func injectRegistration(root map[string]any, suffix string) {
	sym := ensureSymbolSection(root)
	graphs, _ := sym["Graphs"].([]any)
	graphs = append(graphs, map[string]any{
		"ID":    regIDPrefix + suffix,
		"Name":  "Res",
		"Props": []any{map[string]any{"ID": "EDITOR_GEN_Resourceui", "Name": "UI"}},
	})
	sym["Graphs"] = graphs
}

func walkMaps(v any, fn func(map[string]any)) {
	switch t := v.(type) {
	case map[string]any:
		fn(t)
		for _, val := range t {
			walkMaps(val, fn)
		}
	case []any:
		for _, e := range t {
			walkMaps(e, fn)
		}
	}
}

// eresItems returns the Items of an ERes* group object, if m is one.
func eresItems(m map[string]any) ([]any, bool) {
	name, ok := m["Name"].(string)
	if !ok || !strings.HasPrefix(name, "ERes") {
		return nil, false
	}
	items, ok := m["Items"].([]any)
	return items, ok
}

// repairERes mirrors wrapper symbolBad: an ERes group with items but no
// valued Value is bad; give the first item a value.
func repairERes(root map[string]any) {
	walkMaps(root, func(m map[string]any) {
		items, ok := eresItems(m)
		if !ok || len(items) == 0 {
			return
		}
		allEmpty := true
		for _, it := range items {
			if im, ok2 := it.(map[string]any); ok2 {
				if v, ok3 := im["Value"]; ok3 && v != nil {
					if sv, isStr := v.(string); !isStr || sv != "" {
						allEmpty = false
					}
				}
			}
		}
		if allEmpty {
			if im, ok2 := items[0].(map[string]any); ok2 {
				im["Value"] = "fake-res-0"
			}
		}
	})
}

func emptyERes(root map[string]any) {
	foundItem := false
	walkMaps(root, func(m map[string]any) {
		items, ok := eresItems(m)
		if !ok {
			return
		}
		for _, it := range items {
			if im, ok2 := it.(map[string]any); ok2 {
				im["Value"] = ""
				foundItem = true
			}
		}
	})
	if !foundItem {
		sym := ensureSymbolSection(root)
		enums, _ := sym["Enums"].([]any)
		enums = append(enums, map[string]any{
			"Name":  "EResKey",
			"Items": []any{map[string]any{"Name": "Res0", "Value": ""}},
		})
		sym["Enums"] = enums
	}
}

// ---------- ID drift (FAKE_ID_DRIFT) ----------

func numericIDValue(v any) (int64, bool) {
	n, ok := v.(json.Number)
	if !ok {
		return 0, false
	}
	if i, err := n.Int64(); err == nil {
		return i, true
	}
	f, err := n.Float64()
	if err != nil {
		return 0, false
	}
	return int64(f), true
}

func collectMemberIDSlots(v any, slots *[]map[string]any) {
	switch t := v.(type) {
	case map[string]any:
		if _, ok := numericIDValue(t["ID"]); ok {
			*slots = append(*slots, t)
		}
		keys := make([]string, 0, len(t))
		for k := range t {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			collectMemberIDSlots(t[k], slots)
		}
	case []any:
		for _, e := range t {
			collectMemberIDSlots(e, slots)
		}
	}
}

// collectIDSlots returns every map carrying a numeric "ID" in the
// Components/Events/Enums/Graphs sections (entry IDs and, recursively,
// member IDs), in deterministic traversal order: sections in the fixed
// order below (remaining section keys sorted), entries in array order,
// members via sorted keys. String IDs (e.g. the registration graph ID)
// are not numeric and are skipped, as is NameSpace.
func collectIDSlots(root map[string]any) []map[string]any {
	var slots []map[string]any
	fss, _ := root["FileSpaces"].([]any)
	for _, fsRaw := range fss {
		fs, _ := fsRaw.(map[string]any)
		if fs == nil {
			continue
		}
		sym, _ := fs["Symbol"].(map[string]any)
		if sym == nil {
			continue
		}
		sections := []string{"Components", "Events", "Enums", "Graphs"}
		seen := map[string]bool{"Components": true, "Events": true, "Enums": true, "Graphs": true}
		var extra []string
		for k := range sym {
			if !seen[k] {
				extra = append(extra, k)
			}
		}
		sort.Strings(extra)
		for _, sec := range append(sections, extra...) {
			entries, _ := sym[sec].([]any)
			for _, eRaw := range entries {
				entry, _ := eRaw.(map[string]any)
				if entry == nil {
					continue
				}
				if _, ok := numericIDValue(entry["ID"]); ok {
					slots = append(slots, entry)
				}
				// Members: walk the entry's other fields (not "ID" itself).
				keys := make([]string, 0, len(entry))
				for k := range entry {
					if k != "ID" {
						keys = append(keys, k)
					}
				}
				sort.Strings(keys)
				for _, k := range keys {
					collectMemberIDSlots(entry[k], &slots)
				}
			}
		}
	}
	return slots
}

// applyIDDrift permutes the numeric ID values among the slots collected by
// collectIDSlots: the multiset of values is sorted, shuffled with a RNG
// seeded by seed, and reassigned in slot order. Canonicalising via the
// sorted pool makes the result a pure function of (seed, semantic slot
// order, ID multiset): the same seed over the same semantics reproduces
// the same assignment regardless of the incoming IDs, and different
// seeds permute differently. Names/members are untouched.
func applyIDDrift(root map[string]any, seed int64) {
	slots := collectIDSlots(root)
	if len(slots) < 2 {
		return
	}
	pool := make([]int64, len(slots))
	for i, s := range slots {
		v, _ := numericIDValue(s["ID"])
		pool[i] = v
	}
	sort.Slice(pool, func(i, j int) bool { return pool[i] < pool[j] })
	rng := mrand.New(mrand.NewSource(seed))
	rng.Shuffle(len(pool), func(i, j int) { pool[i], pool[j] = pool[j], pool[i] })
	for i, s := range slots {
		s["ID"] = json.Number(strconv.FormatInt(pool[i], 10))
	}
}

// buildSymbolBytes re-marshals the incoming symbol (sorted keys = "compiler
// order") with the resolved suffix and the requested symbol mode applied.
func buildSymbolBytes(incoming []byte, suffix, symbolMode string, idDrift bool, driftSeed int64) []byte {
	root := parseSymbolObject(incoming)
	if root == nil {
		root = synthSymbol(suffix)
	}
	if _, ok := root["NameSpace"]; !ok {
		root["NameSpace"] = map[string]any{"Name": "ns", "ID": json.Number("0"), "UIDSeed": json.Number("100010")}
	}
	if b, err := json.Marshal(root); err == nil && !bytes.Contains(b, []byte(regIDPrefix)) {
		injectRegistration(root, suffix)
	}
	if symbolMode == "empty-eres" {
		emptyERes(root)
	} else {
		repairERes(root)
	}
	if idDrift {
		applyIDDrift(root, driftSeed)
	}
	b, err := json.Marshal(root)
	if err != nil {
		b, _ = json.Marshal(synthSymbol(suffix))
	}
	b = append(replaceSuffixRuns(b, suffix), '\n')
	if symbolMode == "truncated" {
		return b[:len(b)/2]
	}
	return b
}
