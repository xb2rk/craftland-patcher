package wrapper

import (
	"craftland/internal/compwire"
	"craftland/internal/generation"
	"craftland/internal/merge"
	"craftland/internal/pathutil"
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
func runStubShadow(ctx *generation.Context, cwd string, vals map[string]string, hasFlags map[string]bool, egenAbs, isoCompiledDir, realExe, cacheRoot string, closure, changedGIDSet map[string]bool, g2p map[string]string, modified, added []string, detail map[string]any) {
	defer func() {
		if r := recover(); r != nil {
			detail["stubErr"] = fmt.Sprintf("panic %v", r)
		}
	}()
	stubCompiled, stubDir, outBuf, errBuf, stubSec, runErr := stageAndCompileStub(cwd, vals, hasFlags, egenAbs, realExe, cacheRoot, closure, changedGIDSet, g2p, added, nil)
	defer os.RemoveAll(stubDir)
	detail["stubSec"] = round1(stubSec)
	if runErr != nil {
		detail["stubExit"] = 1
		detail["stubErr"] = truncateStr(string(errBuf)+string(outBuf), 200)
		return
	}
	detail["stubExit"] = 0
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
			detail["stubDiff"] = rel + " blob missing"
			break
		}
		gi := compwire.DecodeMsg(compwire.UnwrapBlob(pathutil.ReadFileBytes(pi)), "Graph")
		gs := compwire.DecodeMsg(compwire.UnwrapBlob(pathutil.ReadFileBytes(ps)), "Graph")
		ci := merge.CanonGraphStr(ctx, gi, mapsI, propI, evI)
		cs := merge.CanonGraphStr(ctx, gs, mapsS, propS, evS)
		if ci != cs {
			allEqual = false
			detail["stubDiff"] = rel + " canon mismatch"
			break
		}
	}
	detail["stubCanon"] = allEqual
}

// tryStubServeAttempt runs the stub-isolated compile as the primary iso
// source and feeds its output through the same merge gates as the full
// iso path. Any failure returns ok=false and the caller falls back to the
// full isolated compile. Stub samples never update the iso cost stats.
func tryStubServeAttempt(ctx *generation.Context, cwd string, vals map[string]string, hasFlags map[string]bool, egenAbs, realExe, cacheRoot string, closure, changedGIDSet map[string]bool, g2p map[string]string, modified, changedGIDs, added []string, prevDir string, prevManifest map[string]any, detail map[string]any) (mergedDir string, outB, errB []byte, verdict string, ids merge.RegRemapIDs, ok bool) {
	defer func() {
		if r := recover(); r != nil {
			detail["stubServeErr"] = fmt.Sprintf("panic %v", r)
			mergedDir, outB, errB, verdict, ids, ok = "", nil, nil, "", merge.RegRemapIDs{}, false
		}
	}()
	stubCompiled, stubDir, outBuf, errBuf, stubSec, runErr := stageAndCompileStub(cwd, vals, hasFlags, egenAbs, realExe, cacheRoot, closure, changedGIDSet, g2p, added, detail)
	defer os.RemoveAll(stubDir)
	detail["stubSec"] = round1(stubSec)
	if runErr != nil {
		detail["stubServeErr"] = truncateStr(string(errBuf)+string(outBuf), 200)
		return "", nil, nil, "", merge.RegRemapIDs{}, false
	}
	isoManifestS, err2 := generation.LoadManifest(filepath.Join(stubCompiled, scriptManifestName))
	if err2 != nil {
		detail["stubServeErr"] = "stub manifest load failed"
		return "", nil, nil, "", merge.RegRemapIDs{}, false
	}
	if pb, err3 := os.ReadFile(filepath.Join(prevDir, compiledDirName, stringCollectionName)); err3 == nil {
		ib, err4 := os.ReadFile(filepath.Join(stubCompiled, stringCollectionName))
		mode := merge.SameCollection(pb, ib)
		detail["stubCollection"] = mode
		if err4 != nil || mode == "different" {
			detail["stubServeErr"] = "stringcollection mismatch"
			return "", nil, nil, "", merge.RegRemapIDs{}, false
		}
	}
	detail2 := make(map[string]any, len(detail))
	for k, v := range detail {
		detail2[k] = v
	}
	innerOpts := defaultMergeOptions()
	innerOpts.StubAttempt = nil
	mDir, o3, e3, verdict3, _, ids3 := merge.MergeFromIso(ctx, innerOpts, stubCompiled, isoManifestS, prevDir, egenAbs, prevManifest, g2p, changedGIDSet, modified, added, cacheRoot, outBuf, errBuf, detail2)
	if mDir == "" {
		detail["stubAttemptVerdict"] = verdict3
		for _, key := range []string{"conflicts", "conflictGraph", "bodyGroupMismatch", "bodyGroupVerified", "validationError"} {
			if v, ok := detail2[key]; ok {
				detail[key] = v
			}
		}
		if us, ok := detail2["unmappedSample"]; ok {
			detail["stubUnmappedSample"] = us
		}
		if pm, ok := detail2["pairMismatch"]; ok {
			detail["stubPairMismatch"] = pm
		}
		// M2 classification must survive the stub failure path too —
		// it is the frequency signal for the design-doc decision gate.
		for _, k := range []string{"interfaceAppendOnly", "interfaceAddedMembers", "m2AppendGraphs", "danglingRef", "fullIncrementalRefsChecked"} {
			if v, ok := detail2[k]; ok {
				detail[k] = v
			}
		}
		return "", nil, nil, "", merge.RegRemapIDs{}, false
	}
	for k, v := range detail2 {
		detail[k] = v
	}
	detail["stubServe"] = true
	detail["stubSec"] = round1(stubSec)
	return mDir, o3, e3, verdict3, ids3, true
}
