// Package asarbuild owns the candidate build pipeline: spec
// selection, aux gates (B7 anchor lint, B1 signature dispositions,
// dupscan), apply, repack self-test, atomic write+verify, patched-leaf
// extraction, and _patchmods runtime staging. It is the shared core
// behind the production release build, the verify drill and the
// `asar build` subcommand, moved out of internal/cli
// unchanged in behavior (identical candidate bytes for same inputs).
package asarbuild

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"craftland/internal/asar"
	"craftland/internal/release"
	"craftland/internal/specs"
)

// Options controls one Build. The named fields MinLitLen/DupMaxChunks
// default (0) to specs.DefaultMinLitLen/DefaultDupMaxChunks in CLI
// mode; production gates always used those defaults internally.
//
// EnforceGates (additive beyond the original contract) selects the
// production semantics: true = active.json always wins, aux gates
// enforce whenever their files are present, deny-list unconditional
// unless AllowRejected; false = CLI `asar build` semantics:
// active.json wins only when Only and Exclude are both empty,
// reports always print, and failures happen only via Strict* flags.
// ExtractedDir/NoExtract (also additive) carry the CLI --extracted-dir
// and --no-extract flags; production leaves them zero.
type Options struct {
	Root             string
	BasePath         string
	SpecsDir         string
	OutPath          string
	Exclude          []string
	Only             []string
	SyntaxCheck      bool
	Synthetic        bool
	DryRun           bool
	StrictDupes      bool
	StrictAnchors    bool
	StrictSignatures bool
	MinLitLen        int
	DupMaxChunks     int
	AllowRejected    bool
	EnforceGates     bool
	ExtractedDir     string
	NoExtract        bool
	NodeCheck        func(repls map[string][]byte, label string) error
	Log              func(string)
}

// BuildResult reports one successful (or dry-run) build.
type BuildResult struct {
	StockSHA256     string
	SpecIDs         []string
	Skipped         []string
	PerSpec         []specs.PerSpec
	PatchedLeaves   []string
	CandidatePath   string
	CandidateSHA256 string
	ExtractedDir    string
	RuntimeDir      string
	Runtime         []release.ManifestRuntimeFile
}

// Sentinel strict-gate failures. Wrap them with %w so callers can
// errors.Is them and map to exit code 2, preserving the CLI's old
// distinct --strict-* exit path.
var (
	ErrStrictDupes      = errors.New("strict-dupes")
	ErrStrictAnchors    = errors.New("strict-anchors")
	ErrStrictSignatures = errors.New("strict-signatures")
)

// printer routes line output to opts.Log when set (line-buffering
// report writers), else to os.Stdout, preserving historical text.
type printer struct {
	log func(string)
	lw  *lineWriter
	out io.Writer
}

type lineWriter struct {
	emit    func(string)
	pending string
}

func (w *lineWriter) Write(p []byte) (int, error) {
	w.pending += string(p)
	for {
		i := strings.IndexByte(w.pending, '\n')
		if i < 0 {
			break
		}
		line := strings.TrimSuffix(w.pending[:i], "\r")
		w.pending = w.pending[i+1:]
		w.emit(line)
	}
	return len(p), nil
}

func (w *lineWriter) flush() {
	if w.pending != "" {
		w.emit(w.pending)
		w.pending = ""
	}
}

func newPrinter(log func(string)) *printer {
	p := &printer{log: log, out: os.Stdout}
	if log != nil {
		p.lw = &lineWriter{emit: log}
		p.out = p.lw
	}
	return p
}

func (p *printer) println(s string) {
	if p.lw != nil {
		p.lw.flush()
		p.log(s)
		return
	}
	fmt.Println(s)
}

func (p *printer) flushWriter() {
	if p.lw != nil {
		p.lw.flush()
	}
}

