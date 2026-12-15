// Fingerprint dispositions (builder B1): the literal-level duplicate
// scan (dupscan.go) cannot prove that a look-alike fragment in another
// chunk is the same logic under renamed locals. This pass extracts
// webpack module spans per window chunk (brace-matching over a
// string/comment/template/regex-masked copy of the source, so braces
// inside literals never unbalance a span), then requires every
// signature hit — a module whose id is registered, or whose span
// contains every registered marker — to carry an explicit disposition
// in signatures.json beside the specs:
//
//   - patched:       a selected replacement find occurs inside the span
//   - accepted-miss: deliberately not patched, with a reason
//   - loader:        covered by a named loader module
//
// A declared "patched" that no selected find satisfies, a hit with no
// declaration, a stale declaration matching no hit, and an unbalanced
// span containing a hit all fail strict builds. Dispositions are keyed
// on chunk address (chunk:<id> / name:<prefix>) exactly like spec
// paths, so a Studio update that only rehashes chunk file names keeps
// the registry valid. The registry is seeded from the REA audits
// (docs/history/audits/rea-app-asar-2026-12-15.md module ranges and
// docs/history/audits/v2-asar-loader.md section 2 dispositions D1/D8).
package specs

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// Disposition values allowed in signatures.json.
const (
	DispositionPatched      = "patched"
	DispositionAcceptedMiss = "accepted-miss"
	DispositionLoader       = "loader"
)

// Signature is one registered module fingerprint. A module span is a
// hit when its id is in ModuleIDs (same module id shipped in another
// chunk) or when its text contains every marker (same logic under a
// different module id / renamed locals).
type Signature struct {
	ID        string   `json:"id"`
	ModuleIDs []int    `json:"moduleIds"`
	Markers   []string `json:"markers"`
	Specs     []string `json:"specs,omitempty"`
	Note      string   `json:"note,omitempty"`
}

// SignatureDisposition declares the fate of one signature hit in one
// chunk address (chunk:<id>, name:<prefix>, or a literal leaf path).
type SignatureDisposition struct {
	SignatureID  string `json:"signature"`
	Chunk        string `json:"chunk"`
	ModuleID     int    `json:"moduleId"`
	Disposition  string `json:"disposition"`
	Reason       string `json:"reason,omitempty"`
	LoaderModule string `json:"loaderModule,omitempty"`
}

// SignatureRegistry is the signatures.json document.
type SignatureRegistry struct {
	Signatures   []Signature            `json:"signatures"`
	Dispositions []SignatureDisposition `json:"dispositions"`
}

// IsAuxSpecFile reports whether a *.json file in a specs directory is
// builder auxiliary data (selection, signature registry, anchor
// allowlist) rather than a patch spec. LoadSpecs/ValidateDir skip
// these; staging copies them through like every other *.json.
func IsAuxSpecFile(name string) bool {
	switch name {
	case "active.json", "signatures.json", "anchor-allowlist.json", "dupscan-allowlist.json":
		return true
	}
	return false
}

// LoadSignatureRegistry reads dir/signatures.json. present is false
// when the file does not exist; a present-but-malformed or
// schema-invalid file is an error.
func LoadSignatureRegistry(dir string) (*SignatureRegistry, bool, error) {
	path := filepath.Join(dir, "signatures.json")
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil, false, nil
	}
	if err != nil {
		return nil, true, err
	}
	reg, err := ParseSignatureRegistry(data)
	if err != nil {
		return nil, true, fmt.Errorf("%s: %w", path, err)
	}
	return reg, true, nil
}

// ParseSignatureRegistry decodes and schema-validates a registry
// document (unknown fields are rejected so typos cannot silently
// disable a gate).
func ParseSignatureRegistry(data []byte) (*SignatureRegistry, error) {
	dec := json.NewDecoder(strings.NewReader(string(data)))
	dec.DisallowUnknownFields()
	var reg SignatureRegistry
	if err := dec.Decode(&reg); err != nil {
		return nil, err
	}
	if err := validateSignatureRegistry(&reg); err != nil {
		return nil, err
	}
	return &reg, nil
}

