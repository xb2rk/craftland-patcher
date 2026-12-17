package wrapper

import (
	"craftland/internal/generation"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"craftland/internal/merge"
	"craftland/internal/store"
)

// v2 wrapper entry point (skeleton). Modes via FCC_WRAPPER_V2:
//
//   - unset / anything else: delegateDirect to the real compiler
//     (safe off; writes nothing). This is the default.
//   - shadow: compute fingerprint + lock + HIT gates, append one
//     shadow-v2.jsonl decision line (would-take verdict + phased
//     hashMs/lockMs/gateMs/serveMs), then always delegateDirect.
//     Never serves, never stores; canonical decisions write no
//     shadow-log.jsonl (delegate-shaped spawns are the exception
//     below: they emit a v1-shaped delegate-direct line there).
//   - serve: execute the v2 decision -- HIT serve when gates pass,
//     else merge-serve (v1 PASS path: stub/isolated compile + paired
//     transform into prev space, store-on-success), else full compile
//     (captured) + atomic snapshot store. Shadow mode still never
//     predicts PASS: the iso compile is side-effectful, so shadow
//     parity keeps the documented equiv classification for PASS.
//
// Delegate-shaped argument lists (discover: -h/-ver/-agent/.../missing
// required flags) always delegateDirect in every mode. In shadow
// mode they also emit a delegate-direct record (verdict
// delegate-direct, joined args truncated to 240 bytes, v1
// convention) to shadow-v2.jsonl and, v1-shaped, to shadow-log.jsonl
// -- delegate spawns previously vanished from both trails, which is
// how the silent 17:39:14 spawn in measurement section 52 hid.
// A missing real compiler exits 3 before any delegation, as in v1.

// Run is the wrapper orchestrator entry point (called by the thin
// root main package, which forwards the ldflags-stamped version/mode).
func Run() int {
	started := time.Now()
	inv := discoverCurrent()
	if traceID() != "" && editorChild(os.Getenv("FCC_BUILD_KIND"), inv.Args) && !bypassCache(os.Getenv("FCC_BUILD_KIND"), inv.HasFlags) {
		defer func() {
			_ = appendJSONLine(filepath.Join(os.TempDir(), "fc-compiler-perf.jsonl"), map[string]any{
				"phase": "wrapper", "traceId": traceID(), "wrapperPid": os.Getpid(), "start": started.UnixMilli(), "end": time.Now().UnixMilli(), "compilerCalls": launches.Load(),
			})
		}()
	}
	if !inv.RealExeFound {
		fmt.Fprintln(os.Stderr, "[fcwrap2] real compiler missing: "+filepath.Join(inv.ExeDir, realExePrimaryName))
		return 3
	}
	if phase310OnlyRequested(inv) {
		return runPhase310Only(inv)
	}
	mode := wrapperMode()
	if mode == "" {
		return delegateForMode(inv, mode, defaultRunner())
	}
	if inv.Delegate {
		return delegateForMode(inv, mode, defaultRunner())
	}
	// Keep experimental snapshots out of Stable after a rollback.
	if strings.Contains(WrapperVersion, "-trial.") {
		inv.CacheRoot = filepath.Join(inv.CacheRoot, "trial-rg")
		if os.Getenv("FCC_BUILD_KIND") == "" {
			return defaultRunner().Direct(inv.RealExe, inv.Args, inv.Cwd)
		}
	}
	return runProfiled(inv, mode, defaultRunner(), os.Stdout, os.Stderr)
}

