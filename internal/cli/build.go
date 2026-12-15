package cli

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"craftland/internal/asar"
	"craftland/internal/loader"
	"craftland/internal/release"
	"craftland/internal/specs"
)

type manifestArtifact struct {
	File   string `json:"file"`
	SHA256 string `json:"sha256"`
	Mode   string `json:"mode,omitempty"`
}

type manifestDoc struct {
	Features  []string `json:"features,omitempty"`
	Version   string   `json:"version"`
	BuiltAt   string   `json:"built_at"`
	Artifacts struct {
		Wrapper   *manifestArtifact `json:"fccompile_wrapper,omitempty"`
		Candidate *manifestArtifact `json:"app_asar_candidate,omitempty"`
		Loader    *manifestArtifact `json:"app_asar_loader,omitempty"`
	} `json:"artifacts"`
	Stock struct {
		AppAsar           *manifestArtifact `json:"app_asar,omitempty"`
		FCCompileReal     *manifestArtifact `json:"fccompile_real,omitempty"`
		FCCompileRealLive *manifestArtifact `json:"fccompile_real_live,omitempty"`
	} `json:"stock"`
	Rollback struct {
		WrapperPark     string `json:"wrapper_park"`
		AsarStockBackup string `json:"asar_stock_backup"`
		LoaderPatchmods string `json:"loader_patchmods"`
	} `json:"rollback"`
}

func runCmdPrint(dir string, name string, args ...string) error {
	fmt.Println("$", name, strings.Join(args, " "))
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("command failed: %s %s: %w", name, strings.Join(args, " "), err)
	}
	return nil
}

// Explicitly promote the tested build pipeline without enabling unrelated trials.
var buildFeatures = []string{"merge-wait", "trial-export", "trial-prefab", "trial-r16", "trial-resource", "trial-timing", "trial-warm"}

func releaseFeatures() []string {
	return append([]string{"no-throttle", "atlas-skip", "editorgen-trace"}, buildFeatures...)
}

func checkFeatures(staging string) error {
	all, err := specs.LoadSpecs(staging)
	if err != nil {
		return err
	}
	for _, id := range releaseFeatures() {
		found := 0
		for _, sp := range all {
			if sp.ID == id && len(sp.Files) > 0 {
				found++
			}
		}
		if found != 1 {
			return fmt.Errorf("required patch %s: expected once, found %d", id, found)
		}
	}
	return nil
}

func stageCombinedSpecs(root, work string) (string, error) {
	staging := filepath.Join(work, "_specs")
	if err := os.RemoveAll(staging); err != nil {
		return "", err
	}
	if err := os.MkdirAll(staging, 0o755); err != nil {
		return "", err
	}
	entries, err := filepath.Glob(filepath.Join(root, "asar-patches", "specs", "*.json"))
	if err != nil {
		return "", err
	}
	sort.Strings(entries)
	for _, src := range entries {
		if err := copyFile(src, filepath.Join(staging, filepath.Base(src))); err != nil {
			return "", err
		}
	}
	loaderSpec := filepath.Join(root, "asar-loader", "specs", "loader.spec.json")
	if _, err := os.Stat(loaderSpec); err != nil {
		return "", fmt.Errorf("loader spec not found: %s (run crafttool loader gen-spec)", loaderSpec)
	}
	if err := copyFile(loaderSpec, filepath.Join(staging, "loader.spec.json")); err != nil {
		return "", err
	}
	for _, id := range buildFeatures {
		name := id + ".spec.json"
		src := filepath.Join(root, "asar-patches", "specs", "trials", name)
		if err := copyFile(src, filepath.Join(staging, name)); err != nil {
			return "", err
		}
	}
	return staging, checkFeatures(staging)
}

func copyFile(src, dst string) error {
	data, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	return os.WriteFile(dst, data, 0o644)
}

