package wrapper

import (
	"io"
	"os"
	"path/filepath"
)

// serve: HIT execution only (merge-serve lives in merge.go/stubserve.go). serveHit
// performs the side-effectful tail of v1's HIT path (gates H10-H12 in
// the design doc), extended with the REA preserved-copy restore
// (docs/audits/regid-permutation.md section 5):
//   - restore decision, computed BEFORE any mutation from the
//     pre-restore remap pair and symbol parts: a restore is needed
//     when a cross-session registration remap is required (lengths
//     equal, so byte replacement is safe), or when the live
//     generation token mismatches the stored token but the preserved
//     copy is restore-eligible (regTokenRestoreEligible);
//   - restore the snapshot's whole editorGen over the live one
//     BEFORE serving compiled blobs (failure: hit:egen-restore for a
//     remap-only restore, hit:regtoken-restore-failed when the token
//     path drove the restore), then byte-remap oldID -> newID in the
//     destination while copying when a remap applies -- so the remap operates on
//     the preserved copy and the live symbol afterwards equals that
//     copy modulo the suffix remap;
//   - clear the live compiled dir (guarded) and copy the snapshot's
//     compiled tree out;
//   - byte-remap registration IDs during output copy;
//   - verify the copied ScriptManifest.json loads;
//   - replay the snapshot's stdout.bin / stderr.bin.
// Failure at each step returns Served=false with an explicit reason
// (v1 reasons hit:egen-restore / hit:copy-failed /
// hit:copy-manifest-load, restore-aware hit:reggate for a token
// mismatch that is not restore-eligible, and v2-only
// hit:regtoken-restore-failed); the caller then tries merge-serve,
// then a full compile (v1 order). Note v1's quirks are kept:
// restoreEgen has already replaced the live editorGen if the copy-out
// later fails.

// restoreEgenFn is the editorGen-restore operation serveHit uses. It
// is a var (production value: restoreEgenWithRemap) so tests can force a
// restore failure deterministically and pin the failure reason,
// mirroring the lockHeartbeatInterval test seam in config.go.
var restoreEgenFn = restoreEgenWithRemap

// remapIDInDir byte-replaces oldID with newID in every file under dir
// that contains it; returns the total number of replacements.
func remapIDInDir(dir, oldID, newID string) int {
	total := 0
	_ = filepath.WalkDir(dir, func(p string, e os.DirEntry, err error) error {
		if err != nil || e.IsDir() {
			return nil
		}
		data, err2 := os.ReadFile(p)
		if err2 != nil {
			return nil
		}
		if out, n := remapIDInBytes(data, oldID, newID); n > 0 {
			if os.WriteFile(p, out, 0o644) == nil {
				total += n
			}
		}
		return nil
	})
	return total
}

// ServeResult is the outcome of one serveHit attempt.
type ServeResult struct {
	Replication replicationStats
	Served      bool
	Exit        int // snapshot meta exit code when Served
	Reasons     []string
	RemapFiles  int // total registration-ID replacements (egen + out)
	DoRemap     bool
	OldID       string
	NewID       string
	// RegTokenRestored is true when the preserved editorGen was
	// restored because of a generation-token mismatch (with or
	// without an accompanying suffix remap).
	RegTokenRestored bool
}

