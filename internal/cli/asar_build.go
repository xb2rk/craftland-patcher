package cli

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"craftland/internal/asar"
	"craftland/internal/specs"
)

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
	out := fs.String("out", "", "output asar path (default: out/asar/app.spec.asar)")
	specsDir := fs.String("specs-dir", defaultSpecsDir(root), "directory holding *.spec.json files")
	extractedDir := fs.String("extracted-dir", "", "where patched files are extracted (default: <out>.parent/extracted; managed dir, cleared first)")
	var exclude, only stringList
	fs.Var(&exclude, "exclude", "exclude spec id (repeatable)")
	fs.Var(&only, "only", "apply only this spec id (repeatable)")
	noExtract := fs.Bool("no-extract", false, "do not extract patched files")
	dryRun := fs.Bool("dry-run", false, "apply in memory + counts; writes no output asar")
	allowRejected := fs.Bool("allow-rejected", false, "override the ADR-004 deny-list (NOT recommended)")
	noSyntaxCheck := fs.Bool("no-syntax-check", false, "skip node --check on patched leaves")
	strictDupes := fs.Bool("strict-dupes", false, "fail (exit 2) if any duplicate-found-unpatched candidate lacks a dupscan-allowlist entry")
	strictAnchors := fs.Bool("strict-anchors", false, "fail (exit 2) if any find < 40 chars lacks an anchor-allowlist entry (B7)")
	strictSigs := fs.Bool("strict-signatures", false, "fail (exit 2) if any signature hit lacks a valid disposition or a disposition is stale (B1)")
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
	selectionDir := *specsDir
	customSpecs := false
	fs.Visit(func(f *flag.Flag) { customSpecs = customSpecs || f.Name == "specs-dir" })
	if !customSpecs {
		work, err := os.MkdirTemp("", "crafttool-asar-specs-")
		if err != nil {
			return fail("%v", err)
		}
		defer os.RemoveAll(work)
		selectionDir, err = stageCombinedSpecs(root, work)
		if err != nil {
			return fail("%v", err)
		}
	}
	all, err := specs.LoadSpecs(selectionDir)
	if err != nil {
		return fail("%v", err)
	}
	var selected []*specs.Spec
	var skipped []string
	if ids, present, aerr := specs.ActiveSelection(selectionDir); aerr != nil {
		return fail("%v", aerr)
	} else if present && len(only) == 0 && len(exclude) == 0 {
		selected, skipped, err = specs.SelectActive(all, ids)
	} else {
		selected, skipped, err = specs.Select(all, only, exclude)
	}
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

	// B7 anchor lint (spec-text only; runs before any stock read).
	allow, allowPresent, aerr := specs.LoadAnchorAllowlist(*specsDir)
	if aerr != nil {
		return fail("%v", aerr)
	}
	nShort := specs.PrintAnchorLintReport(os.Stdout, selected, allow, specs.AnchorLintMinLen)
	if *strictAnchors {
		if !allowPresent {
			fmt.Fprintf(os.Stderr, "ERROR: --strict-anchors set but no anchor-allowlist.json in %s\n", *specsDir)
			return 2
		}
		if nShort > 0 {
			fmt.Fprintf(os.Stderr, "ERROR: --strict-anchors: %d short find(s) lack an allowlist entry (see report above); refusing to build\n", nShort)
			return 2
		}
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
		outPath = filepath.Join(root, "out", "asar", "app.spec.asar")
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
	windowTexts := specs.WindowTexts(blobs)
	chunks, chunksErr := specs.ChunkMap(blobs)
	dupResults, rfRecords := specs.ScanDuplicates(selected, windowTexts, *minLitLen, *dupMaxChunks, specs.PathResolver(blobs, chunks))
	specs.PrintDuplicateReport(os.Stdout, dupResults, rfRecords, len(windowTexts), *minLitLen, *dupMaxChunks)
	dupAllow, _, derr := specs.LoadDupAllowlist(*specsDir)
	if derr != nil {
		return fail("%v", derr)
	}
	nBadDup := specs.PrintDuplicateGateReport(os.Stdout, dupResults, dupAllow, chunks)
	if *strictDupes && chunksErr != nil {
		return fail("dupscan gate: %v", chunksErr)
	}
	if *strictDupes && nBadDup > 0 {
		fmt.Fprintf(os.Stderr, "ERROR: --strict-dupes: %d uncovered duplicate candidate(s) lack a dupscan-allowlist entry (see report above); refusing to build\n", nBadDup)
		return 2
	}

	// B1 fingerprint dispositions on STOCK texts, before replacement.
	reg, regPresent, rerr := specs.LoadSignatureRegistry(*specsDir)
	if rerr != nil {
		return fail("%v", rerr)
	}
	if *strictSigs && !regPresent {
		fmt.Fprintf(os.Stderr, "ERROR: --strict-signatures set but no signatures.json in %s\n", *specsDir)
		return 2
	}
	if regPresent {
		cerr := chunksErr
		if cerr != nil {
			if *strictSigs {
				return fail("signature dispositions: %v", cerr)
			}
			fmt.Printf("WARNING: signature dispositions skipped: %v\n", cerr)
		} else {
			rep := specs.EvaluateSignatures(selected, blobs, chunks, reg)
			nBad := specs.PrintSignatureReport(os.Stdout, rep)
			if *strictSigs && nBad > 0 {
				fmt.Fprintf(os.Stderr, "ERROR: --strict-signatures: %d signature disposition problem(s) (see report above); refusing to build\n", nBad)
				return 2
			}
		}
	}

	log := func(s string) { fmt.Println(s) }
	repls, patchedPaths, perSpec, err := specs.ApplyWithChunks(selected, blobs, chunks, root, log)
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
