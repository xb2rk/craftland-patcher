package loader

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"craftland/internal/asar"
	"craftland/internal/pathutil"
	"craftland/internal/specs"
)

// AnchorsOptions configures VerifyAnchors.
type AnchorsOptions struct {
	StockPath string
	SpecPath  string
	Out       io.Writer
}

// InfoCatalog holds the design-doc anchors not used by the prototype
// spec (INFO only, never fatal), plus the original warn-off find.
var InfoCatalog = [][2]string{
	{"M2-open", "createScheme(e,t=__dirname){d.protocol.handle(e,(async n=>{"},
	{"M2-close", "u}})}))}initModule(){"},
	{"M-fallback", "d.app.whenReady().then((()=>{"},
	{"R1-game", "(()=>{var e={363:(e,t,i)=>{"},
	{"R1-index", "(()=>{var e={196:(e,t,a)=>{"},
	{"R-tail-editor", "//# sourceMappingURL=editorview.fb057455.js.map"},
	{"warn-off original find", `console.warn("Send UpdateResourceByData to Unity",e.name,e.uuid,e.type,e.data?.substring(0,64))`},
}

// VerifyAnchors asserts every loader spec find occurs exactly count
// times in its target leaf and globally across window JS leaves.
func VerifyAnchors(opts AnchorsOptions) error {
	out := opts.Out
	if out == nil {
		out = io.Discard
	}
	if _, err := os.Stat(opts.StockPath); err != nil {
		return fmt.Errorf("stock asar not found: %s", opts.StockPath)
	}
	if _, err := os.Stat(opts.SpecPath); err != nil {
		return fmt.Errorf("spec not found: %s (run go run ./cmd/crafttool loader gen-spec first)", opts.SpecPath)
	}
	specData, err := os.ReadFile(opts.SpecPath)
	if err != nil {
		return err
	}
	var spec specs.Spec
	if err := json.Unmarshal(specData, &spec); err != nil {
		return fmt.Errorf("%s: invalid JSON: %v", opts.SpecPath, err)
	}
	raw, err := os.ReadFile(opts.StockPath)
	if err != nil {
		return err
	}
	parsed, err := asar.Parse(raw)
	if err != nil {
		return err
	}
	blobs, err := parsed.ExtractBlobs(raw)
	if err != nil {
		return err
	}
	var jsLeaves []string
	for p := range parsed.Leaves {
		if strings.HasSuffix(p, ".js") && !strings.Contains(p, "node_modules/") {
			jsLeaves = append(jsLeaves, p)
		}
	}
	sort.Strings(jsLeaves)
	stockSum := sha256.Sum256(raw)
	fmt.Fprintf(out, "stock: %s\n", opts.StockPath)
	fmt.Fprintf(out, "stock size: %d bytes  sha256: %s\n", len(raw), hex.EncodeToString(stockSum[:]))
	fmt.Fprintf(out, "leaves: %d total, %d window .js (excl. node_modules)\n", len(parsed.Leaves), len(jsLeaves))
	fmt.Fprintf(out, "spec: %s (id=%s)\n\n", opts.SpecPath, spec.ID)

	chunkMap, _ := specs.ChunkMap(blobs)
	failures := 0
	for _, entry := range spec.Files {
		path, rerr := specs.ResolvePath(entry.Path, blobs, chunkMap)
		if rerr != nil {
			fmt.Fprintf(out, "FAIL target leaf missing in stock: %s (%v)\n", entry.Path, rerr)
			failures++
			continue
		}
		blob, ok := blobs[path]
		if !ok {
			fmt.Fprintf(out, "FAIL target leaf missing in stock: %s\n", path)
			failures++
			continue
		}
		for _, r := range entry.Replacements {
			expected := r.CountOrDefault()
			targetCount := bytes.Count(blob, []byte(r.Find))
			var hits [][2]any
			global := 0
			for _, p := range jsLeaves {
				if c := bytes.Count(blobs[p], []byte(r.Find)); c > 0 {
					hits = append(hits, [2]any{p, c})
					global += c
				}
			}
			ok := targetCount == expected && global == expected
			status := "OK  "
			if !ok {
				status = "FAIL"
				failures++
			}
			fmt.Fprintf(out, "%s %s  target_count=%d expected=%d global_js_count=%d hits=%s\n",
				status, path, targetCount, expected, global, pyHits(hits))
			findPreview := r.Find
			if runes := []rune(findPreview); len(runes) > 110 {
				findPreview = string(runes[:110])
			}
			fmt.Fprintf(out, "     find: %s\n", pyReprString(findPreview))
		}
	}
	fmt.Fprintln(out, "\nINFO catalog (design-doc anchors not in prototype spec; non-fatal):")
	for _, item := range InfoCatalog {
		label, anchor := item[0], item[1]
		var hits [][2]any
		global := 0
		for _, p := range jsLeaves {
			if c := bytes.Count(blobs[p], []byte(anchor)); c > 0 {
				hits = append(hits, [2]any{p, c})
				global += c
			}
		}
		fmt.Fprintf(out, "  INFO %-28s global_js_count=%d hits=%s\n", label, global, pyHits(hits))
	}
	fmt.Fprintln(out, "")
	if failures > 0 {
		return fmt.Errorf("ANCHOR VERIFY FAILED: %d required anchor(s) failed", failures)
	}
	fmt.Fprintln(out, "ANCHOR VERIFY OK: every loader find occurs exactly once in its target chunk and globally in window JS")
	return nil
}