func validateSignatureRegistry(reg *SignatureRegistry) error {
	if len(reg.Signatures) == 0 {
		return fmt.Errorf("signatures must be a non-empty list")
	}
	ids := map[string]bool{}
	for i, s := range reg.Signatures {
		switch {
		case s.ID == "":
			return fmt.Errorf("signatures[%d]: missing id", i)
		case ids[s.ID]:
			return fmt.Errorf("duplicate signature id %q", s.ID)
		case len(s.ModuleIDs) == 0 && len(s.Markers) == 0:
			return fmt.Errorf("signature %q: give moduleIds and/or markers", s.ID)
		}
		ids[s.ID] = true
		for _, id := range s.ModuleIDs {
			if id < 0 {
				return fmt.Errorf("signature %q: negative module id %d", s.ID, id)
			}
		}
		for _, m := range s.Markers {
			if m == "" {
				return fmt.Errorf("signature %q: empty marker", s.ID)
			}
		}
	}
	seen := map[string]bool{}
	for i, d := range reg.Dispositions {
		key := d.SignatureID + "\x00" + d.Chunk + "\x00" + strconv.Itoa(d.ModuleID)
		switch {
		case !ids[d.SignatureID]:
			return fmt.Errorf("dispositions[%d]: unknown signature %q", i, d.SignatureID)
		case d.Chunk == "":
			return fmt.Errorf("dispositions[%d] (%s): missing chunk", i, d.SignatureID)
		case d.ModuleID < 0:
			return fmt.Errorf("dispositions[%d] (%s): negative moduleId", i, d.SignatureID)
		case d.Disposition != DispositionPatched && d.Disposition != DispositionAcceptedMiss && d.Disposition != DispositionLoader:
			return fmt.Errorf("dispositions[%d] (%s): disposition must be patched|accepted-miss|loader, got %q", i, d.SignatureID, d.Disposition)
		case d.Disposition == DispositionAcceptedMiss && d.Reason == "":
			return fmt.Errorf("dispositions[%d] (%s %s#%d): accepted-miss requires a reason", i, d.SignatureID, d.Chunk, d.ModuleID)
		case d.Disposition == DispositionLoader && d.LoaderModule == "":
			return fmt.Errorf("dispositions[%d] (%s %s#%d): loader requires loaderModule", i, d.SignatureID, d.Chunk, d.ModuleID)
		case seen[key]:
			return fmt.Errorf("duplicate disposition for %s %s module %d", d.SignatureID, d.Chunk, d.ModuleID)
		}
		seen[key] = true
	}
	return nil
}

// ModuleSpan is one webpack module factory span inside a chunk text.
// Start/End are byte offsets into the original chunk text (the mask
// preserves length); Unbalanced means brace-matching failed and End
// fell back to the next header (or EOF).
type ModuleSpan struct {
	Chunk      string
	ModuleID   int
	Start      int
	End        int
	Unbalanced bool
}

// webpackModuleRe matches a module-map entry header in masked text:
// numeric (optionally quoted) key, arrow or function factory, opening
// brace. Args are simple identifier lists in webpack output.
var webpackModuleRe = regexp.MustCompile(`(?:^|[{,])\s*"?(\d+)"?\s*:\s*(?:async\s*)?(?:\((?:[^(){}]*)\)\s*=>|function\s*\((?:[^(){}]*)\))\s*\{`)

// ExtractWebpackModules returns the module spans of one chunk text in
// offset order. Brace-matching runs on the masked copy, so braces in
// strings, comments, template text and regex literals do not count;
// template ${...} substitutions keep their braces and stay balanced.
func ExtractWebpackModules(chunk, text string) []ModuleSpan {
	masked := maskJS(text)
	type header struct{ id, start, brace int }
	var headers []header
	for _, m := range webpackModuleRe.FindAllStringSubmatchIndex(masked, -1) {
		id, err := strconv.Atoi(masked[m[2]:m[3]])
		if err != nil {
			continue
		}
		headers = append(headers, header{id: id, start: m[2], brace: m[1] - 1})
	}
	spans := make([]ModuleSpan, 0, len(headers))
	for i, h := range headers {
		end, ok := matchBrace(masked, h.brace)
		unbalanced := !ok
		if ok {
			end++
		} else if i+1 < len(headers) {
			end = headers[i+1].start
		} else {
			end = len(text)
		}
		spans = append(spans, ModuleSpan{Chunk: chunk, ModuleID: h.id, Start: h.start, End: end, Unbalanced: unbalanced})
	}
	return spans
}