// delegateForMode delegates to the real compiler attached to stdio.
// In shadow mode only, it first records a delegate-direct shadow
// record: verdict delegate-direct with the joined args truncated to
// 240 bytes (v1 main.go delegate path). The record goes to
// shadow-v2.jsonl (ShadowV2Record.Args, Path pre-gate, Exit -1: the
// delegate exit code is decided by the real compiler, not v2) and
// to shadow-log.jsonl in v1 shape ({verdict, wrapper, args, ts} via
// observer.Emit) for like-for-like parity with v1's delegate line.
// Off/serve delegate spawns are not recorded (off writes nothing;
// serve-mode delegate-direct parity with v1 remains a known gap,
// see README). Logging errors are swallowed inside the observers:
// recording must never break or delay the delegate path beyond the
// write itself.
func delegateForMode(inv Invocation, mode string, r Runner) int {
	// Plain agent validation writes blobs without ScriptManifest.json. Never
	// let those files replace one half of an existing Studio generation.
	if mode == modeServe && agentValidation(inv.Args) && !bypassCache(os.Getenv("FCC_BUILD_KIND"), inv.HasFlags) {
		dir, err := os.MkdirTemp("", "craftland-validation-*")
		if err != nil {
			fmt.Fprintln(os.Stderr, "[fcwrap2] validation staging:", err)
			return 3
		}
		defer os.RemoveAll(dir)
		return r.Direct(inv.RealExe, append(inv.Args, "-o", dir), inv.Cwd)
	}
	if mode == modeShadow {
		joined := truncateStr(strings.Join(inv.Args, " "), delegateArgsMaxLen)
		logShadowV2(inv.CacheRoot, ShadowV2Record{
			Mode: mode, Verdict: verdictDelegateDirect, WouldVerdict: verdictDelegateDirect,
			Path: "pre-gate", Exit: -1, Args: joined,
		})
		observer{CacheRoot: inv.CacheRoot}.Emit(verdictDelegateDirect, map[string]any{"args": joined})
	}
	return r.Direct(inv.RealExe, inv.Args, inv.Cwd)
}

// Only handle explicitly marked validation. Unknown flags, explicit outputs,
// generation, release and ordinary command-line builds retain stock semantics.
func agentValidation(args []string) bool {
	input, agent := false, false
	for len(args) > 0 {
		if len(args) < 2 || args[1] == "" || strings.HasPrefix(args[1], "-") {
			return false
		}
		switch args[0] {
		case "-agent":
			agent = true
		case "-i":
			input = true
		case "-session":
		default:
			return false
		}
		args = args[2:]
	}
	return input && agent
}

// bypassCache reports whether this spawn must bypass the cache
// entirely: explicit release builds (-c) always do, and so does any
// FCC_BUILD_KIND other than preview/editor/empty.
func bypassCache(kind string, flags map[string]bool) bool {
	if flags["-c"] {
		return true
	}
	switch kind {
	case "preview", "editor", "":
		return false
	}
	return true
}