func pyHits(hits [][2]any) string {
	parts := make([]string, len(hits))
	for i, h := range hits {
		parts[i] = fmt.Sprintf("(%s, %v)", pyReprString(h[0].(string)), h[1])
	}
	return "[" + strings.Join(parts, ", ") + "]"
}

// VerifyOptions configures VerifyCandidate.
type VerifyOptions struct {
	OutputDir     string
	LoaderDir     string
	StockPath     string
	CandidatePath string
	SpecPath      string
	ReportPath    string
	Out           io.Writer
}

var commonStrings = []string{"_patchmods", "manifest.json", "DISABLE", "manifest unparseable"}

var mainStrings = append(append([]string{}, commonStrings...),
	"__patchLoaderMainV2", "main: no _patchmods manifest found", "main: DISABLE present", "wrapProtocol")

var rendererStrings = append(append([]string{}, commonStrings...),
	"__patchLoaderRendererV2", "__patchWR", "987654",
	"renderer: no _patchmods manifest found", "renderer: DISABLE present", "webpackChunkFE")

var externalMarkers = [][]byte{
	[]byte("__patchmodDedupe"),
	[]byte("compile-dedupe"),
	[]byte("__patchmodWarnOff"),
	[]byte(`Send UpdateResourceByData to Unity"]`),
}

type verifyCheck struct {
	Check  string `json:"check"`
	OK     bool   `json:"ok"`
	Detail string `json:"detail"`
}

type nodeCheckResult struct {
	Path     string `json:"path"`
	ExitCode int    `json:"exit_code"`
	OK       bool   `json:"ok"`
	Chunk    string `json:"chunk"`
}

type verifyReport struct {
	Stock struct {
		Path   string `json:"path"`
		Size   int    `json:"size"`
		SHA256 string `json:"sha256"`
		Leaves int    `json:"leaves"`
	} `json:"stock"`
	Candidate2 struct {
		Path   string `json:"path"`
		Size   int    `json:"size"`
		SHA256 string `json:"sha256"`
		Leaves int    `json:"leaves"`
	} `json:"candidate2"`
	ExpectedDifferingLeaves []string          `json:"expected_differing_leaves"`
	DifferingLeaves         []string          `json:"differing_leaves"`
	Checks                  []verifyCheck     `json:"checks"`
	NodeChecks              []nodeCheckResult `json:"node_checks"`
	OK                      bool              `json:"ok"`
	Failures                []string          `json:"failures"`
}