// serveHit executes a HIT serve for a GateInput whose pure gates have
// already passed (and re-checks the snapshot symbol itself: bad
// snapshots are never served, 1.0.20). stdout/stderr receive the snapshot's captured
// streams (nil means os.Stdout/os.Stderr).
func serveHit(in *GateInput, stdout, stderr io.Writer) ServeResult {
	if stdout == nil {
		stdout = os.Stdout
	}
	if stderr == nil {
		stderr = os.Stderr
	}
	// Compute the remap pair and the token-restore decision BEFORE
	// any mutation: both read the live (pre-restore) editorGen, and
	// the remap must operate on the preserved copy after the restore.
	oldID, newID, doRemap, _ := in.remapPair()
	tokenRestore := in.regTokenRestoreEligible()
	res := ServeResult{DoRemap: doRemap, OldID: oldID, NewID: newID}
	if staleMergeBinding(in.Meta) {
		res.Reasons = append(res.Reasons, "hit:legacy-merge-binding")
		return res
	}
	if in.Meta.GraphSeal != "" && in.Meta.ArchiveSHA != "" {
		tmp, err := os.MkdirTemp(in.CacheRoot, ".g-")
		if err != nil {
			return ServeResult{Reasons: []string{"hit:archive-stage"}}
		}
		defer os.RemoveAll(tmp)
		if err = unpackCompiled(in.CacheDir, tmp, in.Meta, nil); err != nil {
			return ServeResult{Reasons: []string{"hit:archive"}}
		}
		copyIn := *in
		copyIn.SnapCompiled = tmp
		in = &copyIn
	}
	if in.Meta.GraphSeal != "" {
		seal, err := graphSeal(in.Meta.Key, in.SnapCompiled, in.SnapEgen)
		if err != nil || in.Meta.Key != in.Key || seal != in.Meta.GraphSeal {
			res.Reasons = append(res.Reasons, "hit:graph-seal")
			return res
		}
	}
	// Defense in depth (1.0.20): a snapshot whose stored symbol is
	// bad is never served, even if a caller bypassed the HIT gates.
	// runCanonical already blocks this at hit:symbol-bad-snapshot.
	if in.SnapEgen != "" && symbolBad(in.SnapEgen) {
		res.Reasons = append(res.Reasons, "hit:symbol-bad-snapshot")
		return res
	}
	// Defense in depth (REA token guard): when a stored token exists
	// and the live token mismatches, serving is allowed only via the
	// preserved-copy restore above. Snapshots predating the token
	// field (empty stored token) keep the legacy executor behaviour
	// for direct callers that already established safety.
	if in.Meta.GenerationToken != "" && !tokenRestore {
		if _, liveToken := in.symbolPartsNow(); liveToken != in.Meta.GenerationToken {
			res.Reasons = append(res.Reasons, "hit:reggate")
			return res
		}
	}
	var remap *copyRemap
	if doRemap {
		remap = &copyRemap{OldID: oldID, NewID: newID}
	}
	// Publish through the shared verified-pair writer, which runs
	// the mechanical restore/copy/manifest/replication sequence in
	// the order serveHit has always used; the stage-to-reason
	// mapping below keeps every verdict identical. The prior proof
	// is read just before the writer call instead of after the
	// copy (where serveHit used to read it): a pure read of
	// CacheDir, which the writer never writes, so the value is the
	// same either way.
	prior := readProof(in.CacheDir)
	pair := verifiedPair{
		compiledDir:      in.SnapCompiled,
		symbolDir:        in.SnapEgen,
		regRemap:         remap,
		restoreSymbol:    tokenRestore || doRemap,
		checkManifest:    true,
		checkReplication: true,
		prior:            prior,
		ctx:              processGeneration.Load(), // pinned generation read once at pair build
	}
	if in.Meta.ArchiveSHA != "" && in.Meta.GraphSeal == "" {
		// Legacy compact-archive snapshot: unpack the archive from
		// the cache dir instead of copying a compiled tree.
		meta := in.Meta
		pair.archiveDir = in.CacheDir
		pair.archiveMeta = &meta
		pair.compiledDir = ""
	}
	if in.Meta.GraphSeal != "" {
		// Sealed snapshots are checked graph-only against the
		// staged compiled tree; the writer ignores prior there.
		pair.graphOnly = true
		pair.graphOnlyBase = in.SnapCompiled
		pair.prior = nil
	}
	stage, proof, stats, _ := publishVerifiedPair(pair, in.OutAbs, in.EgenAbs)
	res.Replication = stats
	if stage != pairRestoreEgen {
		// RegTokenRestored was set right after a successful
		// restore, and RemapFiles after the copy attempt (even on
		// copy failure, but not when the restore itself failed);
		// both now hinge on the writer having passed the restore
		// stage, reading the Count the writer mutated in place.
		if tokenRestore {
			res.RegTokenRestored = true
		}
		if remap != nil {
			res.RemapFiles = remap.Count
		}
	}
	switch stage {
	case pairRestoreEgen:
		// A token-driven restore failure gets its explicit v2
		// reason; a remap-only restore keeps v1's reason.
		if tokenRestore {
			res.Reasons = append(res.Reasons, "hit:regtoken-restore-failed")
		} else {
			res.Reasons = append(res.Reasons, "hit:egen-restore")
		}
		return res
	case pairCopyCompiled:
		res.Reasons = append(res.Reasons, "hit:copy-failed")
		return res
	case pairManifestLoad:
		res.Reasons = append(res.Reasons, "hit:copy-manifest-load")
		return res
	case pairReplication:
		res.Reasons = append(res.Reasons, "hit:replication")
		clearCompiledDir(in.OutAbs)
		return res
	}
	if prior == nil && !doRemap && in.CacheDir != "" {
		saveProof(in.CacheDir, proof)
	}
	if b, err := os.ReadFile(filepath.Join(in.CacheDir, snapshotStdoutName)); err == nil {
		_, _ = stdout.Write(b)
	}
	if b, err := os.ReadFile(filepath.Join(in.CacheDir, snapshotStderrName)); err == nil {
		_, _ = stderr.Write(b)
	}
	res.Served = true
	res.Exit = in.Meta.Exit
	return res
}
