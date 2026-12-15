package specs

import (
	"fmt"
	"io"
	"regexp"
	"sort"
	"strings"
)

// Semantic-duplicate scan: port of build_asar.py's scan_duplicates.
// The same source module is often shipped in several chunks under
// renamed locals, so an exact-string anchor can silently patch only
// one copy. This scan reports, per replacement, whether distinctive
// literals or the exact find also occur in other window chunks, and
// whether every such chunk is itself targeted by a selected
// replacement sharing the literal / exact find (coverage is a
// literal-level notion, not proof of semantic equivalence).

// Default scan parameters, matching the Python builder.
const (
	DefaultMinLitLen    = 8
	DefaultDupMaxChunks = 6
)

// DupCandidate is one other-chunk hit for a replacement.
type DupCandidate struct {
	Chunk           string
	MatchedLiterals []string
	Exact           bool
	CoveredBy       []string
	Evidence        string
}

// DupResult is the scan disposition for one replacement entry.
// Path is the authored spec path (chunk:<id>, name:<prefix> or a
// literal leaf); ResolvedPath is the stock leaf it resolves to
// (equal to Path when no resolver is supplied).
type DupResult struct {
	SpecID              string
	Path                string
	ResolvedPath        string
	Index               int
	Find                string
	ExpectedCount       int
	RawLiterals         []string
	DistinctiveLiterals []string
	GenericLiterals     []string
	TargetLiteralCounts map[string]int
	Disposition         string // unique | patched-target | duplicate-found-unpatched
	Reason              string
	Candidates          []DupCandidate
}

// DupReplaceFileRecord marks a replace_file entry skipped by the scan.
type DupReplaceFileRecord struct {
	SpecID string
	Path   string
}

var templateInterpRe = regexp.MustCompile(`\$\{[^}]*\}`)

// ExtractStringLiterals returns quoted literals of length >= minLen
// (in runes) inside a JS fragment. The scanner tracks ', " and `
// quotes honouring backslash escapes; regular strings contribute
// their raw inner text (escapes preserved, matching the chunk source
// representation), and template literals are split on ${...}
// interpolations so renamed-local template copies still match. Regex
// literals are not understood (a quote inside a regex in `find` can
// confuse the scan) — acceptable for anchor fragments, and noted so
// nobody trusts the scan as a parser.
func ExtractStringLiterals(find string, minLen int) []string {
	runes := []rune(find)
	n := len(runes)
	var out []string
	seen := map[string]bool{}
	i := 0
	for i < n {
		c := runes[i]
		if c == '\'' || c == '"' || c == '`' {
			q := c
			j := i + 1
			var buf []rune
			for j < n {
				ch := runes[j]
				if ch == '\\' && j+1 < n {
					buf = append(buf, runes[j], runes[j+1])
					j += 2
					continue
				}
				if ch == q {
					break
				}
				buf = append(buf, ch)
				j++
			}
			inner := string(buf)
			var cands []string
			if q == '`' {
				for _, part := range templateInterpRe.Split(inner, -1) {
					cands = append(cands, part)
				}
			} else {
				cands = []string{inner}
			}
			for _, part := range cands {
				if len([]rune(part)) >= minLen && !seen[part] {
					seen[part] = true
					out = append(out, part)
				}
			}
			i = j + 1
		} else {
			i++
		}
	}
	return out
}

// IsWindowJS reports whether a leaf is an application window chunk:
// every `.js` leaf outside node_modules/.
func IsWindowJS(path string) bool {
	return strings.HasSuffix(path, ".js") && !strings.HasPrefix(path, "node_modules/")
}

var whitespaceRunRe = regexp.MustCompile(`\s+`)

// ContextSnippet returns a whitespace-collapsed ±context snippet
// around the first hit of needle (rune offsets, like Python str).
func ContextSnippet(text, needle string, before, after, limit int) string {
	textRunes := []rune(text)
	needleRunes := []rune(needle)
	idx := indexRunes(textRunes, needleRunes)
	if idx < 0 {
		short := needle
		if r := []rune(short); len(r) > 40 {
			short = string(r[:40])
		}
		return fmt.Sprintf("offset=-1 (needle %s not found)", pyRepr(short))
	}
	lo := idx - before
	if lo < 0 {
		lo = 0
	}
	hi := idx + len(needleRunes) + after
	if hi > len(textRunes) {
		hi = len(textRunes)
	}
	s := whitespaceRunRe.ReplaceAllString(string(textRunes[lo:hi]), " ")
	s = strings.TrimSpace(s)
	if len([]rune(s)) > limit {
		s = string([]rune(s)[:limit]) + "..."
	}
	return fmt.Sprintf("offset=%d context=...%s...", idx, s)
}