// selectSpecs resolves the spec set for one directory.
//
// Production (production=true): an explicit active.json selection
// wins over Only/Exclude; otherwise legacy glob order minus exclude,
// dropping exclude entries that name specs no longer in the directory
// so rollback by deleting active.json keeps working.
//
// CLI (production=false): active.json wins only when Only and Exclude
// are both empty; otherwise specs.Select applies only/exclude and
// unknown ids are errors.
func selectSpecs(dir string, all []*specs.Spec, only, exclude []string, production bool) ([]*specs.Spec, []string, error) {
	ids, present, err := specs.ActiveSelection(dir)
	if err != nil {
		return nil, nil, err
	}
	if present && (production || (len(only) == 0 && len(exclude) == 0)) {
		return specs.SelectActive(all, ids)
	}
	if production {
		known := map[string]bool{}
		for _, s := range all {
			known[s.ID] = true
		}
		var kept []string
		for _, id := range exclude {
			if known[id] {
				kept = append(kept, id)
			}
		}
		return specs.Select(all, nil, kept)
	}
	return specs.Select(all, only, exclude)
}

// Build runs the full candidate pipeline for opts and returns its
// result. DryRun computes everything in memory (including node check
// with label "dry-run (in-memory)") and writes no candidate or
// extracted leaves; Runtime inventory is still computed from source
// when a runtime manifest exists, but nothing is staged to disk.
func Build(opts Options) (BuildResult, error) {
	var result BuildResult
	p := newPrinter(opts.Log)
	emit := p.println
	out := p.out
	production := opts.EnforceGates

	minLitLen := opts.MinLitLen
	if minLitLen == 0 {
		minLitLen = specs.DefaultMinLitLen
	}
	dupMaxChunks := opts.DupMaxChunks
	if dupMaxChunks == 0 {
		dupMaxChunks = specs.DefaultDupMaxChunks
	}

	nodeCheckCb := opts.NodeCheck
	if nodeCheckCb == nil {
		nodeCheckCb = func(repls map[string][]byte, label string) error {
			return defaultNodeCheck(repls, label, emit)
		}
	}

	all, err := specs.LoadSpecs(opts.SpecsDir)
	if err != nil {
		return result, err
	}
	selected, skipped, err := selectSpecs(opts.SpecsDir, all, opts.Only, opts.Exclude, production)
	if err != nil {
		return result, err
	}
	result.SpecIDs = specs.IDs(selected)
	result.Skipped = skipped

	if !production {
		dryMark := ""
		if opts.DryRun {
			dryMark = " [DRY-RUN]"
		}
		emit(fmt.Sprintf("active spec set: %d spec(s) selected%s", len(selected), dryMark))
		for _, s := range selected {
			mark := ""
			if specs.DenyList[s.ID] {
				mark = " DENY-LISTED"
			}
			emit(fmt.Sprintf("  ACTIVE %s%s", s.ID, mark))
		}
		if len(skipped) > 0 {
			emit("specs skipped/inactive: " + strings.Join(skipped, ", "))
		}
	}

	denied := specs.DeniedSelected(selected)
	if len(denied) > 0 && !opts.AllowRejected {
		if production {
			return result, fmt.Errorf("refusing to build: deny-listed spec(s) would be applied: %s (ADR-004)", strings.Join(denied, ", "))
		}
		return result, fmt.Errorf("refusing to build: deny-listed spec(s) would be applied: %s "+
			"(ADR-004 rejected cache-server variants). Exclude them, e.g. "+
			"--exclude cache-server-v2 (production set), or pass "+
			"--allow-rejected to override deliberately.", strings.Join(denied, ", "))
	}
	if len(denied) > 0 {
		emit(fmt.Sprintf("WARNING: --allow-rejected: applying deny-listed spec(s) %s despite ADR-004 rejection", strings.Join(denied, ", ")))
	}

	// CLI mode: B7 anchor lint runs before any stock read (spec-text
	// only), matching the old asar build subcommand.
	if !production && !opts.Synthetic {
		allow, allowPresent, aerr := specs.LoadAnchorAllowlist(opts.SpecsDir)
		if aerr != nil {
			return result, aerr
		}
		nShort := specs.PrintAnchorLintReport(out, selected, allow, specs.AnchorLintMinLen)
		p.flushWriter()
		if opts.StrictAnchors {
			if !allowPresent {
				return result, fmt.Errorf("%w: --strict-anchors set but no anchor-allowlist.json in %s", ErrStrictAnchors, opts.SpecsDir)
			}
			if nShort > 0 {
				return result, fmt.Errorf("%w: --strict-anchors: %d short find(s) lack an allowlist entry (see report above); refusing to build", ErrStrictAnchors, nShort)
			}
		}
	}

	raw, err := os.ReadFile(opts.BasePath)
	if err != nil {
		return result, err
	}
	stockSum := sha256.Sum256(raw)
	result.StockSHA256 = hex.EncodeToString(stockSum[:])
	parsed, err := asar.Parse(raw)
	if err != nil {
		return result, err
	}
	blobs, err := parsed.ExtractBlobs(raw)
	if err != nil {
		return result, err
	}
	if !production {
		emit(fmt.Sprintf("stock leaves: %d data_base: %d", len(parsed.Leaves), parsed.DataBase))
	}
	unchanged, err := asar.Build(parsed.Header, parsed.Order, blobs, nil)
	if err != nil {
		return result, err
	}
	if !production {
		emit(fmt.Sprintf("unchanged repack == stock: %v %d vs %d", bytes.Equal(unchanged, raw), len(unchanged), len(raw)))
	}
	if !bytes.Equal(unchanged, raw) {
		return result, fmt.Errorf("repacker does not reproduce stock byte-for-byte; aborting")
	}

	var gateChunks map[string]string
	if production || opts.Synthetic {
		chunks, err := enforceAuxSpecGates(opts.SpecsDir, selected, blobs, opts.Synthetic, out)
		p.flushWriter()
		if err != nil {
			return result, err
		}
		gateChunks = chunks
	} else {
		// CLI mode: semantic-duplicate scan + B1 dispositions always
		// report; only the Strict* flags turn them into failures.
		windowTexts := specs.WindowTexts(blobs)
		chunks, chunksErr := specs.ChunkMap(blobs)
		dupResults, rfRecords := specs.ScanDuplicates(selected, windowTexts, minLitLen, dupMaxChunks, specs.PathResolver(blobs, chunks))
		specs.PrintDuplicateReport(out, dupResults, rfRecords, len(windowTexts), minLitLen, dupMaxChunks)
		p.flushWriter()
		dupAllow, _, derr := specs.LoadDupAllowlist(opts.SpecsDir)
		if derr != nil {
			return result, derr
		}
		nBadDup := specs.PrintDuplicateGateReport(out, dupResults, dupAllow, chunks)
		p.flushWriter()
		if opts.StrictDupes && chunksErr != nil {
			return result, fmt.Errorf("%w: dupscan gate: %v", ErrStrictDupes, chunksErr)
		}
		if opts.StrictDupes && nBadDup > 0 {
			return result, fmt.Errorf("%w: --strict-dupes: %d uncovered duplicate candidate(s) lack a dupscan-allowlist entry (see report above); refusing to build", ErrStrictDupes, nBadDup)
		}
		reg, regPresent, rerr := specs.LoadSignatureRegistry(opts.SpecsDir)
		if rerr != nil {
			return result, rerr
		}
		if opts.StrictSignatures && !regPresent {
			return result, fmt.Errorf("%w: --strict-signatures set but no signatures.json in %s", ErrStrictSignatures, opts.SpecsDir)
		}
		if regPresent {
			if chunksErr != nil {
				if opts.StrictSignatures {
					return result, fmt.Errorf("%w: signature dispositions: %v", ErrStrictSignatures, chunksErr)
				}
				emit(fmt.Sprintf("WARNING: signature dispositions skipped: %v", chunksErr))
			} else {
				rep := specs.EvaluateSignatures(selected, blobs, chunks, reg)
				nBad := specs.PrintSignatureReport(out, rep)
				p.flushWriter()
				if opts.StrictSignatures && nBad > 0 {
					return result, fmt.Errorf("%w: --strict-signatures: %d signature disposition problem(s) (see report above); refusing to build", ErrStrictSignatures, nBad)
				}
			}
		}
		gateChunks = chunks
	}

	repls, patchedPaths, perSpec, err := specs.ApplyWithChunks(selected, blobs, gateChunks, opts.Root, emit)
	if err != nil {
		return result, err
	}
	result.PerSpec = perSpec
	result.PatchedLeaves = patchedPaths
	if !production {
		emit("per-spec replacement counts:")
		for _, ps := range perSpec {
			emit(fmt.Sprintf("  %s: files=%d replacement_entries=%d expected_occurrences=%d", ps.ID, ps.Files, ps.Entries, ps.Expected))
		}
		emit(fmt.Sprintf("patched leaves (%d):", len(patchedPaths)))
		for _, path := range patchedPaths {
			emit("  " + path)
		}
	}

	outBytes, err := asar.Build(parsed.Header, parsed.Order, blobs, repls)
	if err != nil {
		return result, err
	}
	outSum := sha256.Sum256(outBytes)
	candidateSHA := hex.EncodeToString(outSum[:])
	result.CandidatePath = opts.OutPath
	result.CandidateSHA256 = candidateSHA

	if opts.DryRun {
		if opts.SyntaxCheck {
			if err := nodeCheckCb(repls, "dry-run (in-memory)"); err != nil {
				return result, err
			}
		}
		inv, err := runtimeInventory(opts.Root)
		if err != nil {
			return result, err
		}
		result.Runtime = inv
		result.ExtractedDir = ""
		return result, nil
	}

	emit(fmt.Sprintf("out sha256: %s", candidateSHA))
	if !production {
		emit(fmt.Sprintf("stock sha256: %s", result.StockSHA256))
	}
	if err := atomicWriteAndVerify(opts.OutPath, outBytes, repls, blobs, len(parsed.Leaves), opts.SyntaxCheck, nodeCheckCb, emit); err != nil {
		return result, err
	}
	if !opts.NoExtract {
		extractedDir, err := extractPatched(opts.Root, opts.OutPath, patchedPaths, repls, opts.ExtractedDir, emit)
		if err != nil {
			return result, err
		}
		result.ExtractedDir = extractedDir
	}
	runtimeDir, runtime, err := StageRuntimePatchmods(opts.Root, opts.OutPath)
	if err != nil {
		return result, err
	}
	result.RuntimeDir = runtimeDir
	result.Runtime = runtime
	return result, nil
}

