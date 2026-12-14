package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"craftland/internal/asar"
	"craftland/internal/specs"
)

type stringList []string

func (s *stringList) String() string { return strings.Join(*s, ",") }
func (s *stringList) Set(v string) error {
	*s = append(*s, v)
	return nil
}

func runAsar(args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "usage: crafttool asar <validate|list|build> [flags]")
		return 2
	}
	switch args[0] {
	case "validate":
		return asarValidate(args[1:])
	case "list":
		return asarList(args[1:])
	case "build":
		return asarBuild(args[1:])
	default:
		return fail("unknown asar subcommand %q", args[0])
	}
}

func defaultSpecsDir(root string) string {
	return filepath.Join(root, "asar-patches", "specs")
}

func asarValidate(args []string) int {
	root, err := findRepoRoot()
	if err != nil {
		return fail("%v", err)
	}
	fs := flag.NewFlagSet("asar validate", flag.ContinueOnError)
	specsDir := fs.String("specs-dir", defaultSpecsDir(root), "directory holding *.spec.json files")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	errs := specs.ValidateDir(*specsDir)
	if len(errs) > 0 {
		fmt.Fprintln(os.Stderr, "SPEC VALIDATION FAILED:")
		for _, e := range errs {
			fmt.Fprintln(os.Stderr, "ERROR:", e)
		}
		return 1
	}
	entries, _ := os.ReadDir(*specsDir)
	n := 0
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".json") {
			n++
		}
	}
	fmt.Printf("OK: %d spec(s) valid in %s\n", n, *specsDir)
	return 0
}

func asarList(args []string) int {
	root, err := findRepoRoot()
	if err != nil {
		return fail("%v", err)
	}
	fs := flag.NewFlagSet("asar list", flag.ContinueOnError)
	specsDir := fs.String("specs-dir", defaultSpecsDir(root), "directory holding *.spec.json files")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	all, err := specs.LoadSpecs(*specsDir)
	if err != nil {
		return fail("%v", err)
	}
	for _, s := range all {
		var paths []string
		nRepl := 0
		for _, f := range s.Files {
			paths = append(paths, f.Path)
			nRepl += len(f.Replacements)
		}
		mark := ""
		if specs.DenyList[s.ID] {
			mark = " DENY-LISTED"
		}
		fmt.Printf("%s\trisk=%s\treplacements=%d\t%s\t%s\t%s\n", s.ID, s.Risk, nRepl, strings.Join(paths, ", "), mark, s.Title)
	}
	return 0
}

// baseCandidates mirrors build_asar._base_candidates order.
func baseCandidates(root string) []string {
	var out []string
	if env := os.Getenv("CRAFTLAND_STOCK_ASAR"); env != "" {
		out = append(out, env)
	}
	if studio := os.Getenv("CRAFTLAND_STUDIO_DIR"); studio != "" {
		out = append(out, filepath.Join(studio, "resources", "app.asar.stock-d3105967"))
	}
	res := filepath.Join(os.Getenv("LOCALAPPDATA"), "Programs", "Craftland Studio", "resources")
	out = append(out, filepath.Join(res, "app.asar.stock-d3105967"), filepath.Join(res, "app.asar"))
	return out
}