func indexRunes(haystack, needle []rune) int {
	if len(needle) == 0 {
		return 0
	}
	for i := 0; i+len(needle) <= len(haystack); i++ {
		match := true
		for j := range needle {
			if haystack[i+j] != needle[j] {
				match = false
				break
			}
		}
		if match {
			return i
		}
	}
	return -1
}

type dupKey struct {
	path, specID string
	index        int
}

// ScanDuplicates scans stock window texts for semantic-duplicate
// candidates of the selected specs' replacements. windowTexts maps
// chunk path -> decoded JS source. resolve maps an authored spec
// path to its stock leaf (nil means identity, for literal paths);
// coverage is computed on resolved leaves so chunk:/name: addressed
// specs are compared like-for-like.
func ScanDuplicates(selected []*Spec, windowTexts map[string]string, minLen, maxChunks int, resolve func(string) string) ([]DupResult, []DupReplaceFileRecord) {
	if resolve == nil {
		resolve = func(p string) string { return p }
	}
	type rawRecord struct {
		result DupResult
	}
	var records []rawRecord
	var rfRecords []DupReplaceFileRecord
	for _, spec := range selected {
		for _, entry := range spec.Files {
			if entry.ReplaceFile != nil {
				rfRecords = append(rfRecords, DupReplaceFileRecord{SpecID: spec.ID, Path: entry.Path})
				continue
			}
			for idx, r := range entry.Replacements {
				records = append(records, rawRecord{result: DupResult{
					SpecID:        spec.ID,
					Path:          entry.Path,
					ResolvedPath:  resolve(entry.Path),
					Index:         idx,
					Find:          r.Find,
					ExpectedCount: r.CountOrDefault(),
					RawLiterals:   ExtractStringLiterals(r.Find, minLen),
				}})
			}
		}
	}

	// literal -> set of window chunks containing it (stock texts).
	// One Aho-Corasick pass over all texts instead of a full scan per
	// literal: distinctive/generic classification only needs
	// presence per chunk, not occurrence counts.
	litChunks := map[string]map[string]bool{}
	{
		distinct := map[string]bool{}
		hasEmpty := false
		for _, rec := range records {
			for _, lit := range rec.result.RawLiterals {
				if lit == "" {
					hasEmpty = true
					continue
				}
				distinct[lit] = true
			}
		}
		for lit := range distinct {
			litChunks[lit] = map[string]bool{}
		}
		if hasEmpty {
			all := map[string]bool{}
			for p := range windowTexts {
				all[p] = true
			}
			litChunks[""] = all
		}
		if len(distinct) > 0 {
			type acNode struct {
				next map[byte]int32
				fail int32
				out  []string
			}
			nodes := []acNode{{next: map[byte]int32{}}}
			for lit := range distinct {
				state := 0
				for i := 0; i < len(lit); i++ {
					c := lit[i]
					nxt, ok := nodes[state].next[c]
					if !ok {
						nxt = int32(len(nodes))
						nodes[state].next[c] = nxt
						nodes = append(nodes, acNode{next: map[byte]int32{}})
					}
					state = int(nxt)
				}
				nodes[state].out = append(nodes[state].out, lit)
			}
			queue := []int{}
			for _, sIdx := range nodes[0].next {
				nodes[sIdx].fail = 0
				queue = append(queue, int(sIdx))
			}
			for len(queue) > 0 {
				v := queue[0]
				queue = queue[1:]
				for c, u := range nodes[v].next {
					f := int(nodes[v].fail)
					for f != 0 {
						if _, ok := nodes[f].next[c]; ok {
							break
						}
						f = int(nodes[f].fail)
					}
					if nxt, ok := nodes[f].next[c]; ok && int(nxt) != int(u) {
						nodes[u].fail = nxt
					} else {
						nodes[u].fail = 0
					}
					nodes[u].out = append(nodes[u].out, nodes[nodes[u].fail].out...)
					queue = append(queue, int(u))
				}
			}
			for p, t := range windowTexts {
				state := 0
				for i := 0; i < len(t); i++ {
					c := t[i]
					for state != 0 {
						if _, ok := nodes[state].next[c]; ok {
							break
						}
						state = int(nodes[state].fail)
					}
					if nxt, ok := nodes[state].next[c]; ok {
						state = int(nxt)
					}
					for _, lit := range nodes[state].out {
						litChunks[lit][p] = true
					}
				}
			}
		}
	}
	for i := range records {
		for _, lit := range records[i].result.RawLiterals {
			n := len(litChunks[lit])
			if n > 0 && n <= maxChunks {
				records[i].result.DistinctiveLiterals = append(records[i].result.DistinctiveLiterals, lit)
			}
			if n > maxChunks {
				records[i].result.GenericLiterals = append(records[i].result.GenericLiterals, lit)
			}
		}
	}

	litTargets := map[string]map[dupKey]bool{}
	exactTargets := map[string]map[dupKey]bool{}
	for _, rec := range records {
		key := dupKey{rec.result.ResolvedPath, rec.result.SpecID, rec.result.Index}
		for _, lit := range rec.result.DistinctiveLiterals {
			if litTargets[lit] == nil {
				litTargets[lit] = map[dupKey]bool{}
			}
			litTargets[lit][key] = true
		}
		if exactTargets[rec.result.Find] == nil {
			exactTargets[rec.result.Find] = map[dupKey]bool{}
		}
		exactTargets[rec.result.Find][key] = true
	}

	chunks := make([]string, 0, len(windowTexts))
	for p := range windowTexts {
		chunks = append(chunks, p)
	}
	sort.Strings(chunks)

	var results []DupResult
	for _, rec := range records {
		r := rec.result
		target := r.ResolvedPath
		var candidates []DupCandidate
		for _, chunk := range chunks {
			if chunk == target {
				continue
			}
			text := windowTexts[chunk]
			var matched []string
			for _, lit := range r.DistinctiveLiterals {
				if litChunks[lit][chunk] {
					matched = append(matched, lit)
				}
			}
			exact := strings.Contains(text, r.Find)
			var isCandidate bool
			switch {
			case exact:
				isCandidate = true
			case len(matched) == 0:
				isCandidate = false
			case len(r.DistinctiveLiterals) <= 1 || len(matched) >= 2:
				isCandidate = true
			}
			if !isCandidate {
				continue
			}
			selfKey := dupKey{target, r.SpecID, r.Index}
			coveredSet := map[string]bool{}
			for _, lit := range matched {
				for key := range litTargets[lit] {
					if key.path == chunk && key != selfKey {
						coveredSet[fmt.Sprintf("%s#%d", key.specID, key.index)] = true
					}
				}
			}
			if exact {
				for key := range exactTargets[r.Find] {
					if key.path == chunk && key != selfKey {
						coveredSet[fmt.Sprintf("%s#%d (exact)", key.specID, key.index)] = true
					}
				}
			}
			coveredBy := make([]string, 0, len(coveredSet))
			for c := range coveredSet {
				coveredBy = append(coveredBy, c)
			}
			sort.Strings(coveredBy)
			needle := r.Find
			if len(matched) > 0 {
				needle = matched[0]
			} else if nr := []rune(needle); len(nr) > 60 {
				needle = string(nr[:60])
			}
			candidates = append(candidates, DupCandidate{
				Chunk:           chunk,
				MatchedLiterals: matched,
				Exact:           exact,
				CoveredBy:       coveredBy,
				Evidence:        ContextSnippet(text, needle, 60, 60, 180),
			})
		}
		uncovered := false
		for _, c := range candidates {
			if len(c.CoveredBy) == 0 {
				uncovered = true
				break
			}
		}
		switch {
		case uncovered:
			r.Disposition = "duplicate-found-unpatched"
			r.Reason = "uncovered candidate chunk(s)"
		case len(candidates) > 0:
			r.Disposition = "patched-target"
			r.Reason = "every candidate chunk covered by a sharing replacement"
		default:
			r.Disposition = "unique"
			switch {
			case len(r.RawLiterals) == 0:
				r.Reason = "no quoted literals >= min length in find (no signal)"
			case len(r.DistinctiveLiterals) == 0:
				r.Reason = "only generic literals (in > max_chunks chunks)"
			default:
				r.Reason = "distinctive literals only in target chunk"
			}
		}
		targetText := windowTexts[target]
		r.TargetLiteralCounts = map[string]int{}
		for _, lit := range r.RawLiterals {
			r.TargetLiteralCounts[lit] = strings.Count(targetText, lit)
		}
		r.Candidates = candidates
		results = append(results, r)
	}
	return results, rfRecords
}