func matchBrace(masked string, open int) (int, bool) {
	depth := 0
	for i := open; i < len(masked); i++ {
		switch masked[i] {
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return i, true
			}
		}
	}
	return 0, false
}

// maskJS returns a same-length copy of JS source with string,
// comment, template-text and regex contents blanked to spaces
// (newlines preserved). Code, including template substitutions, is
// kept verbatim. Regex literals are recognised heuristically from
// the previous significant token (a value token means division);
// a misread can only disturb masking after that point, never the
// original text, and hit spans that still fail to balance are
// reported unbalanced instead of being silently trusted.
func maskJS(text string) string {
	b := []byte(text)
	out := make([]byte, len(b))
	copy(out, b)
	blank := func(a, z int) {
		if z > len(out) {
			z = len(out)
		}
		for i := a; i < z; i++ {
			if out[i] != '\n' {
				out[i] = ' '
			}
		}
	}
	type frame struct {
		template  bool
		subst     bool
		depth     int
		lastValue bool
		hasLast   bool
	}
	stack := []frame{{}}
	i := 0
	for i < len(b) {
		top := &stack[len(stack)-1]
		if top.template {
			switch {
			case b[i] == '\\':
				blank(i, i+2)
				i += 2
			case b[i] == '`':
				blank(i, i+1)
				i++
				stack = stack[:len(stack)-1]
				if len(stack) > 0 {
					nt := &stack[len(stack)-1]
					nt.lastValue, nt.hasLast = true, true
				}
			case b[i] == '$' && i+1 < len(b) && b[i+1] == '{':
				i += 2 // keep ${ unmasked: its braces must balance
				stack = append(stack, frame{subst: true, depth: 1})
			default:
				blank(i, i+1)
				i++
			}
			continue
		}
		c := b[i]
		switch {
		case c == ' ' || c == '\t' || c == '\n' || c == '\r':
			i++
		case c == '/' && i+1 < len(b) && b[i+1] == '/':
			j := i
			for j < len(b) && b[j] != '\n' {
				j++
			}
			blank(i, j)
			i = j
		case c == '/' && i+1 < len(b) && b[i+1] == '*':
			j := i + 2
			for j+1 < len(b) && !(b[j] == '*' && b[j+1] == '/') {
				j++
			}
			end := j + 2
			if end > len(b) {
				end = len(b)
			}
			blank(i, end)
			i = end
		case c == '\'' || c == '"':
			j := i + 1
			for j < len(b) {
				if b[j] == '\\' {
					j += 2
					continue
				}
				if b[j] == c {
					j++
					break
				}
				if b[j] == '\n' {
					break
				}
				j++
			}
			if j > len(b) {
				j = len(b)
			}
			blank(i, j)
			top.lastValue, top.hasLast = true, true
			i = j
		case c == '`':
			blank(i, i+1)
			i++
			stack = append(stack, frame{template: true})
		case c == '/':
			if !top.hasLast || !top.lastValue {
				if end, ok := scanRegexLiteral(b, i); ok {
					blank(i, end)
					top.lastValue, top.hasLast = true, true
					i = end
					continue
				}
			}
			i++
			top.lastValue, top.hasLast = false, true
		case isJSIdentStart(c):
			j := i + 1
			for j < len(b) && isJSIdentPart(b[j]) {
				j++
			}
			top.lastValue = !regexAllowingKeyword(string(b[i:j]))
			top.hasLast = true
			i = j
		case c >= '0' && c <= '9':
			j := i + 1
			for j < len(b) && (isJSIdentPart(b[j]) || b[j] == '.') {
				j++
			}
			top.lastValue, top.hasLast = true, true
			i = j
		case c == '{':
			top.depth++
			top.lastValue, top.hasLast = false, true
			i++
		case c == '}':
			i++
			top.lastValue, top.hasLast = true, true
			if top.subst {
				top.depth--
				if top.depth == 0 {
					stack = stack[:len(stack)-1]
				}
			}
		case c == ')' || c == ']':
			i++
			top.lastValue, top.hasLast = true, true
		default:
			i++
			top.lastValue, top.hasLast = false, true
		}
	}
	return string(out)
}