// enforceAuxSpecGates runs the builder gates that live beside the
// specs: B7 anchor lint (when anchor-allowlist.json is present), B1
// fingerprint dispositions (when signatures.json is present), and the
// dupscan gate (when dupscan-allowlist.json is present). Production
// staging copies the aux files through, so this path is strict;
// ad-hoc spec dirs without them keep legacy behavior. Runs on stock
// blobs before any replacement is applied. Failures wrap the
// ErrStrict* sentinels.
func enforceAuxSpecGates(specsDir string, selected []*specs.Spec, blobs map[string][]byte, synthetic bool, out io.Writer) (map[string]string, error) {
	if allow, present, err := specs.LoadAnchorAllowlist(specsDir); err != nil {
		return nil, err
	} else if present {
		if n := specs.PrintAnchorLintReport(out, selected, allow, specs.AnchorLintMinLen); n > 0 {
			return nil, fmt.Errorf("%w: anchor lint (B7): %d short find(s) (< %d chars) have no anchor-allowlist entry", ErrStrictAnchors, n, specs.AnchorLintMinLen)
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
		if regPresent || dupPresent {
			fmt.Fprintln(out, "synthetic input: signature/dupscan gates skipped (require real stock module spans)")
		}
		return nil, nil
	}
	if !regPresent && !dupPresent {
		return nil, nil
	}
	chunks, cerr := specs.ChunkMap(blobs)
	if cerr != nil {
		if regPresent {
			return nil, fmt.Errorf("%w: signature dispositions (B1): %v", ErrStrictSignatures, cerr)
		}
		fmt.Fprintf(out, "WARNING: dupscan gate skipped: %v\n", cerr)
		return nil, nil
	}
	if regPresent {
		rep := specs.EvaluateSignatures(selected, blobs, chunks, reg)
		nBad := specs.PrintSignatureReport(out, rep)
		if nBad > 0 {
			return chunks, fmt.Errorf("%w: signature dispositions (B1): %d problem(s) (%d missing, %d stale)", ErrStrictSignatures, nBad, len(rep.Missing), len(rep.Stale))
		}
	}
	if dupPresent {
		results, _ := specs.ScanDuplicates(selected, specs.WindowTexts(blobs), specs.DefaultMinLitLen, specs.DefaultDupMaxChunks, specs.PathResolver(blobs, chunks))
		if n := specs.PrintDuplicateGateReport(out, results, dupAllow, chunks); n > 0 {
			return chunks, fmt.Errorf("%w: dupscan gate (strict-dupes): %d uncovered duplicate candidate(s) have no dupscan-allowlist entry", ErrStrictDupes, n)
		}
	}
	return chunks, nil
}

// defaultNodeCheck runs `node --check` on every .js leaf in the set.
// It is the fallback used when opts.NodeCheck is nil, preserving the
// old cli.nodeCheck output and error text.
func defaultNodeCheck(leaves map[string][]byte, label string, emit func(string)) error {
	var jsPaths []string
	for p := range leaves {
		if strings.HasSuffix(p, ".js") {
			jsPaths = append(jsPaths, p)
		}
	}
	sort.Strings(jsPaths)
	if len(jsPaths) == 0 {
		emit(fmt.Sprintf("node --check (%s): no JS leaves to check", label))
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
			emit(f)
		}
		return fmt.Errorf("node --check failed for %d patched leaf/leaves (%s)", len(failures), label)
	}
	emit(fmt.Sprintf("node --check (%s): %d patched JS leaf/leaves OK", label, len(jsPaths)))
	return nil
}