// runCanonical is the canonical-invocation orchestrator shared by
// shadow and serve modes (and by tests with a fake Runner).
// stdout/stderr receive replayed snapshot streams on a HIT serve.
func runCanonical(inv Invocation, mode string, r Runner, stdout, stderr io.Writer) int {
	if inv.CompilerExe == "" {
		inv.CompilerExe = inv.RealExe
	}
	start := time.Now()
	if stdout == nil {
		stdout = os.Stdout
	}
	if stderr == nil {
		stderr = os.Stderr
	}

	// Release and explicit builds use the original compiler with the
	// original stdio and arguments. No cache reads, merges or writes.
	if bypassCache(os.Getenv("FCC_BUILD_KIND"), inv.HasFlags) {
		lk, _, ok := acquireCacheLock(filepath.Join(inv.CacheRoot, lockDirName, lockNameForCwd(inv.Cwd)))
		if ok {
			defer lk.Release()
		}
		code := r.Direct(inv.RealExe, inv.Args, inv.Cwd)
		logShadowV2(inv.CacheRoot, ShadowV2Record{Mode: mode, Path: "direct", Verdict: "release-direct", Exit: code, ServeMs: time.Since(start).Milliseconds()})
		return code
	}
	fpRes := fingerprintPhase(inv)
	fp, hashes, hashesComplete, key, hashMs := fpRes.fp, fpRes.hashes, fpRes.complete, fpRes.key, fpRes.hashMs

	_ = os.MkdirAll(inv.CacheRoot, 0o755)
	lockPath := filepath.Join(inv.CacheRoot, lockDirName, lockNameForCwd(inv.Cwd))
	lk, waited, lockOK := acquireCacheLock(lockPath)
	lockMs := waited.Milliseconds()
	obs := observer{CacheRoot: inv.CacheRoot, Start: start, LockWaitMs: lockMs, HasLockWait: true}

	if !lockOK {
		logShadowV2(inv.CacheRoot, ShadowV2Record{
			Key: key, Mode: mode, Verdict: verdictLockTimeoutFallback,
			Path: "pre-gate", Exit: -1, HashMs: hashMs, LockMs: lockMs,
		})
		if mode == modeServe {
			obs.Emit(verdictLockTimeoutFallback, map[string]any{"key": key12(key)})
			code, _, _ := fullCompileWithRunner(r, inv.RealExe, inv.Args, inv.Cwd, inv.EgenAbs)
			return code
		}
		return r.Direct(inv.RealExe, inv.Args, inv.Cwd)
	}
	defer lk.Release()

	// Persist the fingerprint index under the lock, best effort
	// (a failed save only costs a future full rehash). Skipped when
	// hashing was incomplete so a partial walk cannot drop entries
	// for directories it never saw -- dropping is safe anyway
	// (next run rehashes), but completeness keeps the index warm.
	if hashesComplete {
		_ = fp.Save()
	}

	if !hashesComplete {
		// v1 order preserved: hash-incomplete is judged only after
		// the lock, so lock-timeout keeps priority over it.
		logShadowV2(inv.CacheRoot, ShadowV2Record{
			Key: key, Mode: mode, Verdict: verdictHashIncomplete,
			Path: "pre-gate", Exit: -1, HashMs: hashMs, LockMs: lockMs,
		})
		if mode == modeServe {
			obs.Emit(verdictHashIncomplete, map[string]any{"key": key12(key)})
			code, _, _ := fullCompileWithRunner(r, inv.RealExe, inv.Args, inv.Cwd, inv.EgenAbs)
			return code
		}
		lk.Release()
		return r.Direct(inv.RealExe, inv.Args, inv.Cwd)
	}

	gateRes := gatePhase(inv, mode, key, hashes, hashesComplete)
	in, decision, prevDir, hasPrev, bad, entry, gateMs := gateRes.in, gateRes.decision, gateRes.prevDir, gateRes.hasPrev, gateRes.bad, gateRes.entry, gateRes.gateMs
	pred := classifyPreflight(inv, in, decision, prevDir, hasPrev, bad)
	serveStart := time.Now()

	if mode == modeShadow {
		would := wouldVerdict(decision.Pass, hasPrev)
		decision.WouldVerdict = would
		decision.Verdict = would
		logShadowV2(inv.CacheRoot, applyCC12Trial(ShadowV2Record{
			Key: key, Mode: mode, Verdict: would, WouldVerdict: would,
			Path: decision.Path, Exit: -1, PlannerRoute: pred.Route, PlannerReason: pred.Reason, PlannerLate: pred.Late,
			HashMs: hashMs, LockMs: lockMs, GateMs: gateMs, ServeMs: 0,
			Reasons: decision.Reasons, Gates: decision.Gates,
		}, pred))
		// Release before delegating: the real compile that follows
		// is not ours to serialize, and holding the cache lock
		// across it would stall every other spawn of this project.
		lk.Release()
		return r.Direct(inv.RealExe, inv.Args, inv.Cwd)
	}

	if handled, code := servePhase(servePhaseInput{
		inv: inv, mode: mode, in: in, decision: &decision,
		prevDir: prevDir, hasPrev: hasPrev, bad: bad,
		key: key, hashes: hashes, hashMs: hashMs, lockMs: lockMs, gateMs: gateMs, serveStart: serveStart,
		obs: obs, pred: pred, stdout: stdout, stderr: stderr,
	}); handled {
		return code
	}

	// Full path (serve fallback for every gate/serve failure).
	slot, wait, overlap := fullSlot(inv.CacheRoot, os.Getenv("FCC_BUILD_KIND"))
	if slot != nil {
		defer slot.Release()
	}
	t0 := time.Now()
	wasBad := bad
	exactBefore := ""
	if wasBad && hashesComplete {
		exactBefore = exactHUDInput(inv.EgenAbs, inv.OutAbs)
	}
	code, outBuf, errBuf := fullCompileWithRunner(r, inv.RealExe, inv.Args, inv.Cwd, inv.EgenAbs)
	fields := map[string]any{"key": key12(key), "projectWaitMs": wait.Milliseconds(), "concurrentFull": overlap, "compilerWallMs": time.Since(t0).Milliseconds()}
	if slot != nil {
		slot.Release()
	}
	changedDuringWait := false
	if wait >= 100*time.Millisecond {
		after := fingerprintPhase(inv)
		changedDuringWait = !after.complete || after.key != key
	}
	if code == 0 {
		// A HUD table that remains empty after the entry wait gets no
		// additional wait after compile. The exact graph-only contract
		// below is the only cacheable incomplete symbol.
		post := inspectSymbol(inv.EgenAbs)
		bad = post.bad
		if wasBad && post.emptyHUD > 0 && entry == post {
			fields["unchangedEmptyHUD"] = post.emptyHUD
		} else if bad {
			bad = !waitGoodSymbol(inv.EgenAbs, postCompileSymbolRecheck)
		}
	}
	var verdict string
	exactHUD := ""
	if code == 0 && bad && exactBefore != "" && exactBefore == exactHUDInput(inv.EgenAbs, inv.OutAbs) && graphOnlyOutput(inv.OutAbs, hashes) {
		after := fingerprintPhase(inv)
		if after.complete && after.key == key {
			exactHUD = exactBefore
		}
	}
	if code == 0 && (!bad || exactHUD != "") && !changedDuringWait {
		editorSymbol, _ := generation.HashFileHex(filepath.Join(inv.EgenAbs, generation.EditorGenSymbolName))
		merge.RecordCost(inv.CacheRoot, inv.Cwd, "", t0, false)
		meta := Meta{
			Key: key, Cwd: inv.Cwd, ParentPID: os.Getppid(),
			Time: time.Now().Format(time.RFC3339), Exit: code,
			RegHash:         generation.RegFingerprint(inv.Cwd, inv.EgenAbs),
			CompilerHash:    generation.CompilerHashOf(inv.CompilerExe),
			GenerationToken: generation.GenerationTokenOfEgen(inv.EgenAbs),
			SymbolBad:       bad,
			ExactHUDInput:   exactHUD,
		}
		// contracts-normalized.json is a merge-gate input for the NEXT
		// spawn (v1 stores it on every successful full compile).
		// Only a sealed graph-only output can use the exact HUD lane.
		meta.fullCompile = hashesComplete
		meta.editorSymbol = editorSymbol
		// Full-compile candidate is the live pair (plan 4.2: full route enters the same VerifiedPair contract with empty staged dirs).
		pair := verifiedPair{}
		storeErr := storeWithRetry(compactPath(inv.CacheRoot, key), meta, hashes, pair.compiledOr(inv.OutAbs), pair.symbolOr(inv.EgenAbs), outBuf, errBuf, merge.NormalizedContractHashes(inv.Cwd))
		fullSec := round1(time.Since(t0).Seconds())
		switch {
		case storeErr != nil:
			verdict = verdictStoreFailed
			fields["storeError"] = storeErr.Error()
			fields["fullSec"] = fullSec
			decision.Reasons = append(decision.Reasons, "store-failed: "+storeErr.Error())
		case !hasPrev:
			verdict = verdictBaselineStored
			fields["fullSec"] = fullSec
			fields["symbolWasBad"] = wasBad
		case len(decision.Reasons) > 0:
			verdict = verdictGateBlocked
			fields["reasons"] = strings.Join(decision.Reasons, ",")
			fields["symbolWasBad"] = wasBad
		default:
			verdict = verdictFullStored
			fields["fullSec"] = fullSec
			fields["symbolWasBad"] = wasBad
		}
	} else {
		// No store: compile failed, or the symbol is still bad after
		// the recheck (v1 reason precedence: bad-symbol wins).
		verdict = verdictFullNoStore
		reason := "exit-code"
		if bad {
			reason = "bad-symbol"
		}
		if changedDuringWait {
			reason = "inputs-changed-during-wait"
		}
		fields["reason"] = reason
		fields["fullSec"] = round1(time.Since(t0).Seconds())
	}
	logShadowV2(inv.CacheRoot, applyCC12Trial(ShadowV2Record{
		Key: key, Mode: mode, Verdict: verdict, WouldVerdict: verdict,
		Path: "full", Exit: code, PlannerRoute: pred.Route, PlannerReason: pred.Reason, PlannerLate: pred.Late,
		HashMs: hashMs, LockMs: lockMs, GateMs: gateMs,
		ServeMs: time.Since(serveStart).Milliseconds(),
		Reasons: decision.Reasons, Gates: decision.Gates,
	}, pred))
	obs.Emit(verdict, fields)
	return code
}

