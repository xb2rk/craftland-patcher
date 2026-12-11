package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// v2 wrapper entry point (skeleton). Modes via FCC_WRAPPER_V2:
//
//   - unset / anything else: delegateDirect to the real compiler
//     (safe off; writes nothing). This is the default.
//   - shadow: compute fingerprint + lock + HIT gates, append one
//     shadow-v2.jsonl decision line (would-take verdict + phased
//     hashMs/lockMs/gateMs/serveMs), then always delegateDirect.
//     Never serves, never stores, never writes shadow-log.jsonl.
//   - serve: execute the v2 decision -- HIT serve when gates pass,
//     else full compile (captured) + atomic snapshot store. Merge-
//     serve (v1 PASS path) is NOT ported: gate failures fall straight
//     through to full compile here.
//
// Delegate-shaped argument lists (discover: -h/-ver/-agent/.../missing
// required flags) always delegateDirect in every mode, with no
// shadow-v2 record, mirroring v1's no-shadow-record delegate rule.
// A missing real compiler exits 3 before any delegation, as in v1.

func main() { os.Exit(run()) }

func run() int {
	inv := discoverCurrent()
	if !inv.RealExeFound {
		fmt.Fprintln(os.Stderr, "[fcwrap2] real compiler missing: "+filepath.Join(inv.ExeDir, realExePrimaryName))
		return 3
	}
	mode := wrapperMode()
	if mode == "" {
		return delegateDirect(inv.RealExe, inv.Args, inv.Cwd)
	}
	if inv.Delegate {
		return delegateDirect(inv.RealExe, inv.Args, inv.Cwd)
	}
	return runCanonical(inv, mode, defaultRunner(), os.Stdout, os.Stderr)
}