func asarBuild(args []string) int {
	root, err := findRepoRoot()
	if err != nil {
		return fail("%v", err)
	}
	fs := flag.NewFlagSet("asar build", flag.ContinueOnError)
	base := fs.String("base", "", "stock app.asar (default: app.asar.stock-d3105967, else installed app.asar)")
	out := fs.String("out", "", "output asar path (default: asar-patches/out-spec2/app.spec.asar)")
	specsDir := fs.String("specs-dir", defaultSpecsDir(root), "directory holding *.spec.json files")
	extractedDir := fs.String("extracted-dir", "", "where patched files are extracted (default: <out>.parent/extracted; managed dir, cleared first)")
	var exclude, only stringList
	fs.Var(&exclude, "exclude", "exclude spec id (repeatable)")
	fs.Var(&only, "only", "apply only this spec id (repeatable)")
	noExtract := fs.Bool("no-extract", false, "do not extract patched files")
	dryRun := fs.Bool("dry-run", false, "apply in memory + counts; writes no output asar")
	allowRejected := fs.Bool("allow-rejected", false, "override the ADR-004 deny-list (NOT recommended)")
	noSyntaxCheck := fs.Bool("no-syntax-check", false, "skip node --check on patched leaves")
	strictDupes := fs.Bool("strict-dupes", false, "fail (exit 2) if any duplicate-found-unpatched candidate exists")
	minLitLen := fs.Int("min-lit-len", specs.DefaultMinLitLen, "minimum quoted-literal length for the duplicate scan")
	dupMaxChunks := fs.Int("dup-max-chunks", specs.DefaultDupMaxChunks, "literal is distinctive when present in at most N window chunks")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	if *minLitLen < 1 {
		return fail("--min-lit-len must be >= 1")
	}
	if *dupMaxChunks < 1 {
		return fail("--dup-max-chunks must be >= 1")
	}
	all, err := specs.LoadSpecs(*specsDir)
	if err != nil {
		return fail("%v", err)
	}
	selected, skipped, err := specs.Select(all, only, exclude)
	if err != nil {
		return fail("%v", err)
	}
	dryMark := ""
	if *dryRun {
		dryMark = " [DRY-RUN]"
	}
	fmt.Printf("active spec set: %d spec(s) selected%s\n", len(selected), dryMark)
	for _, s := range selected {
		mark := ""
		if specs.DenyList[s.ID] {
			mark = " DENY-LISTED"
		}
		fmt.Printf("  ACTIVE %s%s\n", s.ID, mark)
	}
	if len(skipped) > 0 {
		fmt.Println("specs skipped/inactive:", strings.Join(skipped, ", "))
	}
	denied := specs.DeniedSelected(selected)
	if len(denied) > 0 && !*allowRejected {
		return fail("refusing to build: deny-listed spec(s) would be applied: %s "+
			"(ADR-004 rejected cache-server variants). Exclude them, e.g. "+
			"--exclude cache-server-v2 (production set), or pass "+
			"--allow-rejected to override deliberately.", strings.Join(denied, ", "))
	}
	if len(denied) > 0 {
		fmt.Printf("WARNING: --allow-rejected: applying deny-listed spec(s) %s despite ADR-004 rejection\n", strings.Join(denied, ", "))
	}

	basePath := *base
	if basePath != "" {
		if _, err := os.Stat(basePath); err != nil {
			return fail("--base not found: %s", basePath)
		}
	} else {
		for _, c := range baseCandidates(root) {
			if _, err := os.Stat(c); err == nil {
				basePath = c
				break
			}
		}
		if basePath == "" {
			return fail("no stock app.asar found; pass --base <stock app.asar>")
		}
	}
	outPath := *out
	if outPath == "" {
		outPath = filepath.Join(root, "asar-patches", "out-spec2", "app.spec.asar")
	}
	absBase, _ := filepath.Abs(basePath)
	absOut, _ := filepath.Abs(outPath)
	if absBase == absOut {
		return fail("--out must differ from --base (refusing to overwrite stock: %s)", basePath)
	}
	fmt.Println("base asar:", basePath)
	fmt.Println("output asar:", outPath)

	raw, err := os.ReadFile(basePath)
	if err != nil {
		return fail("%v", err)
	}
	parsed, err := asar.Parse(raw)
	if err != nil {
		return fail("%v", err)
	}
	blobs, err := parsed.ExtractBlobs(raw)
	if err != nil {
		return fail("%v", err)
	}
	fmt.Printf("stock leaves: %d data_base: %d\n", len(parsed.Leaves), parsed.DataBase)

	unchanged, err := asar.Build(parsed.Header, parsed.Order, blobs, nil)
	if err != nil {
		return fail("%v", err)
	}
	fmt.Printf("unchanged repack == stock: %v %d vs %d\n", bytes.Equal(unchanged, raw), len(unchanged), len(raw))
	if !bytes.Equal(unchanged, raw) {
		return fail("repacker does not reproduce stock byte-for-byte; aborting")
	}

	// Semantic-duplicate scan on STOCK texts, before any replacement.
	windowTexts := map[string]string{}
	for p, b := range blobs {
		if specs.IsWindowJS(p) {
			windowTexts[p] = string(b)
		}
	}
	dupResults, rfRecords := specs.ScanDuplicates(selected, windowTexts, *minLitLen, *dupMaxChunks)
	nUnpatched := specs.PrintDuplicateReport(os.Stdout, dupResults, rfRecords, len(windowTexts), *minLitLen, *dupMaxChunks)
	if *strictDupes && nUnpatched > 0 {
		fmt.Fprintf(os.Stderr, "ERROR: --strict-dupes: %d replacement(s) have duplicate-found-unpatched candidates (see report above); refusing to build\n", nUnpatched)
		return 2
	}

	log := func(s string) { fmt.Println(s) }
	repls, patchedPaths, perSpec, err := specs.Apply(selected, blobs, root, log)
	if err != nil {
		return fail("%v", err)
	}
	fmt.Println("per-spec replacement counts:")
	for _, ps := range perSpec {
		fmt.Printf("  %s: files=%d replacement_entries=%d expected_occurrences=%d\n", ps.ID, ps.Files, ps.Entries, ps.Expected)
	}
	fmt.Printf("patched leaves (%d):\n", len(patchedPaths))
	for _, p := range patchedPaths {
		fmt.Println(" ", p)
	}

	if *dryRun {
		if !*noSyntaxCheck {
			if err := nodeCheck(repls, "dry-run (in-memory)"); err != nil {
				return fail("%v", err)
			}
		}
		fmt.Printf("DRY-RUN OK: no output written (--out %s untouched)\n", outPath)
		return 0
	}

	outBytes, err := asar.Build(parsed.Header, parsed.Order, blobs, repls)
	if err != nil {
		return fail("%v", err)
	}
	outSum := sha256.Sum256(outBytes)
	stockSum := sha256.Sum256(raw)
	fmt.Printf("out sha256: %s\n", hex.EncodeToString(outSum[:]))
	fmt.Printf("stock sha256: %s\n", hex.EncodeToString(stockSum[:]))
	if err := atomicWriteAndVerify(outPath, outBytes, repls, blobs, len(parsed.Leaves), !*noSyntaxCheck); err != nil {
		return fail("%v", err)
	}
	fmt.Printf("wrote %s size %d delta %d\n", outPath, len(outBytes), len(outBytes)-len(raw))

	if !*noExtract {
		if err := extractPatched(root, outPath, patchedPaths, repls, *extractedDir); err != nil {
			return fail("%v", err)
		}
	}
	fmt.Println("PATCH BUILD OK")
	return 0
}

