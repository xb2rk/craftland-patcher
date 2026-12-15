package wrapper

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// symbolBad reports whether an editorGen generation cannot be trusted
// for cache/serve paths: EditorGenSymbol.json is missing/unparseable,
// or some ERes* group has Items but every item Value is empty (the
// editor wrote a half-generated resource table). A bad generation
// must never be served from a snapshot. Gate name: symbolBad
// ("hit.symbol-bad" for the current generation).
func symbolBad(egenAbs string) bool {
	return inspectSymbol(egenAbs).bad
}

type symbolState struct {
	bad      bool
	emptyHUD int
	digest   [sha256.Size]byte
}

func inspectSymbol(egenAbs string) symbolState {
	data, err := os.ReadFile(filepath.Join(egenAbs, editorGenSymbolName))
	if err != nil {
		return symbolState{bad: true}
	}
	var root interface{}
	if json.Unmarshal(data, &root) != nil {
		return symbolState{bad: true}
	}
	var state symbolState
	var walk func(v interface{})
	walk = func(v interface{}) {
		switch t := v.(type) {
		case map[string]interface{}:
			if name, ok := t["Name"].(string); ok && strings.HasPrefix(name, "ERes") {
				if items, ok := t["Items"].([]interface{}); ok && len(items) > 0 {
					allEmpty := true
					for _, it := range items {
						if m, ok2 := it.(map[string]interface{}); ok2 {
							if v2, ok3 := m["Value"]; ok3 && v2 != nil {
								if sv, isStr := v2.(string); !isStr || sv != "" {
									allEmpty = false
								}
							}
						}
					}
					if allEmpty {
						state.bad = true
						if name == "EResUI" {
							state.emptyHUD += len(items)
						}
					}
				}
			}
			for _, val := range t {
				walk(val)
			}
		case []interface{}:
			for _, e := range t {
				walk(e)
			}
		}
	}
	walk(root)
	if state.emptyHUD > 0 {
		state.digest = sha256.Sum256(data)
	}
	return state
}

// snapSymbolServeOK reports whether a snapshot may be HIT-served
// with respect to its symbol. Since the v1.0.20 safety revert
// (measurement section 52) there is NO allowance: a snapshot whose
// stored editorGen symbol is bad is never HIT-served, even when it
// was stored flagged bad, the current symbol is good, the .fcc
// generation matches and no remap is needed -- serving graphs
// compiled from an incomplete registration generation leaves HUD
// assets unregistered at runtime. So this returns !snapBad
// regardless of the other inputs. The extra parameters are retained
// for call-site/table compatibility and are deliberately ignored;
// remove them together with the call site when the gate table is
// next reshaped.
func snapSymbolServeOK(snapBad, metaBad, curBad, sameGen, wouldRemap bool) bool {
	_ = metaBad
	_ = curBad
	_ = sameGen
	_ = wouldRemap
	return !snapBad
}

// waitGoodSymbol polls symbolBad until the symbol file is present and
// well-formed (returns true) or the timeout elapses (returns false).
// The editor rewrites EditorGenSymbol.json around spawns (UI save /
// open); the compiler rewrites it during compile. Polling the
// predicate itself is more robust than watching mtimes, which keep
// moving while the editor finishes regeneration.
func waitGoodSymbol(egenAbs string, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	start := time.Now()
	stable := 0
	prevSig := ""
	for {
		if !symbolBad(egenAbs) {
			return true
		}
		sig := egenSignature(egenAbs)
		if sig != "" && sig == prevSig {
			stable++
		} else {
			stable = 0
		}
		prevSig = sig
		// Bad but completely stable for waitGoodSymbolStablePolls polls and
		// at least waitGoodSymbolMinElapsed: semantic, not transient - stop early.
		if stable >= waitGoodSymbolStablePolls && time.Since(start) >= waitGoodSymbolMinElapsed {
			return false
		}
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(waitStableEgenPoll)
	}
}

// egenSignature fingerprints the editorGen file set (names, sizes,
// mtimes).
func egenSignature(egenAbs string) string {
	entries, err := os.ReadDir(egenAbs)
	if err != nil {
		return ""
	}
	var parts []string
	for _, e := range entries {
		if strings.HasSuffix(strings.ToLower(e.Name()), ".fcc") || strings.EqualFold(e.Name(), editorGenSymbolName) {
			if info, err2 := e.Info(); err2 == nil {
				parts = append(parts, fmt.Sprintf("%s:%d:%d", e.Name(), info.Size(), info.ModTime().UnixNano()))
			}
		}
	}
	return strings.Join(parts, ";")
}

// loadManifest reads and JSON-decodes a ScriptManifest.json into a
// generic map (v1 serve.go helper, used by the HIT manifest gates).
func loadManifest(path string) (map[string]any, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, err
	}
	return m, nil
}
