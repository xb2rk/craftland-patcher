package main

import (
	"io"
	"os"
	"path/filepath"
)

// serve: HIT execution only (merge-serve is not ported yet). serveHit
// performs the side-effectful tail of v1's HIT path (gates H10-H12 in
// the design doc):
//   - when a cross-session registration remap is required (lengths
//     equal, so byte replacement is safe), restore the snapshot's
//     editorGen over the live one and byte-remap oldID -> newID in it;
//   - clear the live compiled dir (guarded) and copy the snapshot's
//     compiled tree out;
//   - byte-remap registration IDs in the copied output;
//   - verify the copied ScriptManifest.json loads;
//   - replay the snapshot's stdout.bin / stderr.bin.
// Failure at each step returns the exact v1 reason
// (hit:egen-restore / hit:copy-failed / hit:copy-manifest-load) and
// Served=false; the caller then falls back to a full compile (v1
// would try merge first -- not ported). Note v1's quirks are kept:
// restoreEgen has already replaced the live editorGen if the copy-out
// later fails.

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
	Served     bool
	Exit       int // snapshot meta exit code when Served
	Reasons    []string
	RemapFiles int // total registration-ID replacements (egen + out)
	DoRemap    bool
	OldID      string
	NewID      string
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
	oldID, newID, doRemap, _ := in.remapPair()
	res := ServeResult{DoRemap: doRemap, OldID: oldID, NewID: newID}
	// Defense in depth (1.0.20): a snapshot whose stored symbol is
	// bad is never served, even if a caller bypassed the HIT gates.
	// runCanonical already blocks this at hit:symbol-bad-snapshot.
	if in.SnapEgen != "" && symbolBad(in.SnapEgen) {
		res.Reasons = append(res.Reasons, "hit:symbol-bad-snapshot")
		return res
	}
	remapFiles := 0
	if doRemap {
		if err := restoreEgen(in.SnapEgen, in.EgenAbs); err != nil {
			res.Reasons = append(res.Reasons, "hit:egen-restore")
			return res
		}
		remapFiles += remapIDInDir(in.EgenAbs, oldID, newID)
	}
	clearCompiledDir(in.OutAbs)
	if err := copyTreeDir(in.SnapCompiled, in.OutAbs); err != nil {
		res.Reasons = append(res.Reasons, "hit:copy-failed")
		res.RemapFiles = remapFiles
		return res
	}
	if doRemap {
		remapFiles += remapIDInDir(in.OutAbs, oldID, newID)
	}
	if _, err := loadManifest(filepath.Join(in.OutAbs, scriptManifestName)); err != nil {
		res.Reasons = append(res.Reasons, "hit:copy-manifest-load")
		res.RemapFiles = remapFiles
		return res
	}
	if b, err := os.ReadFile(filepath.Join(in.CacheDir, snapshotStdoutName)); err == nil {
		_, _ = stdout.Write(b)
	}
	if b, err := os.ReadFile(filepath.Join(in.CacheDir, snapshotStderrName)); err == nil {
		_, _ = stderr.Write(b)
	}
	res.Served = true
	res.Exit = in.Meta.Exit
	res.RemapFiles = remapFiles
	return res
}

// serveHitDirs is a convenience wrapper building a minimal GateInput
// from explicit dirs (used by tests and simple callers). The caller
// must have already established that serving is safe (gates passed);
// this applies only the remap-length logic via registrationRemapPair.
func serveHitDirs(cacheDir, outAbs, egenAbs string, meta Meta, stdout, stderr io.Writer) ServeResult {
	in := &GateInput{
		CacheDir:     cacheDir,
		Key:          meta.Key,
		EgenAbs:      egenAbs,
		OutAbs:       outAbs,
		SnapEgen:     filepath.Join(cacheDir, editorGenDirName),
		SnapCompiled: filepath.Join(cacheDir, compiledDirName),
		Meta:         meta,
		MetaOK:       true,
	}
	return serveHit(in, stdout, stderr)
}