// nodeCheck runs `node --check` on every .js leaf in the set.
func nodeCheck(leaves map[string][]byte, label string) error {
	var jsPaths []string
	for p := range leaves {
		if strings.HasSuffix(p, ".js") {
			jsPaths = append(jsPaths, p)
		}
	}
	sort.Strings(jsPaths)
	if len(jsPaths) == 0 {
		fmt.Printf("node --check (%s): no JS leaves to check\n", label)
		return nil
	}
	node, err := exec.LookPath("node")
	if err != nil {
		return fmt.Errorf("node not found on PATH; cannot syntax-check patched leaves (pass --no-syntax-check to skip deliberately)")
	}
	td, err := os.MkdirTemp("", "asar-nodecheck-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(td)
	var failures []string
	for i, p := range jsPaths {
		fpath := filepath.Join(td, fmt.Sprintf("leaf%d.js", i))
		if err := os.WriteFile(fpath, leaves[p], 0o644); err != nil {
			return err
		}
		cmd := exec.Command(node, "--check", fpath)
		out, runErr := cmd.CombinedOutput()
		if runErr != nil {
			msg := strings.TrimSpace(string(out))
			if len(msg) > 600 {
				msg = msg[:600]
			}
			failures = append(failures, fmt.Sprintf("NODE --CHECK FAILED %s:\n%s", p, msg))
		}
	}
	if len(failures) > 0 {
		for _, f := range failures {
			fmt.Println(f)
		}
		return fmt.Errorf("node --check failed for %d patched leaf/leaves (%s)", len(failures), label)
	}
	fmt.Printf("node --check (%s): %d patched JS leaf/leaves OK\n", label, len(jsPaths))
	return nil
}

// atomicWriteAndVerify writes to a same-dir temp file, fsyncs, verifies
// the on-disk bytes leaf-by-leaf, then renames over the destination.
// Any failure leaves a previous destination untouched.
func atomicWriteAndVerify(outPath string, outBytes []byte, repls, blobs map[string][]byte, stockLeafCount int, syntaxCheck bool) error {
	dir := filepath.Dir(outPath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, "."+filepath.Base(outPath)+".tmp-*.partial")
	if err != nil {
		return err
	}
	tmpPath := f.Name()
	committed := false
	defer func() {
		f.Close()
		if !committed {
			os.Remove(tmpPath)
		}
	}()
	if _, err := f.Write(outBytes); err != nil {
		return err
	}
	if err := f.Sync(); err != nil {
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	disk, err := os.ReadFile(tmpPath)
	if err != nil {
		return err
	}
	parsed2, err := asar.Parse(disk)
	if err != nil {
		return fmt.Errorf("temp output does not reparse: %v", err)
	}
	blobs2, err := parsed2.ExtractBlobs(disk)
	if err != nil {
		return err
	}
	if len(parsed2.Leaves) != stockLeafCount {
		return fmt.Errorf("verify failed: leaf count %d != stock %d", len(parsed2.Leaves), stockLeafCount)
	}
	var mismatches []string
	for p := range parsed2.Leaves {
		want := repls[p]
		if want == nil {
			want = blobs[p]
		}
		if !bytes.Equal(blobs2[p], want) {
			mismatches = append(mismatches, p)
		}
	}
	fmt.Printf("verify leaves: %d mismatches: %d\n", len(parsed2.Leaves), len(mismatches))
	if len(mismatches) > 0 {
		for _, p := range mismatches[:min(10, len(mismatches))] {
			fmt.Println("MISMATCH leaf:", p)
		}
		return fmt.Errorf("verification failed (temp file, destination untouched)")
	}
	if syntaxCheck {
		patched := map[string][]byte{}
		for p := range repls {
			patched[p] = blobs2[p]
		}
		if err := nodeCheck(patched, "temp output"); err != nil {
			return err
		}
	}
	if err := os.Rename(tmpPath, outPath); err != nil {
		return err
	}
	committed = true
	// Best-effort directory fsync (not available on every platform).
	if d, err := os.Open(dir); err == nil {
		d.Sync()
		d.Close()
	}
	return nil
}

func extractPatched(root, outPath string, patchedPaths []string, repls map[string][]byte, extractedArg string) error {
	extracted := extractedArg
	if extracted == "" {
		extracted = filepath.Join(filepath.Dir(outPath), "extracted")
	}
	absExtracted, err := filepath.Abs(extracted)
	if err != nil {
		return err
	}
	absOut, _ := filepath.Abs(outPath)
	absRoot, _ := filepath.Abs(root)
	if absExtracted == absRoot || absExtracted == absOut || strings.HasPrefix(absOut, absExtracted+string(filepath.Separator)) {
		return fmt.Errorf("refusing to use unsafe --extracted-dir: %s", extracted)
	}
	if _, err := os.Stat(absExtracted); err == nil {
		if err := os.RemoveAll(absExtracted); err != nil {
			return err
		}
	}
	for _, p := range patchedPaths {
		outp := filepath.Join(absExtracted, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(outp), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(outp, repls[p], 0o644); err != nil {
			return err
		}
	}
	fmt.Printf("extracted patched files to: %s (%d files)\n", absExtracted, len(patchedPaths))
	return nil
}