// PrintDuplicateReport writes the scan report in the Python builder's
// format and returns the number of unpatched records.
func PrintDuplicateReport(out io.Writer, results []DupResult, rfRecords []DupReplaceFileRecord, nWindow, minLen, maxChunks int) int {
	counts := map[string]int{}
	unpatched := 0
	for _, r := range results {
		counts[r.Disposition]++
		if r.Disposition == "duplicate-found-unpatched" {
			unpatched++
		}
	}
	fmt.Fprintf(out, "duplicate scan: %d replacement(s) over %d window JS leaves (min-lit-len=%d, distinctive=literal in <=%d chunks)\n",
		len(results), nWindow, minLen, maxChunks)
	fmt.Fprintln(out, "  dispositions: unique = literals/exact anchor only in target chunk; "+
		"patched-target = also in other chunk(s) but every one is patched by a "+
		"sharing replacement; duplicate-found-unpatched = WARN, uncovered candidate(s)")
	fmt.Fprintf(out, "  summary: unique=%d patched-target=%d duplicate-found-unpatched=%d replace_file-skipped=%d\n",
		counts["unique"], counts["patched-target"], counts["duplicate-found-unpatched"], len(rfRecords))

	for _, r := range results {
		if r.Disposition != "duplicate-found-unpatched" {
			continue
		}
		fmt.Fprintf(out, "WARN DUPLICATE-FOUND-UNPATCHED [%s] %s#%d count=%d distinctive_literals=%s\n",
			r.SpecID, r.Path, r.Index, r.ExpectedCount, pyReprList(r.DistinctiveLiterals))
		fmt.Fprintf(out, "    find[:110]=%s\n", pyRepr(string([]rune(r.Find)[:minIntRunes(r.Find, 110)])))
		for _, c := range r.Candidates {
			tag := "UNPATCHED"
			if len(c.CoveredBy) > 0 {
				tag = "covered_by=" + strings.Join(c.CoveredBy, ",")
			}
			fmt.Fprintf(out, "    candidate %s matched=%s exact=%v %s\n", c.Chunk, pyReprList(c.MatchedLiterals), c.Exact, tag)
			fmt.Fprintf(out, "      %s\n", c.Evidence)
		}
	}

	fmt.Fprintln(out, "per-replacement dispositions:")
	for _, r := range results {
		var candParts []string
		for _, c := range r.Candidates {
			tag := "UNPATCHED"
			if len(c.CoveredBy) > 0 {
				tag = "covered:" + strings.Join(c.CoveredBy, ",")
			}
			candParts = append(candParts, fmt.Sprintf("%s[%s]", c.Chunk, tag))
		}
		cand := strings.Join(candParts, ", ")
		if cand == "" {
			cand = "-"
		}
		fmt.Fprintf(out, "  [%s] %s#%d %s (%s) lits=%s other_chunks=%s\n",
			r.SpecID, r.Path, r.Index, r.Disposition, r.Reason, pyReprList(r.RawLiterals), cand)
	}
	for _, rf := range rfRecords {
		fmt.Fprintf(out, "  [%s] %s skip:replace_file (no find scan)\n", rf.SpecID, rf.Path)
	}
	return unpatched
}

func minIntRunes(s string, n int) int {
	if len([]rune(s)) < n {
		return len([]rune(s))
	}
	return n
}

// pyRepr renders a string approximately like Python repr() (single
// quotes preferred). Report output is for humans; dispositions, not
// quoting style, are the contract.
func pyRepr(s string) string {
	var b strings.Builder
	b.WriteByte('\'')
	for _, r := range s {
		switch r {
		case '\'':
			b.WriteString(`\'`)
		case '\\':
			b.WriteString(`\\`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		default:
			if r < 0x20 || r == 0x7f {
				fmt.Fprintf(&b, `\x%02x`, r)
			} else {
				b.WriteRune(r)
			}
		}
	}
	b.WriteByte('\'')
	return b.String()
}

func pyReprList(items []string) string {
	parts := make([]string, len(items))
	for i, s := range items {
		parts[i] = pyRepr(s)
	}
	return "[" + strings.Join(parts, ", ") + "]"
}
