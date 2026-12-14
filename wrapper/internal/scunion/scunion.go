package scunion

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
)

// scunion: StringCollection (SC) set-level oracle for parallel iso
// shards. The sequential merge path only serves when the SC literal
// set is unchanged (mergeiso.go byte gate); this file enforces the
// same contract at set level across subset shard compiles, whose SC
// files are necessarily subsets of prev. Blobs carry literals inline
// and never index into SC, so no blob remap is involved: the final
// output serves the prev SC bytes when this oracle passes.
//
// Normalization rule (documented choice): Key is
// Input + "\x00" + normalized Position, where the Position file part
// (split off a trailing ":line:col" when both suffix parts are
// numeric) is normalized via NormalizeFile (slash form, leading
// "./" stripped) and the ":line:col" suffix is reattached verbatim.
// Line/col are therefore significant: a literal that moved lines is
// a different key and fails the subset check (same effect as the
// sequential byte gate).

// Entry is one StringCollection entry (real schema). The fake
// compiler schema carries bare literals with no Position.
type Entry struct {
	Input    string
	Position string
}

// Parse parses a StringCollection.json payload. It
// accepts the real schema with a top-level Collection list of
// Input/Position objects and the fake-compiler schema with a top-level
// "strings" list (fakeSchema=true, Position=""). Anything else is an
// error.
func Parse(data []byte) (entries []Entry, fakeSchema bool, err error) {
	var probe map[string]json.RawMessage
	if err := json.Unmarshal(data, &probe); err != nil {
		return nil, false, fmt.Errorf("stringcollection: %w", err)
	}
	if raw, ok := probe["Collection"]; ok {
		var coll []struct {
			Input    string
			Position string
		}
		if err := json.Unmarshal(raw, &coll); err != nil {
			return nil, false, fmt.Errorf("stringcollection Collection: %w", err)
		}
		out := make([]Entry, 0, len(coll))
		for _, c := range coll {
			out = append(out, Entry{Input: c.Input, Position: c.Position})
		}
		return out, false, nil
	}
	if raw, ok := probe["strings"]; ok {
		var lits []string
		if err := json.Unmarshal(raw, &lits); err != nil {
			return nil, false, fmt.Errorf("stringcollection strings: %w", err)
		}
		out := make([]Entry, 0, len(lits))
		for _, s := range lits {
			out = append(out, Entry{Input: s, Position: ""})
		}
		return out, true, nil
	}
	return nil, false, fmt.Errorf("stringcollection: unrecognized schema")
}

// NormalizeFile converts p to slash form and strips a leading "./".
func NormalizeFile(p string) string {
	return strings.TrimPrefix(filepath.ToSlash(p), "./")
}

// splitSCPosition splits a Position of the form "file:line:col" into
// the file part and the ":line:col" suffix. The suffix is split off
// only when both trailing colon-separated parts are numeric (rsplit
// on ":" twice); otherwise the whole string is the file part.
func splitSCPosition(pos string) (file, suffix string) {
	i := strings.LastIndex(pos, ":")
	if i < 0 || !isDigitsOnly(pos[i+1:]) {
		return pos, ""
	}
	j := strings.LastIndex(pos[:i], ":")
	if j < 0 || !isDigitsOnly(pos[j+1:i]) {
		return pos, ""
	}
	return pos[:j], pos[j:]
}

// FileOfPosition returns the normalized source file a Position
// refers to, without its ":line:col" suffix.
func FileOfPosition(pos string) string {
	file, _ := splitSCPosition(pos)
	return NormalizeFile(file)
}

// scNormalizedPosition returns Position with its file part
// normalized (see the normalization rule at the top of this file).
func scNormalizedPosition(pos string) string {
	file, suffix := splitSCPosition(pos)
	return NormalizeFile(file) + suffix
}

// Key is the set identity of an entry: literal plus normalized
// position (fake-schema entries have an empty position).
func Key(e Entry) string {
	return e.Input + "\x00" + scNormalizedPosition(e.Position)
}

func scSetsEqual(a, b map[string]bool) bool {
	if len(a) != len(b) {
		return false
	}
	for k := range a {
		if !b[k] {
			return false
		}
	}
	return true
}

// UnionCheck enforces the sequential SC contract for shard compiles.
//
// Fake schema: shard SCs are contracts-only, so the union of shard
// inputs must equal the prev input set exactly.
//
// Real schema: (a) subset - every shard entry must already exist in
// prev (by Key); the first violating shard is reported. (b) union -
// expected = {prev entries whose file was staged in no shard} union
// {all shard entries} must reproduce the prev set exactly, so a
// literal dropped from a staged file fails even if it passes subset.
//
// Returns (-1, "", "") on success, (i, "subset", sample) or
// (-1, "union", sample) on failure; sample describes the first
// offending entry for observability. Pure: no I/O.
func UnionCheck(prev []Entry, fake bool, shardSCs [][]Entry, stagedFiles []map[string]bool) (badShard int, reason string, sample string) {
	if fake {
		prevInputs := map[string]bool{}
		for _, e := range prev {
			prevInputs[e.Input] = true
		}
		unionInputs := map[string]bool{}
		for _, shard := range shardSCs {
			for _, e := range shard {
				unionInputs[e.Input] = true
			}
		}
		if scSetsEqual(prevInputs, unionInputs) {
			return -1, "", ""
		}
		return -1, "union", ""
	}

	prevSet := map[string]bool{}
	for _, e := range prev {
		prevSet[Key(e)] = true
	}
	// (a) subset, in shard order for a deterministic report.
	for i, shard := range shardSCs {
		for _, e := range shard {
			if !prevSet[Key(e)] {
				return i, "subset", fmt.Sprintf("%q @ %s", e.Input, e.Position)
			}
		}
	}
	// (b) union reconstruction.
	stagedUnion := map[string]bool{}
	for _, files := range stagedFiles {
		for f := range files {
			stagedUnion[NormalizeFile(f)] = true
		}
	}
	expected := map[string]bool{}
	for _, e := range prev {
		if !stagedUnion[FileOfPosition(e.Position)] {
			expected[Key(e)] = true
		}
	}
	for _, shard := range shardSCs {
		for _, e := range shard {
			expected[Key(e)] = true
		}
	}
	if scSetsEqual(expected, prevSet) {
		return -1, "", ""
	}
	for k := range prevSet {
		if !expected[k] {
			return -1, "union", "missing:" + k
		}
	}
	for k := range expected {
		if !prevSet[k] {
			return -1, "union", "extra:" + k
		}
	}
	return -1, "union", ""
}

