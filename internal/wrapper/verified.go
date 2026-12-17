package wrapper

import (
	"craftland/internal/generation"
	"path/filepath"

	"craftland/internal/store"
)

// pairStage identifies where publishVerifiedPair stopped, in the
// order the publish sequence runs.
type pairStage int

const (
	pairOK pairStage = iota
	pairRestoreEgen
	pairCopyCompiled
	pairManifestLoad
	pairReplication
)

// verifiedPair is a compiled tree plus its paired EditorGen that
// has already passed the caller's route checks. Callers own those
// verdicts (provenance, Meta, store/gate decisions, plan 4.2);
// publishVerifiedPair executes only the mechanical publish
// sequence for the pair and reports the stage it reached, which
// callers translate into their own reasons.
//
// A full-compile pair leaves compiledDir/symbolDir empty: those
// trees were just produced in place at the live locations, so
// there is nothing staged to copy or restore (and the writer must
// not clear them). compiledOr/symbolOr resolve such a pair
// against the live fallback.
type verifiedPair struct {
	compiledDir      string // staged compiled tree; "" = live outAbs (full compile)
	symbolDir        string // paired EditorGen to restore; "" = live egenAbs (full)
	archiveDir       string // if set, unpack archive from here instead of copying compiledDir
	archiveMeta      *Meta  // required when archiveDir set
	regRemap         *store.CopyRemap
	restoreSymbol    bool
	checkManifest    bool
	checkReplication bool
	graphOnly        bool
	graphOnlyBase    string // checkGraphOnly base dir when graphOnly
	prior            *replicationProof
	ctx              *generation.Context // pinned generation for replication checks; nil = writer fallback (see publishVerifiedPair)
}

// compiledOr returns the staged compiled tree, or live for a
// full-compile pair staged in place.
func (p verifiedPair) compiledOr(live string) string {
	if p.compiledDir != "" {
		return p.compiledDir
	}
	return live
}

// symbolOr returns the paired EditorGen, or live for a
// full-compile pair staged in place.
func (p verifiedPair) symbolOr(live string) string {
	if p.symbolDir != "" {
		return p.symbolDir
	}
	return live
}

// publishVerifiedPair publishes p into the live outAbs/egenAbs in
// serveHit's established order: restore the paired EditorGen over
// the live one (when restoreSymbol), clear the live compiled dir
// and replace it with the staged tree (or the unpacked archive),
// verify the copied manifest loads, then verify replication. It
// stops at the first failing stage and returns it with the
// proof/stats computed up to that point (zero before the
// replication stage, and the computed values even when that stage
// fails). regRemap is mutated in place by the restore and copy,
// exactly as the inline sequence mutated it.
func publishVerifiedPair(p verifiedPair, outAbs, egenAbs string) (pairStage, *replicationProof, replicationStats, error) {
	var proof *replicationProof
	var stats replicationStats
	ctx := p.ctx
	if ctx == nil {
		// Writer fallback: full/live pairs and legacy direct constructions
		// may not carry a pinned context, so read the process pin once at
		// writer entry here instead of in each replication callee.
		// Production HIT (serveHit pair build) and merge (servePhase)
		// paths always set p.ctx.
		ctx = generation.ProcessGeneration.Load()
	}
	if p.restoreSymbol {
		if err := restoreEgenFn(p.symbolDir, egenAbs, p.regRemap); err != nil {
			return pairRestoreEgen, proof, stats, err
		}
	}
	if p.compiledDir != "" || p.archiveDir != "" {
		store.ClearCompiledDir(outAbs, scriptManifestName)
		var err error
		if p.archiveDir != "" {
			err = unpackCompiled(p.archiveDir, outAbs, *p.archiveMeta, p.regRemap)
		} else {
			err = store.CopyTreeWithRemap(p.compiledDir, outAbs, p.regRemap)
		}
		if err != nil {
			return pairCopyCompiled, proof, stats, err
		}
	}
	if p.checkManifest {
		if _, err := generation.LoadManifest(filepath.Join(outAbs, scriptManifestName)); err != nil {
			return pairManifestLoad, proof, stats, err
		}
	}
	if p.checkReplication {
		var err error
		if p.graphOnly {
			stats, err = checkGraphOnly(ctx, outAbs, p.graphOnlyBase, p.regRemap)
		} else {
			proof, stats, err = verifyReplication(ctx, outAbs, egenAbs, p.prior)
		}
		if err != nil {
			return pairReplication, proof, stats, err
		}
	}
	return pairOK, proof, stats, nil
}