func runBuild(args []string) int {
	root, err := findRepoRoot()
	if err != nil {
		return fail("%v", err)
	}
	fs := flag.NewFlagSet("build", flag.ContinueOnError)
	skipAsar := fs.Bool("skip-asar", false, "skip both asar candidates")
	skipWrapper := fs.Bool("skip-wrapper", false, "skip wrapper build")
	mode := fs.String("mode", "shadow", "wrapper mode baked in: off|shadow|serve")
	options := parallelFlags(fs)
	localManifest := fs.Bool("local-manifest", false, "write manifest under out/manifests instead of releases/")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	settings, err := options()
	if err != nil {
		return fail("%v", err)
	}
	if settings.Parallel != nil || settings.Workers != nil {
		if *skipWrapper {
			return fail("parallel options require a wrapper build")
		}
		if !*localManifest {
			fmt.Println("parallel build defaults: using a local manifest to preserve release pins")
			*localManifest = true
		}
	}
	switch *mode {
	case "off", "shadow", "serve":
	default:
		return fail("--mode must be off|shadow|serve")
	}
	versionBytes, err := os.ReadFile(filepath.Join(root, "VERSION"))
	if err != nil {
		return fail("%v", err)
	}
	version := strings.TrimSpace(string(versionBytes))

	var doc manifestDoc
	doc.Version = version
	doc.BuiltAt = time.Now().UTC().Format("2006-01-02T15:04:05.000000Z07:00")

	if !*skipWrapper {
		wdir := filepath.Join(root, "out", "bin")
		if err := os.MkdirAll(wdir, 0755); err != nil {
			return fail("%v", err)
		}
		ldflags := fmt.Sprintf("-s -w -buildid= -X main.wrapperVersion=%s", version)
		if *mode != "off" {
			ldflags += fmt.Sprintf(" -X main.defaultWrapperMode=%s", *mode)
		}
		if settings.Parallel != nil && *settings.Parallel {
			ldflags += " -X craftland/internal/wrapper.defaultParallel=1"
		}
		if settings.Workers != nil {
			ldflags += fmt.Sprintf(" -X craftland/internal/wrapper.defaultIsoWorkers=%d", *settings.Workers)
		}
		exePath := filepath.Join(wdir, "fccompile_wrapper.exe")
		if err := runCmdPrint(root, "go", "build", "-buildvcs=false", "-trimpath", "-ldflags", ldflags, "-o", exePath, "./cmd/fcwrap"); err != nil {
			return fail("%v", err)
		}
		sha, err := release.SHA256File(exePath)
		if err != nil {
			return fail("%v", err)
		}
		doc.Artifacts.Wrapper = &manifestArtifact{File: "out/bin/fccompile_wrapper.exe", SHA256: sha, Mode: *mode}
		fmt.Println("wrapper mode (baked):", *mode)
		fmt.Println("wrapper:", sha)
	}

	stockName := "app.asar.stock-d3105967"
	if !*skipAsar {
		stock, err := release.FindStockAsar(false)
		if err != nil {
			return fail("%v", err)
		}
		stockSHA, err := release.SHA256File(stock)
		if err != nil {
			return fail("%v", err)
		}
		doc.Stock.AppAsar = &manifestArtifact{File: filepath.Base(stock), SHA256: stockSHA}
		stockName = filepath.Base(stock)

		// Combined production candidate (static specs + loader spec).
		staging, err := stageCombinedSpecs(root, filepath.Join(root, "out", "staging"))
		if err != nil {
			return fail("%v", err)
		}
		combinedOut := filepath.Join(root, "out", "asar", "app.candidate.asar")
		if err := buildCandidateInternal(root, stock, staging, combinedOut, []string{"cache-server-v2"}, true); err != nil {
			return fail("%v", err)
		}
		combinedSHA, err := release.SHA256File(combinedOut)
		if err != nil {
			return fail("%v", err)
		}
		selIDs, err := selectedSpecIDs(staging)
		if err != nil {
			return fail("%v", err)
		}
		doc.Features = selIDs
		doc.Artifacts.Candidate = &manifestArtifact{File: "out/asar/app.candidate.asar", SHA256: combinedSHA}
		fmt.Println("asar candidate (loader+specs):", combinedSHA)

		// Loader-only candidate via the Go loader builder (ported
		// from build_loader_proto.py; output is byte-identical).
		loaderDir := filepath.Join(root, "asar-loader")
		loaderOut := filepath.Join(root, "out", "loader", "app.loader-dedupe.asar")
		if err := loader.BuildCandidate(loader.BuildOptions{
			OutputDir: filepath.Join(root, "out", "loader"),
			LoaderDir: loaderDir,
			BasePath:  stock,
			SpecPath:  filepath.Join(loaderDir, "specs", "loader.spec.json"),
			OutPath:   loaderOut,
			StudioDir: release.StudioDir(),
			Out:       os.Stdout,
		}); err != nil {
			return fail("%v", err)
		}
		loaderSHA, err := release.SHA256File(loaderOut)
		if err != nil {
			return fail("%v", err)
		}
		doc.Artifacts.Loader = &manifestArtifact{File: "out/loader/app.loader-dedupe.asar", SHA256: loaderSHA}
		fmt.Println("asar candidate (loader):", loaderSHA)
	}

	releaseDir := filepath.Join(release.StudioDir(), "resources", "LocalData", "Utilities", "UGCLanguage", "release")
	real := filepath.Join(releaseDir, "fccompile_external.real.exe")
	if _, err := os.Stat(real); err == nil {
		sha, err := release.SHA256File(real)
		if err != nil {
			return fail("%v", err)
		}
		doc.Stock.FCCompileReal = &manifestArtifact{File: filepath.Base(real), SHA256: sha}
	} else if live := filepath.Join(releaseDir, "fccompile_external.exe"); fileExists(live) {
		sha, err := release.SHA256File(live)
		if err != nil {
			return fail("%v", err)
		}
		doc.Stock.FCCompileRealLive = &manifestArtifact{File: filepath.Base(live), SHA256: sha}
	}
	doc.Rollback.WrapperPark = "park live fccompile_external.exe before publish (see crafttool publish)"
	doc.Rollback.AsarStockBackup = stockName
	doc.Rollback.LoaderPatchmods = "delete LocalData/Utilities/_patchmods to disable the loader"

	relDir := filepath.Join(root, "releases")
	if *localManifest {
		relDir = filepath.Join(root, "out", "manifests")
	}
	if err := os.MkdirAll(relDir, 0o755); err != nil {
		return fail("%v", err)
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(doc); err != nil {
		return fail("%v", err)
	}
	relPath := filepath.Join(relDir, "v"+version+".json")
	if err := os.WriteFile(relPath, buf.Bytes(), 0o644); err != nil {
		return fail("%v", err)
	}
	fmt.Println("wrote", relPath)
	return 0
}

func fileExists(p string) bool {
	info, err := os.Stat(p)
	return err == nil && !info.IsDir()
}

// buildCandidateInternal builds one candidate asar from a specs dir
// using the internal libs (selection + apply + atomic write), sharing
// the atomic writer with the asar build subcommand.
func buildCandidateInternal(root, basePath, specsDir, outPath string, exclude []string, syntaxCheck bool) error {
	return buildCandidateInternalMode(root, basePath, specsDir, outPath, exclude, syntaxCheck, false)
}

// buildCandidateInternalMode is buildCandidateInternal with an explicit
// input-kind flag. Synthetic inputs (generated fixture stocks) skip
// the signature/dupscan gates, which require real stock module spans;
// the anchor lint (spec-text only) always runs. The production
// candidate path passes synthetic=false and runs every gate.
func buildCandidateInternalMode(root, basePath, specsDir, outPath string, exclude []string, syntaxCheck, synthetic bool) error {
	all, err := specs.LoadSpecs(specsDir)
	if err != nil {
		return err
	}
	// An explicit active.json selection wins over glob+exclude; the
	// exclude list is legacy fallback for directories without one
	// (rollback = delete active.json). Deny-list enforcement below is
	// unconditional in both modes.
	selected, err := selectSpecs(specsDir, all, exclude)
	if err != nil {
		return err
	}
	if denied := specs.DeniedSelected(selected); len(denied) > 0 {
		return fmt.Errorf("refusing to build: deny-listed spec(s) would be applied: %s (ADR-004)", strings.Join(denied, ", "))
	}
	raw, err := os.ReadFile(basePath)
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
	unchanged, err := asar.Build(parsed.Header, parsed.Order, blobs, nil)
	if err != nil {
		return err
	}
	if !bytes.Equal(unchanged, raw) {
		return fmt.Errorf("repacker does not reproduce stock byte-for-byte; aborting")
	}
	gateChunks, err := enforceAuxSpecGates(specsDir, selected, blobs, synthetic)
	if err != nil {
		return err
	}
	repls, patchedPaths, _, err := specs.ApplyWithChunks(selected, blobs, gateChunks, root, func(s string) { fmt.Println(s) })
	if err != nil {
		return err
	}
	outBytes, err := asar.Build(parsed.Header, parsed.Order, blobs, repls)
	if err != nil {
		return err
	}
	sum := sha256.Sum256(outBytes)
	fmt.Printf("out sha256: %s\n", hex.EncodeToString(sum[:]))
	if err := atomicWriteAndVerify(outPath, outBytes, repls, blobs, len(parsed.Leaves), syntaxCheck); err != nil {
		return err
	}
	// Extract patched leaves next to the output, like the Python builder.
	return extractPatched(root, outPath, patchedPaths, repls, "")
}

// enforceAuxSpecGates runs the P5 builder gates that live beside the
// specs: B7 anchor lint (when anchor-allowlist.json is present), B1
// fingerprint dispositions (when signatures.json is present), and
// the strict-dupes literal gate (when dupscan-allowlist.json is
// present). Production staging copies the aux files through, so the
// release candidate path is strict; ad-hoc spec dirs without them
// keep the legacy warn-free behavior and rely on Apply's exact-count
// checks. Runs on stock blobs before any replacement is applied.
func enforceAuxSpecGates(specsDir string, selected []*specs.Spec, blobs map[string][]byte, synthetic bool) (map[string]string, error) {
	if allow, present, err := specs.LoadAnchorAllowlist(specsDir); err != nil {
		return nil, err
	} else if present {
		if n := specs.PrintAnchorLintReport(os.Stdout, selected, allow, specs.AnchorLintMinLen); n > 0 {
			return nil, fmt.Errorf("anchor lint (B7): %d short find(s) (< %d chars) have no anchor-allowlist entry", n, specs.AnchorLintMinLen)
		}
	}
	reg, regPresent, err := specs.LoadSignatureRegistry(specsDir)
	if err != nil {
		return nil, err
	}
	dupAllow, dupPresent, err := specs.LoadDupAllowlist(specsDir)
	if err != nil {
		return nil, err
	}
	if synthetic {
		// Synthetic fixture stocks carry find strings only, no real
		// module spans: signature/dupscan evaluation there is
		// meaningless (every disposition would read stale). The
		// production candidate still runs both gates on real stock.
		if regPresent || dupPresent {
			fmt.Println("synthetic input: signature/dupscan gates skipped (require real stock module spans)")
		}
		return nil, nil
	}
	if !regPresent && !dupPresent {
		return nil, nil
	}
	chunks, cerr := specs.ChunkMap(blobs)
	if cerr != nil {
		if regPresent {
			return nil, fmt.Errorf("signature dispositions (B1): %v", cerr)
		}
		fmt.Printf("WARNING: dupscan gate skipped: %v\n", cerr)
		return nil, nil
	}
	if regPresent {
		rep := specs.EvaluateSignatures(selected, blobs, chunks, reg)
		nBad := specs.PrintSignatureReport(os.Stdout, rep)
		if nBad > 0 {
			return chunks, fmt.Errorf("signature dispositions (B1): %d problem(s) (%d missing, %d stale)", nBad, len(rep.Missing), len(rep.Stale))
		}
	}
	if dupPresent {
		results, _ := specs.ScanDuplicates(selected, specs.WindowTexts(blobs), specs.DefaultMinLitLen, specs.DefaultDupMaxChunks, specs.PathResolver(blobs, chunks))
		if n := specs.PrintDuplicateGateReport(os.Stdout, results, dupAllow, chunks); n > 0 {
			return chunks, fmt.Errorf("dupscan gate (strict-dupes): %d uncovered duplicate candidate(s) have no dupscan-allowlist entry", n)
		}
	}
	return chunks, nil
}

// selectSpecs resolves the active spec set for one directory: the
// explicit active.json selection when present, otherwise the legacy
// glob order minus exclude. Exclude entries naming specs that no
// longer exist in the directory (moved to superseded/) are dropped in
// legacy mode so rollback by deleting active.json keeps working.
func selectSpecs(dir string, all []*specs.Spec, exclude []string) ([]*specs.Spec, error) {
	ids, present, err := specs.ActiveSelection(dir)
	if err != nil {
		return nil, err
	}
	if present {
		selected, _, err := specs.SelectActive(all, ids)
		return selected, err
	}
	known := map[string]bool{}
	for _, s := range all {
		known[s.ID] = true
	}
	kept := exclude[:0]
	for _, id := range exclude {
		if known[id] {
			kept = append(kept, id)
		}
	}
	selected, _, err := specs.Select(all, nil, kept)
	return selected, err
}

// selectedSpecIDs returns the ids a build from dir would apply, in
// apply order. It is the manifest's features list: the full selected
// set, not only the historically required subset.
func selectedSpecIDs(dir string) ([]string, error) {
	all, err := specs.LoadSpecs(dir)
	if err != nil {
		return nil, err
	}
	selected, err := selectSpecs(dir, all, nil)
	if err != nil {
		return nil, err
	}
	return specs.IDs(selected), nil
}
