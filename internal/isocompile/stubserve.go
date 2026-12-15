package isocompile

import (
	"craftland/internal/compwire"
	"craftland/internal/generation"
	"craftland/internal/pathutil"
	"craftland/internal/strutil"
	"fmt"
	"os"
	"path/filepath"
)

// stubserve: stub-serve orchestration — tryStubServeAttempt (stub as
// primary iso source, same post gates as the full iso path) and
// runStubShadow (probe only; never changes a verdict). Ported from
// wrapper/stubshadow.go (v1) per
// docs/audits/v2-wrapper-design.md section 1.1; mechanically split out
// of the original stubserve.go monolith (stub generation +
// stageAndCompileStub in stage.go, canonical comparators in canon.go),
// bodies v1-verbatim. The real compiler path is an explicit parameter
// instead of v1's realExePath() re-resolution.

// runStubShadow is a shadow-only stub-slicing probe: it recompiles the
// changed graphs against signature-only stubs for every dependency and
// records timing plus a canonical equivalence verdict in detail. It never
// influences the served output and never updates the iso cost stats.
// RunStubShadow is the shadow-only stub probe (see below).
func RunStubShadow(c Compiler, canonFn CanonFunc, ctx *generation.Context, cwd string, vals map[string]string, hasFlags map[string]bool, egenAbs, isoCompiledDir, realExe, cacheRoot string, closure, changedGIDSet map[string]bool, g2p map[string]string, modified, added []string, detail *generation.Detail) {
	defer func() {
		if r := recover(); r != nil {
			detail.SetExtra("stubErr", fmt.Sprintf("panic %v", r))
		}
	}()
	stubCompiled, stubDir, outBuf, errBuf, stubSec, runErr := StageStubCompile(c, cwd, vals, hasFlags, egenAbs, realExe, cacheRoot, closure, changedGIDSet, g2p, added, nil)
	defer os.RemoveAll(stubDir)
	detail.SetExtra("stubSec", strutil.Round1(stubSec))
	if runErr != nil {
		detail.SetExtra("stubExit", 1)
		detail.SetExtra("stubErr", strutil.TruncateStr(string(errBuf)+string(outBuf), 200))
		return
	}
	detail.SetExtra("stubExit", 0)
	mapsI := generation.BuildGenMaps(isoCompiledDir)
	mapsS := generation.BuildGenMaps(stubCompiled)
	propI := generation.PropNameIndex(isoCompiledDir)
	propS := generation.PropNameIndex(stubCompiled)
	evI := generation.EventIndexByID(isoCompiledDir)
	evS := generation.EventIndexByID(stubCompiled)
	allEqual := true
	for _, rel := range append(append([]string{}, modified...), added...) {
		pi := generation.FindBlobKind(isoCompiledDir, rel, false)
		ps := generation.FindBlobKind(stubCompiled, rel, false)
		if pi == "" || ps == "" {
			allEqual = false
			detail.SetExtra("stubDiff", rel+" blob missing")
			break
		}
		gi := compwire.DecodeMsg(compwire.UnwrapBlob(pathutil.ReadFileBytes(pi)), "Graph")
		gs := compwire.DecodeMsg(compwire.UnwrapBlob(pathutil.ReadFileBytes(ps)), "Graph")
		ci := canonFn(ctx, gi, mapsI, propI, evI)
		cs := canonFn(ctx, gs, mapsS, propS, evS)
		if ci != cs {
			allEqual = false
			detail.SetExtra("stubDiff", rel+" canon mismatch")
			break
		}
	}
	detail.SetExtra("stubCanon", allEqual)
}