// ExtractSource scans one source file for double-quoted
// string literals that the compiler collects into StringCollection:
// non-empty literals outside function bodies (file-scope consts,
// typed declarations and initializer tables), excluding import
// path literals. Position col is the 0-based byte offset of the
// opening quote in its line, matching the compiler convention
// (verified against all 731 prev-generation SC entries of DigAPet).
// Line comments, block comments and single-quoted char literals are
// skipped. Escape decoding covers the n, t and r escapes; any other
// escape keeps the escaped char verbatim. Mismatches against prev
// SC fail closed downstream.
func ExtractSource(data []byte, relPath string) []Entry {
	rel := NormalizeFile(relPath)
	var out []Entry
	line := 1
	lineStart := 0
	depth := 0
	inFunc := false
	funcDepth := 0
	pendingFunc := false
	atLineStart := true
	i := 0
	for i < len(data) {
		c := data[i]
		switch {
		case c == 10:
			line++
			i++
			lineStart = i
			atLineStart = true
		case c == 47 && i+1 < len(data) && data[i+1] == 47:
			atLineStart = false
			for i < len(data) && data[i] != 10 {
				i++
			}
		case c == 47 && i+1 < len(data) && data[i+1] == 42:
			atLineStart = false
			i += 2
			for i+1 < len(data) && !(data[i] == 42 && data[i+1] == 47) {
				if data[i] == 10 {
					line++
					i++
					lineStart = i
					atLineStart = true
				} else {
					i++
					atLineStart = false
				}
			}
			if i+1 < len(data) {
				i += 2
				atLineStart = false
			}
		case c == 39:
			atLineStart = false
			i++
			for i < len(data) && data[i] != 39 && data[i] != 10 {
				if data[i] == 92 {
					i++
				}
				i++
			}
			if i < len(data) && data[i] == 39 {
				i++
			}
		case c == 34:
			col := i - lineStart
			startLine := line
			segBytes := data[lineStart : lineStart+col]
			for len(segBytes) > 0 && (segBytes[len(segBytes)-1] == 32 || segBytes[len(segBytes)-1] == 9) {
				segBytes = segBytes[:len(segBytes)-1]
			}
			word := ""
			for j := len(segBytes) - 1; j >= 0; j-- {
				cc := segBytes[j]
				if (cc >= 97 && cc <= 122) || (cc >= 65 && cc <= 90) || (cc >= 48 && cc <= 57) || cc == 95 {
					word = string(cc) + word
				} else {
					break
				}
			}
			isImport := word == "import" || word == "from"
			i++
			var sb strings.Builder
			for i < len(data) && data[i] != 34 && data[i] != 10 {
				if data[i] == 92 && i+1 < len(data) {
					switch data[i+1] {
					case 110:
						sb.WriteByte(10)
					case 116:
						sb.WriteByte(9)
					case 114:
						sb.WriteByte(13)
					default:
						sb.WriteByte(data[i+1])
					}
					i += 2
					continue
				}
				sb.WriteByte(data[i])
				i++
			}
			if i < len(data) && data[i] == 34 {
				i++
			}
			atLineStart = false
			if !inFunc && !isImport && sb.Len() > 0 {
				out = append(out, Entry{Input: sb.String(), Position: fmt.Sprintf("%s:%d:%d", rel, startLine, col)})
			}
		case c == 123:
			depth++
			if pendingFunc {
				inFunc = true
				funcDepth = depth
				pendingFunc = false
			}
			i++
			atLineStart = false
		case c == 125:
			depth--
			if inFunc && depth < funcDepth {
				inFunc = false
			}
			pendingFunc = false
			i++
			atLineStart = false
		case (c >= 97 && c <= 122) || (c >= 65 && c <= 90) || c == 95:
			j := i
			for j < len(data) {
				cc := data[j]
				if (cc >= 97 && cc <= 122) || (cc >= 65 && cc <= 90) || (cc >= 48 && cc <= 57) || cc == 95 {
					j++
				} else {
					break
				}
			}
			if atLineStart && string(data[i:j]) == "func" {
				pendingFunc = true
			}
			i = j
			atLineStart = false
		case c == 32 || c == 9 || c == 13:
			i++
		default:
			i++
			atLineStart = false
		}
	}
	return out
}

func isDigitsOnly(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}