// fingerprintResult is the outcome of the fingerprint phase.
type fingerprintResult struct {
	fp       *generation.Fingerprinter
	hashes   map[string]string
	complete bool
	key      string
	hashMs   int64
}

// fingerprintPhase runs indexed parallel hashing (hashMs), with v1's
// incomplete-hash retry before giving up, then derives the cache key.
func fingerprintPhase(inv Invocation) fingerprintResult {
	hashStart := time.Now()
	fp := generation.NewFingerprinter(inv.CacheRoot, inv.Cwd)
	hashes, hashesComplete := fp.FileHashes(inv.InDirs)
	for attempt := 0; !hashesComplete && attempt < hashRetryAttempts; attempt++ {
		time.Sleep(hashRetryDelay)
		hashes, hashesComplete = fp.FileHashes(inv.InDirs)
	}
	key := generation.ComputeKey(inv.Cwd, inv.Args, hashes)
	if c := generation.ProcessGeneration.Load(); c != nil {
		key = c.Input(key)
	}
	return fingerprintResult{
		fp: fp, hashes: hashes, complete: hashesComplete,
		key: key, hashMs: time.Since(hashStart).Milliseconds(),
	}
}

// gateResult is the outcome of the gate phase.
type gateResult struct {
	in       *GateInput
	decision Decision
	prevDir  string
	hasPrev  bool
	bad      bool
	entry    symbolState
	gateMs   int64
}