// tryStubServeAttempt runs the stub-isolated compile as the primary iso
// source and feeds its output through the same merge gates as the full
// iso path. Any failure returns ok=false and the caller falls back to the
// full isolated compile. Stub samples never update the iso cost stats.
func TryStubServeAttempt(c Compiler, mergeFn MergeFunc, ctx *generation.Context, cwd string, vals map[string]string, hasFlags map[string]bool, egenAbs, realExe, cacheRoot string, closure, changedGIDSet map[string]bool, g2p map[string]string, modified, changedGIDs, added []string, prevDir string, prevManifest map[string]any, detail *generation.Detail) (mergedDir string, outB, errB []byte, verdict string, ids generation.RegRemapIDs, ok bool) {
	defer func() {
		if r := recover(); r != nil {
			detail.StubServeErr = fmt.Sprintf("panic %v", r)
			mergedDir, outB, errB, verdict, ids, ok = "", nil, nil, "", generation.RegRemapIDs{}, false
		}
	}()
	stubCompiled, stubDir, outBuf, errBuf, stubSec, runErr := StageStubCompile(c, cwd, vals, hasFlags, egenAbs, realExe, cacheRoot, closure, changedGIDSet, g2p, added, detail)
	defer os.RemoveAll(stubDir)
	detail.SetExtra("stubSec", strutil.Round1(stubSec))
	if runErr != nil {
		detail.StubServeErr = strutil.TruncateStr(string(errBuf)+string(outBuf), 200)
		return "", nil, nil, "", generation.RegRemapIDs{}, false
	}
	isoManifestS, err2 := generation.LoadManifest(filepath.Join(stubCompiled, generation.ScriptManifestName))
	if err2 != nil {
		detail.StubServeErr = "stub manifest load failed"
		return "", nil, nil, "", generation.RegRemapIDs{}, false
	}
	if pb, err3 := os.ReadFile(filepath.Join(prevDir, generation.CompiledDirName, generation.StringCollectionName)); err3 == nil {
		ib, err4 := os.ReadFile(filepath.Join(stubCompiled, generation.StringCollectionName))
		mode := generation.SameCollection(pb, ib)
		detail.SetExtra("stubCollection", mode)
		if err4 != nil || mode == "different" {
			detail.StubServeErr = "stringcollection mismatch"
			return "", nil, nil, "", generation.RegRemapIDs{}, false
		}
	}
	detail2 := detail.Clone()
	mDir, o3, e3, verdict3, _, ids3 := mergeFn(ctx, stubCompiled, isoManifestS, prevDir, egenAbs, prevManifest, g2p, changedGIDSet, modified, added, cacheRoot, outBuf, errBuf, detail2)
	if mDir == "" {
		detail.StubAttempt = verdict3
		// Gate diagnostics from the inner merge must survive so the
		// outer logger can explain the stub failure. Typed fields
		// copy across; the stub-prefixed pair/unmapped samples are
		// the classified retry inputs for TryEarlyServeAttempts.
		detail.Conflicts = detail2.Conflicts
		detail.ConflictGraph = detail2.ConflictGraph
		detail.BodyGroupMismatch = detail2.BodyGroupMismatch
		detail.BodyGroupVerified = detail2.BodyGroupVerified
		detail.ValidationError = detail2.ValidationError
		detail.StubUnmapped = detail2.UnmappedSample
		detail.SetExtra("stubPairMismatch", detail2.PairMismatch)
		// M2 classification must survive the stub failure path too —
		// it is the frequency signal for the design-doc decision gate.
		detail.InterfaceAppendOnly = detail2.InterfaceAppendOnly
		detail.InterfaceAddedMembers = detail2.InterfaceAddedMembers
		detail.M2AppendGraphs = detail2.M2AppendGraphs
		detail.DanglingRef = detail2.DanglingRef
		detail.FullIncrementalRefsChecked = detail2.FullIncrementalRefsChecked
		return "", nil, nil, "", generation.RegRemapIDs{}, false
	}
	*detail = *detail2
	detail.SetExtra("stubServe", true)
	detail.SetExtra("stubSec", strutil.Round1(stubSec))
	return mDir, o3, e3, verdict3, ids3, true
}