func regexAllowingKeyword(word string) bool {
	switch word {
	case "return", "typeof", "instanceof", "in", "of", "new", "delete", "void", "case", "do", "else", "yield", "await", "throw":
		return true
	}
	return false
}

// scanRegexLiteral scans a regex literal starting at b[i]=='/' and
// returns the offset just past the flags. Character classes and
// escapes are honoured; a newline or EOF means this was not a regex.
func scanRegexLiteral(b []byte, i int) (int, bool) {
	j := i + 1
	inClass := false
	for j < len(b) {
		switch b[j] {
		case '\\':
			j += 2
			continue
		case '[':
			inClass = true
		case ']':
			inClass = false
		case '\n':
			return 0, false
		case '/':
			if !inClass {
				end := j + 1
				for end < len(b) && isJSIdentPart(b[end]) {
					end++
				}
				return end, true
			}
		}
		j++
	}
	return 0, false
}

func isJSIdentStart(c byte) bool {
	return c == '_' || c == '$' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= 0x80
}

func isJSIdentPart(c byte) bool {
	return isJSIdentStart(c) || c >= '0' && c <= '9'
}

// SignatureHit is one signature x chunk x module evaluation result.
type SignatureHit struct {
	SignatureID  string
	ChunkLeaf    string
	ChunkAddress string
	ModuleID     int
	Start        int
	End          int
	Unbalanced   bool
	Disposition  string // declared disposition, "" when none
	Reason       string // accepted-miss reason, loader module, or missing detail
	LoaderModule string
	PatchedBy    []string // "specId#index" whose find occurs in the span
	Missing      string   // non-empty: why this hit fails strict builds
}

// SignatureReport is the full evaluation outcome.
type SignatureReport struct {
	Hits    []SignatureHit
	Missing []SignatureHit
	Stale   []SignatureDisposition
}

// chunkAddressOf renders the stable spec-style address of a leaf:
// chunk:<id> via the runtime map when known, else name:<prefix>, else
// the leaf path itself.
func chunkAddressOf(leaf string, chunks map[string]string) string {
	for id, p := range chunks {
		if p == leaf {
			return "chunk:" + id
		}
	}
	if strings.HasPrefix(leaf, "js/") {
		rest := leaf[len("js/"):]
		if idx := strings.Index(rest, "."); idx > 0 {
			return "name:" + rest[:idx]
		}
	}
	return leaf
}

func nameAddressOf(leaf string) string {
	if strings.HasPrefix(leaf, "js/") {
		rest := leaf[len("js/"):]
		if idx := strings.Index(rest, "."); idx > 0 {
			return "name:" + rest[:idx]
		}
	}
	return leaf
}

type resolvedFind struct {
	specID string
	index  int
	find   string
}