// gatePhase runs the entry symbol-wait, then the pure HIT gate
// pipeline, and resolves the previous snapshot for the key.
func gatePhase(inv Invocation, mode string, key string, hashes map[string]string, hashesComplete bool) gateResult {
	gateStart := time.Now()
	entry := inspectSymbol(inv.EgenAbs)
	bad := entry.bad
	// CompileInternal has awaited the entire write batch. A complete
	// empty HUD is still bad; only skip polling, never the guards.
	readyEmpty := mode == modeServe && entry.emptyHUD > 0 && os.Getenv("FCC_EDITORGEN_READY") == "1"
	if bad && !readyEmpty && waitGoodSymbol(inv.EgenAbs, entrySymbolWaitTimeout) {
		bad = false
	}
	in := buildGateInput(inv, key, hashes, hashesComplete, bad)
	decision := decideHit(in)
	prevDir, _, hasPrev := latestPrevSnapshot(inv.CacheRoot, inv.Cwd, key)
	return gateResult{
		in: in, decision: decision, prevDir: prevDir, hasPrev: hasPrev,
		bad: bad, entry: entry, gateMs: time.Since(gateStart).Milliseconds(),
	}
}

// servePhaseInput carries everything the serve phase needs.
type servePhaseInput struct {
	inv        Invocation
	mode       string
	in         *GateInput
	decision   *Decision
	prevDir    string
	hasPrev    bool
	bad        bool
	key        string
	hashes     map[string]string
	hashMs     int64
	lockMs     int64
	gateMs     int64
	serveStart time.Time
	obs        observer
	pred       preflightPrediction
	stdout     io.Writer
	stderr     io.Writer
}