// atomicWriteAndVerify writes to a same-dir temp file, fsyncs, verifies
// the on-disk bytes leaf-by-leaf, then renames over the destination.
// Any failure leaves a previous destination untouched. Syntax checking
// goes through check (label "temp output"), preserving the old
// cli.atomicWriteAndVerify mechanics and error strings.
func atomicWriteAndVerify(outPath string, outBytes []byte, repls, blobs map[string][]byte, stockLeafCount int, syntaxCheck bool, check func(map[string][]byte, string) error, emit func(string)) error {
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
	emit(fmt.Sprintf("verify leaves: %d mismatches: %d", len(parsed2.Leaves), len(mismatches)))
	if len(mismatches) > 0 {
		for _, p := range mismatches[:min(10, len(mismatches))] {
			emit("MISMATCH leaf: " + p)
		}
		return fmt.Errorf("verification failed (temp file, destination untouched)")
	}
	if syntaxCheck {
		patched := map[string][]byte{}
		for p := range repls {
			patched[p] = blobs2[p]
		}
		if err := check(patched, "temp output"); err != nil {
			return err
		}
	}
	if err := os.Rename(tmpPath, outPath); err != nil {
		return err
	}
	committed = true
	if d, err := os.Open(dir); err == nil {
		d.Sync()
		d.Close()
	}
	return nil
}