// VerifyCandidate proves a loader candidate is stock + loader spec
// only (7 checks mirroring verify_candidate.py) and writes the JSON
// report. It returns a non-nil error after writing the report when
// any check fails.
func VerifyCandidate(opts VerifyOptions) error {
	out := opts.Out
	if out == nil {
		out = io.Discard
	}
	if _, err := os.Stat(opts.StockPath); err != nil {
		return fmt.Errorf("stock not found: %s", opts.StockPath)
	}
	if _, err := os.Stat(opts.CandidatePath); err != nil {
		return fmt.Errorf("candidate2 not found: %s", opts.CandidatePath)
	}
	if _, err := os.Stat(opts.SpecPath); err != nil {
		return fmt.Errorf("spec not found: %s", opts.SpecPath)
	}
	specData, err := os.ReadFile(opts.SpecPath)
	if err != nil {
		return err
	}
	var spec specs.Spec
	if err := json.Unmarshal(specData, &spec); err != nil {
		return err
	}
	stockRaw, err := os.ReadFile(opts.StockPath)
	if err != nil {
		return err
	}
	candRaw, err := os.ReadFile(opts.CandidatePath)
	if err != nil {
		return err
	}
	stockSum := sha256.Sum256(stockRaw)
	candSum := sha256.Sum256(candRaw)
	stockSHA := hex.EncodeToString(stockSum[:])
	candSHA := hex.EncodeToString(candSum[:])
	sParsed, err := asar.Parse(stockRaw)
	if err != nil {
		return err
	}
	cParsed, err := asar.Parse(candRaw)
	if err != nil {
		return err
	}
	sBlobs, err := sParsed.ExtractBlobs(stockRaw)
	if err != nil {
		return err
	}
	cBlobs, err := cParsed.ExtractBlobs(candRaw)
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "stock:      %s (%d bytes, sha256 %s)\n", opts.StockPath, len(stockRaw), stockSHA)
	fmt.Fprintf(out, "candidate2: %s (%d bytes, sha256 %s)\n", opts.CandidatePath, len(candRaw), candSHA)
	fmt.Fprintf(out, "leaves: stock %d, candidate2 %d\n", len(sParsed.Leaves), len(cParsed.Leaves))

	var report verifyReport
	report.Stock.Path = opts.StockPath
	report.Stock.Size = len(stockRaw)
	report.Stock.SHA256 = stockSHA
	report.Stock.Leaves = len(sParsed.Leaves)
	report.Candidate2.Path = opts.CandidatePath
	report.Candidate2.Size = len(candRaw)
	report.Candidate2.SHA256 = candSHA
	report.Candidate2.Leaves = len(cParsed.Leaves)
	// Expected differing leaves and snippet expectations derive from
	// the spec itself (paths resolved against the stock chunk map),
	// so adding anchors to DefaultAnchors needs no verifier edits and
	// chunk rehashes keep the expectations valid.
	chunks, _ := specs.ChunkMap(sBlobs)
	var derivedLeaves []string
	snippetByLeaf := map[string]string{}
	type leafExpect struct {
		leaf, label string
		strings     []string
	}
	var leafExpects []leafExpect
	for _, entry := range spec.Files {
		leaf, rerr := specs.ResolvePath(entry.Path, sBlobs, chunks)
		if rerr != nil {
			leaf = entry.Path
		}
		derivedLeaves = append(derivedLeaves, leaf)
		snip := ""
		if len(entry.Replacements) > 0 {
			r0 := entry.Replacements[0]
			snip = strings.TrimSuffix(r0.Replace, ";"+r0.Find)
		}
		snippetByLeaf[leaf] = snip
		if strings.Contains(snip, "__patchLoaderMainV2") {
			leafExpects = append(leafExpects, leafExpect{leaf, "main", mainStrings})
		} else {
			leafExpects = append(leafExpects, leafExpect{leaf, "renderer", rendererStrings})
		}
	}
	sort.Strings(derivedLeaves)
	report.ExpectedDifferingLeaves = append([]string{}, derivedLeaves...)
	report.NodeChecks = []nodeCheckResult{}
	report.Failures = []string{}

	var failures []string
	record := func(name string, ok bool, detail string) {
		report.Checks = append(report.Checks, verifyCheck{Check: name, OK: ok, Detail: detail})
		line := "PASS " + name
		if !ok {
			line = "FAIL " + name
		}
		if detail != "" {
			line += " -- " + detail
		}
		fmt.Fprintln(out, line)
		if !ok {
			f := name
			if detail != "" {
				f += ": " + detail
			}
			failures = append(failures, f)
		}
	}

	record("candidate2 != stock (bytes+sha256)",
		!bytes.Equal(candRaw, stockRaw) && candSHA != stockSHA,
		fmt.Sprintf("sha256 %s (stock %s)", candSHA, stockSHA))

	var differing []string
	for p := range sBlobs {
		if cb, ok := cBlobs[p]; ok && !bytes.Equal(sBlobs[p], cb) {
			differing = append(differing, p)
		}
	}
	sort.Strings(differing)
	if differing == nil {
		differing = []string{}
	}
	report.DifferingLeaves = differing

	sortedExpected := append([]string{}, derivedLeaves...)
	sort.Strings(sortedExpected)
	record(fmt.Sprintf("leaf diff == expected %d leaves", len(sortedExpected)),
		equalStrings(differing, sortedExpected) && len(sParsed.Leaves) == len(cParsed.Leaves),
		fmt.Sprintf("differing=%s", pyStringList(differing)))

	for _, le := range leafExpects {
		text := string(cBlobs[le.leaf])
		snip := snippetByLeaf[le.leaf]
		record(fmt.Sprintf("%s snippet verbatim in %s", le.label, le.leaf),
			snip != "" && strings.Contains(text, snip),
			fmt.Sprintf("%d chars snippet", len([]rune(snip))))
		var missing []string
		for _, s := range le.strings {
			if !strings.Contains(text, s) {
				missing = append(missing, s)
			}
		}
		detail := fmt.Sprintf("all %d strings present", len(le.strings))
		if len(missing) > 0 {
			detail = "missing=" + pyStringList(missing)
		}
		record(fmt.Sprintf("%s DISABLE/manifest strings in %s", le.label, le.leaf), len(missing) == 0, detail)
	}

	var hits []string
	for _, marker := range externalMarkers {
		var where []string
		for p := range cBlobs {
			if bytes.Contains(cBlobs[p], marker) {
				where = append(where, p)
			}
		}
		sort.Strings(where)
		if len(where) > 0 {
			shown := where
			if len(shown) > 3 {
				shown = shown[:3]
			}
			hits = append(hits, fmt.Sprintf("%s in %s", pyReprString(string(marker)), pyStringList(shown)))
		}
	}
	markerNames := make([]string, len(externalMarkers))
	for i, m := range externalMarkers {
		markerNames[i] = string(m)
	}
	extDetail := fmt.Sprintf("markers %s absent from all %d leaves", pyStringList(markerNames), len(cBlobs))
	if len(hits) > 0 {
		extDetail = strings.Join(hits, "; ")
	}
	record("no compile-dedupe/warn-off code in candidate2 leaves (external only)", len(hits) == 0, extDetail)

	chunkMap, _ := specs.ChunkMap(sBlobs)
	specByPath := map[string][]asar.TextReplacement{}
	for _, e := range spec.Files {
		rules := make([]asar.TextReplacement, len(e.Replacements))
		for i, r := range e.Replacements {
			rules[i] = asar.TextReplacement{Find: r.Find, Replace: r.Replace, Count: r.CountOrDefault()}
		}
		// Spec paths may be chunk:/name: identities; the proof below is
		// keyed by actual stock leaf paths.
		resolvedPath := e.Path
		if resolved, rerr := specs.ResolvePath(e.Path, sBlobs, chunkMap); rerr == nil {
			resolvedPath = resolved
		}
		specByPath[resolvedPath] = rules
	}
	for _, p := range differing {
		rebuilt, err := asar.ApplyTextReplacements(sBlobs[p], specByPath[p])
		ok := false
		if err != nil {
			fmt.Fprintf(out, "  anchor re-apply error %s: %v\n", p, err)
		} else {
			ok = bytes.Equal(rebuilt, cBlobs[p])
		}
		record(fmt.Sprintf("anchor-only proof %s", p), ok, "")
	}

	node, lookErr := exec.LookPath("node")
	if lookErr != nil {
		record("node --check patched chunks", false, "node not found on PATH")
	} else {
		if opts.OutputDir == "" {
			opts.OutputDir = filepath.Join(opts.LoaderDir, "out")
		}
		chunkRoot := filepath.Join(opts.OutputDir, "_verify_chunks-candidate2")
		outRoot := pathutil.Resolve(opts.OutputDir)
		if IsInside(pathutil.Resolve(chunkRoot), outRoot) {
			if _, err := os.Stat(chunkRoot); err == nil {
				_ = os.RemoveAll(chunkRoot)
			}
			for _, p := range differing {
				dest := filepath.Join(chunkRoot, filepath.FromSlash(p))
				if err := os.MkdirAll(filepath.Dir(dest), 0o755); err == nil {
					_ = os.WriteFile(dest, cBlobs[p], 0o644)
				}
				cmd := exec.Command(node, "--check", dest)
				cmdOut, runErr := cmd.CombinedOutput()
				exitCode := 0
				if runErr != nil {
					if ee, ok := runErr.(*exec.ExitError); ok {
						exitCode = ee.ExitCode()
					} else {
						exitCode = -1
					}
				}
				ok := exitCode == 0
				report.NodeChecks = append(report.NodeChecks, nodeCheckResult{Path: p, ExitCode: exitCode, OK: ok, Chunk: dest})
				detail := fmt.Sprintf("exit %d", exitCode)
				if !ok {
					detail = strings.TrimSpace(string(cmdOut))
					if runes := []rune(detail); len(runes) > 300 {
						detail = string(runes[:300])
					}
				}
				record(fmt.Sprintf("node --check %s (from candidate2)", p), ok, detail)
			}
		} else {
			record("node --check patched chunks", false, "refusing unsafe chunk dir: "+chunkRoot)
		}
	}

	report.OK = len(failures) == 0
	report.Failures = failures
	if opts.ReportPath != "" {
		if err := os.MkdirAll(filepath.Dir(opts.ReportPath), 0o755); err == nil {
			var buf bytes.Buffer
			enc := json.NewEncoder(&buf)
			enc.SetEscapeHTML(false)
			enc.SetIndent("", "  ")
			if err := enc.Encode(report); err == nil {
				_ = os.WriteFile(opts.ReportPath, buf.Bytes(), 0o644)
			}
		}
		fmt.Fprintf(out, "\nreport written: %s\n", opts.ReportPath)
	}
	if len(failures) > 0 {
		fmt.Fprintln(out, "VERIFY-CANDIDATE2 FAILED:")
		for _, f := range failures {
			fmt.Fprintf(out, "  - %s\n", f)
		}
		return fmt.Errorf("verify-candidate2 failed: %d check(s)", len(failures))
	}
	fmt.Fprintf(out, "VERIFY-CANDIDATE2 OK: %d/%d checks pass; candidate2 = stock + loader spec only, dedupe/warn-off external, both patched chunks pass node --check\n",
		len(report.Checks), len(report.Checks))
	return nil
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func pyStringList(items []string) string {
	parts := make([]string, len(items))
	for i, s := range items {
		parts[i] = pyReprString(s)
	}
	return "[" + strings.Join(parts, ", ") + "]"
}