// servePhase executes the HIT serve when gates pass, then the
// merge-serve attempt. handled=true means the spawn is finished and
// the returned code is the process exit code; otherwise the caller
// continues to the full-compile path. decision is mutated in place
// (serve/merge reasons and gates accumulate exactly as before).
func servePhase(inp servePhaseInput) (bool, int) {
	inv := inp.inv
	in := inp.in
	decision := inp.decision
	prevDir := inp.prevDir
	hasPrev := inp.hasPrev
	bad := inp.bad
	key := inp.key
	hashes := inp.hashes
	hashMs := inp.hashMs
	lockMs := inp.lockMs
	gateMs := inp.gateMs
	serveStart := inp.serveStart
	obs := inp.obs
	stdout := inp.stdout
	stderr := inp.stderr
	mode := inp.mode
	// Pinned generation read once at servePhase entry; threaded to the
	// merge attempt, its replication verify, the generation-changed
	// guard, symbol staging and the merge verified pair below.
	ctx := generation.ProcessGeneration.Load()
	// serve mode: execute HIT when gates pass.
	if decision.Pass {
		res := serveHit(in, stdout, stderr)
		if res.Served {
			logShadowV2(inv.CacheRoot, applyCC12Trial(ShadowV2Record{
				Key: key, Mode: mode, Verdict: verdictHit, WouldVerdict: verdictHit,
				Path: "hit", Exit: res.Exit,
				HashMs: hashMs, LockMs: lockMs, GateMs: gateMs,
				ServeMs: time.Since(serveStart).Milliseconds(),
				Reasons: decision.Reasons, Gates: decision.Gates,
				RegTokenRestored: res.RegTokenRestored, PlannerRoute: inp.pred.Route, PlannerReason: inp.pred.Reason, PlannerLate: inp.pred.Late,
			}, inp.pred))
			obs.Emit(verdictHit, map[string]any{
				"replication": res.Replication,
				"key":         key12(key), "regRemapped": res.DoRemap, "regRemapFiles": res.RemapFiles,
			})
			return true, res.Exit
		}
		// Serve-step failure (egen-restore/copy/...): record the v1
		// reason, then fall through to the merge attempt below (v1 order).
		decision.Reasons = append(decision.Reasons, res.Reasons...)
		serveReason := ""
		if len(res.Reasons) > 0 {
			serveReason = res.Reasons[0]
		}
		decision.Gates = append(decision.Gates, GateResult{Name: "hit.serve", Pass: false, Reason: serveReason})
		decision.Pass = false
	}

	// Merge-serve attempt (v1 PASS path, design 2.2 P-MERGE-*): HIT
	// failed (pure gates or serve steps), so try the previous-space
	// incremental merge before the full compile. Eligibility reasons
	// accumulate into the same list as the HIT reasons (v1
	// gateReasons); a terminal merge verdict is logged (v1 detail
	// shape via observer) and still falls through to full compile.
	gateReasons := append([]string{}, decision.Reasons...)
	if mReason, mOK := mergeEligibility(inv, in, prevDir, hasPrev, bad); mOK {
		decision.Gates = append(decision.Gates, GateResult{Name: "merge.eligible", Pass: true})
		prevHashes := loadHashes(prevDir)
		mergeStart := time.Now()
		var mergedDir string
		var isoOut, isoErr []byte
		var mVerdict string
		var regIDs merge.RegRemapIDs
		var detail *generation.Detail
		if plannerSuppressed(inp.pred, os.Getenv(plannerSuppressEnv)) {
			// CERTAIN-class late failure predicted pre-spawn: skip the
			// doomed isolated compile and fall through to the same full
			// compile the real failure would have reached.
			mVerdict = inp.pred.Late
			detail = suppressedDetail(inp.pred)
		} else {
			mergedDir, isoOut, isoErr, mVerdict, detail, regIDs = tryMergeServeTyped(ctx, inv.Cwd, inv.Vals, inv.HasFlags, inv.OutAbs, inv.EgenAbs, prevDir, inv.RealExe, prevHashes, hashes)
		}
		costKey := ""
		if detail != nil {
			costKey = detail.CostBucket
		}
		mergeFields := func() map[string]any {
			f := detail.Fields()
			f["key"] = key12(key)
			return f
		}
		var verified *replicationProof
		if mergedDir != "" {
			proof, stats, err := verifyReplication(ctx, mergedDir, filepath.Join(prevDir, editorGenDirName), readProof(prevDir))
			detail.SetExtra("replication", stats)
			verified = proof
			if err != nil {
				detail.SetExtra("replicationError", err.Error())
				_ = os.RemoveAll(mergedDir)
				mergedDir, mVerdict = "", "fallback-replication"
				gateReasons = append(gateReasons, "merge:replication")
			}
		}
		if mergedDir != "" && ctx != nil && (!ctx.Compatible(inv.EgenAbs) || !ctx.Unchanged()) {
			_ = os.RemoveAll(mergedDir)
			mergedDir, mVerdict = "", "fallback-generation-changed"
		}
		if mergedDir != "" {
			symbolDir, err := merge.StageMergeSymbol(ctx, inv.CacheRoot, filepath.Join(prevDir, editorGenDirName), mergedDir, regIDs)
			if err == nil {
				defer os.RemoveAll(symbolDir)
			}
			pair := verifiedPair{compiledDir: mergedDir, symbolDir: symbolDir, restoreSymbol: true, checkReplication: true, prior: verified, ctx: ctx}
			if err != nil {
				detail.ValidationError = err.Error()
				obs.Emit(merge.VerdictFallbackGenerationValidation, mergeFields())
				_ = os.RemoveAll(mergedDir)
			} else if stage, _, _, err := publishVerifiedPair(pair, inv.OutAbs, inv.EgenAbs); stage != pairOK {
				switch stage {
				case pairRestoreEgen:
					obs.Emit(verdictFallbackEgenRestore, mergeFields())
					_ = os.RemoveAll(mergedDir)
					store.ClearCompiledDir(inv.OutAbs, scriptManifestName)
				case pairCopyCompiled:
					obs.Emit(verdictFallbackMergeCopyOut, mergeFields())
					_ = os.RemoveAll(mergedDir)
					store.ClearCompiledDir(inv.OutAbs, scriptManifestName)
				case pairReplication, pairManifestLoad:
					// pairManifestLoad cannot occur with checkManifest=false; treat defensively as replication fallback.
					if err != nil {
						detail.SetExtra("replicationError", err.Error())
					}
					obs.Emit("fallback-replication-output", mergeFields())
					_ = os.RemoveAll(mergedDir)
					store.ClearCompiledDir(inv.OutAbs, scriptManifestName)
				default:
					// Unknown stage: treat defensively as replication fallback.
					if err != nil {
						detail.SetExtra("replicationError", err.Error())
					}
					obs.Emit("fallback-replication-output", mergeFields())
					_ = os.RemoveAll(mergedDir)
					store.ClearCompiledDir(inv.OutAbs, scriptManifestName)
				}
			} else {
				_, _ = stdout.Write(isoOut)
				_, _ = stderr.Write(isoErr)
				meta := Meta{
					verified: verified, parent: generationParent(prevDir),
					Key: key, Cwd: inv.Cwd, ParentPID: os.Getppid(),
					Time: time.Now().Format(time.RFC3339), Exit: 0,
					RegHash:         generation.RegFingerprint(inv.Cwd, symbolDir),
					CompilerHash:    generation.CompilerHashOf(inv.CompilerExe),
					GenerationToken: generation.GenerationTokenOfEgen(symbolDir),
				}
				// Publish from the isolated candidate, never from a mutable editor directory.
				if costKey != "" {
					merge.RecordCost(inv.CacheRoot, inv.Cwd, costKey, mergeStart, false)
				}
				if err := storeWithRetry(compactPath(inv.CacheRoot, key), meta, hashes, mergedDir, symbolDir, isoOut, isoErr, merge.NormalizedContractHashes(inv.Cwd)); err != nil {
					detail.SetExtra("storeError", err.Error())
					gateReasons = append(gateReasons, "store-failed: "+err.Error())
					mVerdict = verdictStoreFailed
				}
				_ = os.RemoveAll(mergedDir)
				logShadowV2(inv.CacheRoot, applyCC12Trial(ShadowV2Record{
					Key: key, Mode: mode, Verdict: mVerdict, WouldVerdict: mVerdict,
					Path: "merge", Exit: 0, PlannerRoute: inp.pred.Route, PlannerReason: inp.pred.Reason, PlannerLate: inp.pred.Late,
					HashMs: hashMs, LockMs: lockMs, GateMs: gateMs,
					ServeMs: time.Since(serveStart).Milliseconds(),
					Reasons: gateReasons, Gates: decision.Gates,
				}, inp.pred))
				obs.Emit(mVerdict, mergeFields())
				return true, 0
			}
		} else if mVerdict != "" {
			obs.Emit(mVerdict, mergeFields())
		}
		if costKey != "" {
			merge.RecordCost(inv.CacheRoot, inv.Cwd, costKey, mergeStart, true)
		}
	} else {
		decision.Gates = append(decision.Gates, GateResult{Name: "merge.eligible", Pass: false, Reason: mReason})
		gateReasons = append(gateReasons, mReason)
	}
	decision.Reasons = gateReasons
	return false, 0
}

func runProfiled(inv Invocation, mode string, r Runner, stdout, stderr io.Writer) int {
	if bypassCache(os.Getenv("FCC_BUILD_KIND"), inv.HasFlags) {
		return runCanonical(inv, mode, r, stdout, stderr)
	}
	c, err := generation.NewGeneration(inv.CompilerExe, inv.EgenAbs)
	if err != nil || !generation.ProcessGeneration.CompareAndSwap(nil, c) {
		reason := "busy_generation"
		if err != nil {
			reason = err.Error()
		}
		code := r.Direct(inv.RealExe, inv.Args, inv.Cwd)
		logShadowV2(inv.CacheRoot, ShadowV2Record{Mode: mode, Path: "direct", Verdict: "profile-passthrough", Reasons: []string{reason}, Exit: code})
		return code
	}
	defer generation.ProcessGeneration.CompareAndSwap(c, nil)
	return runCanonical(inv, mode, r, stdout, stderr)
}
