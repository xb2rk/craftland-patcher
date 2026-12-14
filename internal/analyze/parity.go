// Package analyze holds the ported tools/ diagnostic reporters
// (shadow parity, FE build-log timing, GIF/HUD verification). These
// are read-only analysis tools; output formats intentionally mirror
// the Python originals so before/after comparisons stay one command.
package analyze

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

var fullVerdicts = map[string]bool{
	"baseline-stored": true, "gate-blocked": true, "full-stored": true,
	"full-nostore": true, "lock-timeout-fallback": true,
	"hash-incomplete": true, "store-failed": true,
}

// FamV1 classifies a v1 verdict into hit/pass/full/delegate/unknown.
func FamV1(verdict *string) string {
	if verdict == nil {
		return "unknown:None"
	}
	v := *verdict
	switch {
	case v == "HIT":
		return "hit"
	case v == "PASS":
		return "pass"
	case v == "delegate-direct":
		return "delegate"
	case strings.HasPrefix(v, "fallback-"):
		return "full"
	case fullVerdicts[v]:
		return "full"
	default:
		return "unknown:" + v
	}
}

// FamV2 classifies a v2 would-verdict into hit/full/delegate/unknown.
func FamV2(would *string) string {
	if would == nil || *would == "" {
		if would == nil {
			return "unknown:None"
		}
		return "unknown:"
	}
	v := *would
	switch {
	case v == "HIT":
		return "hit"
	case v == "delegate-direct":
		return "delegate"
	case strings.HasPrefix(v, "fallback-") || fullVerdicts[v]:
		return "full"
	default:
		return "unknown:" + v
	}
}

type jsonRecord map[string]any

func loadJSONLines(path string) []jsonRecord {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var out []jsonRecord
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var rec jsonRecord
		if err := json.Unmarshal([]byte(line), &rec); err == nil {
			out = append(out, rec)
		}
	}
	return out
}

func tsOf(rec jsonRecord) string {
	ts, _ := rec["ts"].(string)
	if strings.Contains(ts, "T") {
		part := strings.SplitN(ts, "T", 2)[1]
		if len(part) > 8 {
			return part[:8]
		}
		return part
	}
	if len(ts) > 8 {
		return ts[:8]
	}
	return ts
}

func strField(rec jsonRecord, key string) *string {
	if v, ok := rec[key].(string); ok {
		return &v
	}
	return nil
}

func strOrNil(rec jsonRecord, key string) any {
	if v, ok := rec[key].(string); ok {
		return v
	}
	return nil
}

func pyValueRepr(v any) string {
	switch t := v.(type) {
	case nil:
		return "None"
	case string:
		return pyRepr(t)
	default:
		return fmt.Sprintf("%v", t)
	}
}

func pyRepr(s string) string {
	var b strings.Builder
	b.WriteByte('\'')
	for _, r := range s {
		switch r {
		case '\'':
			b.WriteString(`\'`)
		case '\\':
			b.WriteString(`\\`)
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('\'')
	return b.String()
}

func pyTuple(items ...any) string {
	parts := make([]string, len(items))
	for i, it := range items {
		parts[i] = pyValueRepr(it)
	}
	return "(" + strings.Join(parts, ", ") + ")"
}

// ParityReport aligns v2 shadow decisions with v1 executor verdicts
// and writes the agreement report to out. It always returns 0,
// mirroring the Python tool (divergences are reported, not gated).
func ParityReport(cacheRoot, since string, out io.Writer) int {
	if cacheRoot == "" {
		home, _ := os.UserHomeDir()
		cacheRoot = filepath.Join(home, "AppData", "Local", "craftland-fccompile-cache")
	}
	var v1, v2 []jsonRecord
	for _, r := range loadJSONLines(filepath.Join(cacheRoot, "shadow-log.jsonl")) {
		if tsOf(r) >= since {
			if w, _ := r["wrapper"].(string); w != "2.0.0-shadow" {
				v1 = append(v1, r)
			}
		}
	}
	for _, r := range loadJSONLines(filepath.Join(cacheRoot, "shadow-v2.jsonl")) {
		if tsOf(r) >= since {
			if m, _ := r["mode"].(string); m == "shadow" {
				v2 = append(v2, r)
			}
		}
	}
	key12 := func(r jsonRecord) string {
		if v, ok := r["key12"].(string); ok && v != "" {
			return v
		}
		k, _ := r["key"].(string)
		runes := []rune(k)
		if len(runes) > 12 {
			return string(runes[:12])
		}
		return k
	}
	g1 := map[string][]jsonRecord{}
	g2 := map[string][]jsonRecord{}
	for _, r := range v1 {
		g1[key12(r)] = append(g1[key12(r)], r)
	}
	for _, r := range v2 {
		g2[key12(r)] = append(g2[key12(r)], r)
	}
	keySet := map[string]bool{}
	for k := range g1 {
		keySet[k] = true
	}
	for k := range g2 {
		keySet[k] = true
	}
	var keys []string
	for k := range keySet {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	paired, agree, equiv := 0, 0, 0
	var divergences []string
	for _, k := range keys {
		a1, a2 := g1[k], g2[k]
		if len(a1) != len(a2) {
			divergences = append(divergences, pyTuple(k, "COUNT", fmt.Sprintf("v1=%d v2=%d", len(a1), len(a2))))
		}
		n := min(len(a1), len(a2))
		for i := 0; i < n; i++ {
			paired++
			f1 := FamV1(strField(a1[i], "verdict"))
			would := strField(a2[i], "wouldVerdict")
			if would == nil {
				would = strField(a2[i], "verdict")
			}
			f2 := FamV2(would)
			if f1 == "pass" {
				equiv++
				continue
			}
			if f1 == f2 {
				agree++
			} else {
				reasons := ""
				if rs, ok := a2[i]["reasons"].([]any); ok {
					var ss []string
					for _, r := range rs {
						ss = append(ss, fmt.Sprintf("%v", r))
					}
					reasons = strings.Join(ss, ",")
				}
				divergences = append(divergences, pyTuple(
					tsOf(a1[i])+" "+k,
					strOrNil(a1[i], "verdict"),
					strOrNil(a2[i], "wouldVerdict"),
					reasons,
				))
			}
		}
	}
	denom := paired - equiv
	pct := 0.0
	if denom != 0 {
		pct = 100.0 * float64(agree) / float64(denom)
	}
	fmt.Fprintf(out, "window since=%s v1=%d v2shadow=%d paired=%d equivPASS=%d\n", since, len(v1), len(v2), paired, equiv)
	fmt.Fprintf(out, "agreement: %d/%d = %.1f%%\n", agree, denom, pct)
	for _, d := range divergences[:min(40, len(divergences))] {
		fmt.Fprintf(out, " DIVERGE: %s\n", d)
	}
	if len(divergences) > 40 {
		fmt.Fprintf(out, " ... and %d more\n", len(divergences)-40)
	}
	return 0
}