// EvaluateSignatures scans stock window chunks for signature hits and
// resolves each against the registry dispositions and the selected
// specs' replacement finds. chunks is the ChunkMap of blobs (may be
// nil; chunk: paths then simply never resolve to patched evidence,
// and Apply remains the authority that reports resolution errors).
func EvaluateSignatures(selected []*Spec, blobs map[string][]byte, chunks map[string]string, reg *SignatureRegistry) SignatureReport {
	// Selected finds by resolved leaf (patched evidence).
	findsByLeaf := map[string][]resolvedFind{}
	for _, spec := range selected {
		for _, entry := range spec.Files {
			if entry.ReplaceFile != nil {
				continue
			}
			leaf, err := ResolvePath(entry.Path, blobs, chunks)
			if err != nil {
				continue // Apply will surface the resolution error
			}
			for idx, r := range entry.Replacements {
				findsByLeaf[leaf] = append(findsByLeaf[leaf], resolvedFind{spec.ID, idx, r.Find})
			}
		}
	}
	type dispKey struct {
		sig, chunk string
		module     int
	}
	dispByKey := map[dispKey]int{}
	for i, d := range reg.Dispositions {
		dispByKey[dispKey{d.SignatureID, d.Chunk, d.ModuleID}] = i
	}
	used := make([]bool, len(reg.Dispositions))

	leaves := make([]string, 0, len(blobs))
	for p := range blobs {
		if IsWindowJS(p) {
			leaves = append(leaves, p)
		}
	}
	sort.Strings(leaves)
	spansByLeaf := map[string][]ModuleSpan{}
	for _, leaf := range leaves {
		spansByLeaf[leaf] = ExtractWebpackModules(leaf, string(blobs[leaf]))
	}

	var rep SignatureReport
	for _, sig := range reg.Signatures {
		idSet := map[int]bool{}
		for _, id := range sig.ModuleIDs {
			idSet[id] = true
		}
		for _, leaf := range leaves {
			text := string(blobs[leaf])
			addr := chunkAddressOf(leaf, chunks)
			for _, span := range spansByLeaf[leaf] {
				seg := text[span.Start:span.End]
				moduleHit := idSet[span.ModuleID]
				markerHit := len(sig.Markers) > 0
				for _, m := range sig.Markers {
					if !strings.Contains(seg, m) {
						markerHit = false
						break
					}
				}
				if !moduleHit && !markerHit {
					continue
				}
				hit := SignatureHit{
					SignatureID: sig.ID, ChunkLeaf: leaf, ChunkAddress: addr,
					ModuleID: span.ModuleID, Start: span.Start, End: span.End,
					Unbalanced: span.Unbalanced,
				}
				for _, rf := range findsByLeaf[leaf] {
					if rf.find != "" && strings.Contains(seg, rf.find) {
						hit.PatchedBy = append(hit.PatchedBy, fmt.Sprintf("%s#%d", rf.specID, rf.index))
					}
				}
				// Resolve disposition under any stable spelling.
				di := -1
				for _, cand := range []string{addr, leaf, nameAddressOf(leaf)} {
					if idx, ok := dispByKey[dispKey{sig.ID, cand, span.ModuleID}]; ok {
						di = idx
						break
					}
				}
				switch {
				case span.Unbalanced:
					hit.Missing = "module span unbalanced; manual disposition required"
					if di >= 0 {
						used[di] = true
						hit.Disposition = reg.Dispositions[di].Disposition
						hit.Reason = reg.Dispositions[di].Reason
						hit.LoaderModule = reg.Dispositions[di].LoaderModule
					}
				case di < 0:
					hit.Missing = "no disposition declared"
					if len(hit.PatchedBy) > 0 {
						hit.Missing += fmt.Sprintf(" (evidence: %s occur in span — declare patched)", strings.Join(hit.PatchedBy, ", "))
					}
				default:
					used[di] = true
					d := reg.Dispositions[di]
					hit.Disposition = d.Disposition
					hit.Reason = d.Reason
					hit.LoaderModule = d.LoaderModule
					if d.Disposition == DispositionPatched && len(hit.PatchedBy) == 0 {
						hit.Missing = "declared patched but no selected replacement find occurs inside the module span"
					}
					if d.Disposition == DispositionLoader {
						hit.Reason = d.LoaderModule
					}
				}
				rep.Hits = append(rep.Hits, hit)
				if hit.Missing != "" {
					rep.Missing = append(rep.Missing, hit)
				}
			}
		}
	}
	for i, d := range reg.Dispositions {
		if !used[i] {
			rep.Stale = append(rep.Stale, d)
		}
	}
	return rep
}

// PrintSignatureReport writes the B1 evaluation report and returns
// the number of failing items (missing hits + stale dispositions).
func PrintSignatureReport(out io.Writer, rep SignatureReport) int {
	fmt.Fprintf(out, "signature dispositions: %d hit(s), %d missing, %d stale\n", len(rep.Hits), len(rep.Missing), len(rep.Stale))
	for _, h := range rep.Hits {
		status := h.Disposition
		if status == "" {
			status = "undeclared"
		}
		detail := h.Reason
		if h.Missing != "" {
			status = "MISSING"
			detail = h.Missing
		}
		fmt.Fprintf(out, "  [%s] %s module %d span[%d:%d] %s patched-by=%s detail=%s\n",
			h.SignatureID, h.ChunkAddress, h.ModuleID, h.Start, h.End, status,
			strings.Join(h.PatchedBy, ","), detail)
	}
	for _, d := range rep.Stale {
		fmt.Fprintf(out, "  STALE disposition %s %s module %d (%s) matches no hit\n",
			d.SignatureID, d.Chunk, d.ModuleID, d.Disposition)
	}
	return len(rep.Missing) + len(rep.Stale)
}
