package cli

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"craftland/internal/asarbuild"
	"craftland/internal/release"
	"craftland/internal/specs"
)

// baseCandidates mirrors build_asar._base_candidates order.
func baseCandidates(root string) []string {
	var out []string
	if env := os.Getenv("CRAFTLAND_STOCK_ASAR"); env != "" {
		out = append(out, env)
	}
	if studio := os.Getenv("CRAFTLAND_STUDIO_DIR"); studio != "" {
		out = append(out, filepath.Join(studio, "resources", release.StockBackupName()))
	}
	res := filepath.Join(os.Getenv("LOCALAPPDATA"), "Programs", "Craftland Studio", "resources")
	out = append(out, filepath.Join(res, release.StockBackupName()), filepath.Join(res, "app.asar"))
	return out
}

func asarBuild(args []string) int {
	root, err := findRepoRoot()
	if err != nil {
		return fail("%v", err)
	}
	fs := flag.NewFlagSet("asar build", flag.ContinueOnError)
	base := fs.String("base", "", "stock app.asar (default: "+release.StockBackupName()+", else installed app.asar)")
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
		selectionDir, err = asarbuild.StageCombined(root, work)
		if err != nil {
			return fail("%v", err)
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

	result, err := asarbuild.Build(asarbuild.Options{
		Root:             root,
		BasePath:         basePath,
		SpecsDir:         selectionDir,
		OutPath:          outPath,
		Exclude:          []string(exclude),
		Only:             []string(only),
		SyntaxCheck:      !*noSyntaxCheck,
		DryRun:           *dryRun,
		StrictDupes:      *strictDupes,
		StrictAnchors:    *strictAnchors,
		StrictSignatures: *strictSigs,
		MinLitLen:        *minLitLen,
		DupMaxChunks:     *dupMaxChunks,
		AllowRejected:    *allowRejected,
		EnforceGates:     false,
		ExtractedDir:     *extractedDir,
		NoExtract:        *noExtract,
		Log:              func(s string) { fmt.Println(s) },
	})
	if err != nil {
		if errors.Is(err, asarbuild.ErrStrictDupes) || errors.Is(err, asarbuild.ErrStrictAnchors) || errors.Is(err, asarbuild.ErrStrictSignatures) {
			// Strip the sentinel prefix so stderr keeps the
			// historical "ERROR: --strict-..." line shape.
			msg := err.Error()
			for _, p := range []string{"strict-dupes: ", "strict-anchors: ", "strict-signatures: "} {
				msg = strings.TrimPrefix(msg, p)
			}
			fmt.Fprintf(os.Stderr, "ERROR: %s\n", msg)
			return 2
		}
		return fail("%v", err)
	}

	if *dryRun {
		fmt.Printf("DRY-RUN OK: no output written (--out %s untouched)\n", outPath)
		return 0
	}
	outInfo, err := os.Stat(result.CandidatePath)
	if err != nil {
		return fail("%v", err)
	}
	stockInfo, err := os.Stat(basePath)
	if err != nil {
		return fail("%v", err)
	}
	fmt.Printf("wrote %s size %d delta %d\n", outPath, outInfo.Size(), outInfo.Size()-stockInfo.Size())
	fmt.Println("PATCH BUILD OK")
	return 0
}