// runCanonical is the canonical-invocation orchestrator shared by
// shadow and serve modes (and by tests with a fake Runner).
// stdout/stderr receive replayed snapshot streams on a HIT serve.
func runCanonical(inv Invocation, mode string, r Runner, stdout, stderr io.Writer) int {
	start := time.Now()
	if stdout == nil {
		stdout = os.Stdout
	}
	if stderr == nil {
		stderr = os.Stderr
	}

	// Fingerprint phase (hashMs): indexed parallel hashing, with
	// v1's incomplete-hash retry before giving up.
	hashStart := time.Now()
	fp := NewFingerprinter(inv.CacheRoot, inv.Cwd)
	hashes, hashesComplete := fp.FileHashes(inv.InDirs)
	for attempt := 0; !hashesComplete && attempt < hashRetryAttempts; attempt++ {
		time.Sleep(hashRetryDelay)
		hashes, hashesComplete = fp.FileHashes(inv.InDirs)
	}
	key := computeKey(inv.Cwd, inv.Args, hashes)
	hashMs := time.Since(hashStart).Milliseconds()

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

	// Gate phase (gateMs): entry symbol-wait, then the pure pipeline.
	gateStart := time.Now()
	bad := symbolBad(inv.EgenAbs)
	if bad && waitGoodSymbol(inv.EgenAbs, entrySymbolWaitTimeout) {
		bad = false
	}
	in := buildGateInput(inv, key, hashes, hashesComplete, bad)
	decision := decideHit(in)
	_, _, hasPrev := latestPrevSnapshot(inv.CacheRoot, inv.Cwd, key)
	gateMs := time.Since(gateStart).Milliseconds()
	serveStart := time.Now()

	if mode == modeShadow {
		would := wouldVerdict(decision.Pass, hasPrev)
		decision.WouldVerdict = would
		decision.Verdict = would
		logShadowV2(inv.CacheRoot, ShadowV2Record{
			Key: key, Mode: mode, Verdict: would, WouldVerdict: would,
			Path: decision.Path, Exit: -1,
			HashMs: hashMs, LockMs: lockMs, GateMs: gateMs, ServeMs: 0,
			Reasons: decision.Reasons, Gates: decision.Gates,
		})
		// Release before delegating: the real compile that follows
		// is not ours to serialize, and holding the cache lock
		// across it would stall every other spawn of this project.
		lk.Release()
		return r.Direct(inv.RealExe, inv.Args, inv.Cwd)
	}

	// serve mode: execute HIT when gates pass.
	if decision.Pass {
		res := serveHit(in, stdout, stderr)
		if res.Served {
			logShadowV2(inv.CacheRoot, ShadowV2Record{
				Key: key, Mode: mode, Verdict: verdictHit, WouldVerdict: verdictHit,
				Path: "hit", Exit: res.Exit,
				HashMs: hashMs, LockMs: lockMs, GateMs: gateMs,
				ServeMs: time.Since(serveStart).Milliseconds(),
				Reasons: decision.Reasons, Gates: decision.Gates,
			})
			obs.Emit(verdictHit, map[string]any{
				"key": key12(key), "regRemapped": res.DoRemap, "regRemapFiles": res.RemapFiles,
			})
			return res.Exit
		}
		// Serve-step failure (egen-restore/copy/...): record the v1
		// reason, then fall through to full compile (v1 would try
		// merge next; not ported).
		decision.Reasons = append(decision.Reasons, res.Reasons...)
		serveReason := ""
		if len(res.Reasons) > 0 {
			serveReason = res.Reasons[0]
		}
		decision.Gates = append(decision.Gates, GateResult{Name: "hit.serve", Pass: false, Reason: serveReason})
		decision.Pass = false
	}

	// Full path (serve fallback for every gate/serve failure).
	t0 := time.Now()
	wasBad := bad
	code, outBuf, errBuf := fullCompileWithRunner(r, inv.RealExe, inv.Args, inv.Cwd, inv.EgenAbs)
	if code == 0 && bad {
		// Short recheck only (v1): the editor rewrites the symbol
		// file after our exit, so long waits cannot succeed. If
		// still bad, store anyway flagged SymbolBad; a later spawn
		// can HIT-serve once its symbol is good and the generation
		// matches (snapSymbolServeOK).
		if waitGoodSymbol(inv.EgenAbs, postCompileSymbolRecheck) {
			bad = false
		}
	}
	var verdict string
	fields := map[string]any{"key": key12(key)}
	if code == 0 {
		meta := Meta{
			Key: key, Cwd: inv.Cwd, ParentPID: os.Getppid(),
			Time: time.Now().Format(time.RFC3339), Exit: code,
			RegHash:      regFingerprint(inv.Cwd, inv.EgenAbs),
			CompilerHash: compilerHashOf(inv.RealExe), SymbolBad: bad,
		}
		// contractNorm=nil: contracts-normalized.json is a merge-gate
		// input; merge-serve is not ported in the skeleton. A v1
		// binary reading this snapshot simply fails its contract
		// gate and full-compiles -- safe, never wrong.
		storeSnapshot(in.CacheDir, meta, hashes, inv.OutAbs, inv.EgenAbs, outBuf, errBuf, nil)
		fullSec := round1(time.Since(t0).Seconds())
		switch {
		case bad:
			verdict = verdictFullStored
			fields["fullSec"] = fullSec
			fields["symbolWasBad"] = wasBad
			fields["symbolBadAtStore"] = true
		case !hasPrev:
			verdict = verdictBaselineStored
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
		verdict = verdictFullNoStore
		reason := "exit-code"
		if bad {
			reason = "bad-symbol"
		}
		fields["reason"] = reason
		fields["fullSec"] = round1(time.Since(t0).Seconds())
	}
	logShadowV2(inv.CacheRoot, ShadowV2Record{
		Key: key, Mode: mode, Verdict: verdict, WouldVerdict: verdict,
		Path: "full", Exit: code,
		HashMs: hashMs, LockMs: lockMs, GateMs: gateMs,
		ServeMs: time.Since(serveStart).Milliseconds(),
		Reasons: decision.Reasons, Gates: decision.Gates,
	})
	obs.Emit(verdict, fields)
	return code
}