// extractPatched writes patched leaves under extractedArg, or the
// managed <dir-of-outPath>/extracted when empty (cleared first, unsafe
// dirs refused), and returns the absolute extracted dir.
func extractPatched(root, outPath string, patchedPaths []string, repls map[string][]byte, extractedArg string, emit func(string)) (string, error) {
	extracted := extractedArg
	if extracted == "" {
		extracted = filepath.Join(filepath.Dir(outPath), "extracted")
	}
	absExtracted, err := filepath.Abs(extracted)
	if err != nil {
		return "", err
	}
	absOut, _ := filepath.Abs(outPath)
	absRoot, _ := filepath.Abs(root)
	if absExtracted == absRoot || absExtracted == absOut || strings.HasPrefix(absOut, absExtracted+string(filepath.Separator)) {
		return "", fmt.Errorf("refusing to use unsafe --extracted-dir: %s", extracted)
	}
	if _, err := os.Stat(absExtracted); err == nil {
		if err := os.RemoveAll(absExtracted); err != nil {
			return "", err
		}
	}
	for _, p := range patchedPaths {
		outp := filepath.Join(absExtracted, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(outp), 0o755); err != nil {
			return "", err
		}
		if err := os.WriteFile(outp, repls[p], 0o644); err != nil {
			return "", err
		}
	}
	emit(fmt.Sprintf("extracted patched files to: %s (%d files)", absExtracted, len(patchedPaths)))
	return absExtracted, nil
}
