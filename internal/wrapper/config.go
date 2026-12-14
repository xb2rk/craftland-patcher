package wrapper

import (
	"os"
	"runtime"
	"time"
)

// Centralised environment / file-layout / timeout / boundary constants.
// String values are byte-for-byte identical to wrapper/config.go
// (v1): env spellings, snapshot file names and the registration prefix are
// an external contract with the editor / compiler and with existing
// on-disk v1 snapshots. v2 additions are marked as such.

// v1 environment variables (unchanged spellings).
const (
	envWrapperDebug = "FCC_WRAPPER_DEBUG"
	envStubServe    = "FCC_STUB_SERVE"
	envStubShadow   = "FCC_STUB_SHADOW"
	envCacheDir     = "FCC_CACHE_DIR"
)

// v2 environment variable / modes. Unset (or any other value) is the safe
// default: delegate directly to the real compiler, exactly like a
// non-canonical v1 invocation, writing no shadow logs at all.
const (
	envWrapperV2 = "FCC_WRAPPER_V2"
	modeShadow   = "shadow"
	modeServe    = "serve"

	// envParallelIso enables parallel isolated compiles for disjoint
	// changed-graph sets (design section 4, docs/audits/v2-wrapper-design.md).
	// Default OFF (unset or any value other than "1"): merge-serve uses
	// the sequential stub/full isolated compile exactly as before.
	envParallelIso = "FCC_V2_PARALLEL_ISO"
	// envParallelIsoDebug dumps both canonical forms to
	// <cacheRoot>/parallel-canon-debug/ when the parallel oracle rejects
	// a shard (canon-mismatch), so the differing field can be diffed
	// offline. Default OFF; never affects the verdict.
	envParallelIsoDebug = "FCC_V2_PARALLEL_ISO_DEBUG"
	// envM2Append enables append-interface serving (docs/M2-DESIGN.md):
	// graphs whose interface grew append-only may merge-serve instead
	// of falling back to a full compile. Default OFF; the frequency
	// gate in the design doc decides if/when this becomes default.
	envM2Append = "FCC_V2_M2_APPEND"
	// envFullIncremental enables delete/rename interface serving
	// (docs/RESEARCH-FULL-INCREMENTAL.md): append-only growth (M2)
	// plus member deletions and renames, gated by a reverse
	// reference index over prev blobs. Default OFF.
	envFullIncremental = "FCC_V2_FULL_INCREMENTAL"
)

// maxParallelIsoWorkers bounds concurrent shard compiler processes.
// Each real compiler process is single-threaded internally but separate
// OS processes on disjoint graph sets are independent; the bound keeps
// the extra editorGen staging copies and compiler memory blow-ups
// (design 4.2 barrier 4/5) capped.
const maxParallelIsoWorkers = 4

// parallelIsoEnabled reports whether FCC_V2_PARALLEL_ISO=1 was requested.
func parallelIsoEnabled() bool {
	return os.Getenv(envParallelIso) == "1"
}

// m2AppendEnabled reports whether append-interface serving (M2) is on.
func m2AppendEnabled() bool {
	return os.Getenv(envM2Append) == "1"
}

// fullIncrementalEnabled reports whether delete/rename interface
// serving is on. It implies M2 append serving.
func fullIncrementalEnabled() bool {
	return os.Getenv(envFullIncremental) == "1"
}

func appendServingEnabled() bool {
	return m2AppendEnabled() || fullIncrementalEnabled()
}

// parallelIsoWorkers returns the shard worker bound: min(maxParallelIsoWorkers, NumCPU).
func parallelIsoWorkers() int {
	n := runtime.NumCPU()
	if n < 1 {
		return 1
	}
	if n > maxParallelIsoWorkers {
		return maxParallelIsoWorkers
	}
	return n
}

// DefaultWrapperMode (ldflags -X main.defaultWrapperMode (root main forwards to DefaultWrapperMode)=shadow|serve) selects
// the mode when FCC_WRAPPER_V2 is unset. Production builds leave it empty
// (safe delegate); the parity-soak binary sets it to shadow at link time
// because editor spawns never carry FCC_WRAPPER_V2 in their environment.
var DefaultWrapperMode string

// wrapperMode returns the v2 mode requested by the environment:
// "shadow", "serve", or "" (off / safe default).
func wrapperMode() string {
	switch os.Getenv(envWrapperV2) {
	case modeShadow, modeServe:
		return os.Getenv(envWrapperV2)
	default:
		if DefaultWrapperMode == modeShadow || DefaultWrapperMode == modeServe {
			return DefaultWrapperMode
		}
		return ""
	}
}

const (
	scriptManifestName  = "ScriptManifest.json"
	editorGenSymbolName = "EditorGenSymbol.json"
	snapshotHashesName  = "hashes.json"
	// Old PASS snapshots may contain graph IDs from a different generation.
	// Both direct hits and previous-snapshot discovery must reject them.
	snapshotMetaName        = "meta.r17.json"
	contractsNormalizedName = "contracts-normalized.json" // written only when a contractNorm map is supplied (merge port pending)
	snapshotStdoutName      = "stdout.bin"
	snapshotStderrName      = "stderr.bin"
	lockDirName             = "locks"
	fcConfigName            = "fcconfig.json"
	shadowLogName           = "shadow-log.jsonl" // v1 trail (serve mode)
	shadowV2LogName         = "shadow-v2.jsonl"  // v2-only: shadow decisions and serve decisions
	stringCollectionName    = "StringCollection.json"
	fpIndexDirName          = "fpindex" // v2: <cacheRoot>/fpindex/<fpIndexNameForCwd>.json

	assetsDirName        = "Assets"
	librariesDirName     = "Libraries"
	compiledDirName      = "compiled"
	editorGenDirName     = "editorGen"
	extFCCB              = ".fccb"
	cacheFallbackDirName = ".fc-cache"
	cacheDirName         = "craftland-fccompile-cache"

	realExePrimaryName  = "fccompile_external.real.exe"
	realExeFallbackName = "fccompile.exe"

	snapshotStageSuffix = ".stage" // v1 suffix, kept for parity of leftover names
	// snapshotOldPrefix is prepended to the ".old-<timestamp>" suffix
	// used when parking the previous cache dir during storeSnapshot.
	snapshotOldPrefix = ".old-"
)

const (
	lockWaitTimeout  = 240 * time.Second
	staleLockAge     = 60 * time.Second
	lockPollInterval = 250 * time.Millisecond

	// snapshotPruneKeepPerCwd is how many snapshots per project (cwd)
	// the scoped post-store prune retains (v1 kept 3 per project).
	snapshotPruneKeepPerCwd = 3

	waitStableEgenTimeout = 3 * time.Second
	waitStableEgenPoll    = 250 * time.Millisecond

	// entrySymbolWaitTimeout matches v1 HEAD run() (20s), NOT the 6s in
	// docs/audits/v2-wrapper-design.md table P0/G2: the live code is the
	// evidence and shadow parity must reproduce v1's decision, so code
	// wins over the design table. Revisit explicitly at cutover.
	entrySymbolWaitTimeout = 20 * time.Second
	// postCompileSymbolRecheck matches v1: short recheck only, because
	// the editor rewrites EditorGenSymbol.json after our exit.
	postCompileSymbolRecheck = 2 * time.Second

	hashRetryAttempts = 3
	hashRetryDelay    = 700 * time.Millisecond

	// waitGoodSymbol adaptive early-exit (v1 values, now named): a bad
	// symbol whose editorGen signature is unchanged for this many
	// consecutive polls AND at least waitGoodSymbolMinElapsed has elapsed
	// since the wait started is semantic, not transient.
	waitGoodSymbolStablePolls = 8
	waitGoodSymbolMinElapsed  = 3 * time.Second

	// fullCompile "new file stream error" retry backoffs (v1 values).
	fullCompileStreamRetryBackoff1 = time.Second
	fullCompileStreamRetryBackoff2 = 2500 * time.Millisecond

	// storeSnapshotRetrySleep is the pause between storeSnapshot's two
	// attempts (v1 value).
	storeSnapshotRetrySleep = 500 * time.Millisecond

	// lockAcquireDefaultPoll is the fallback poll used when
	// acquireCacheLockTimeout is called with a non-positive poll
	// (v1 value; distinct from lockPollInterval, the production poll
	// used by acquireCacheLock).
	lockAcquireDefaultPoll = 10 * time.Millisecond

	fpIndexVersion = 1
)

// lockHeartbeatInterval is how often the lock holder touches the lock
// mtime (see cacheLock in lock.go) so waiters can reclaim an orphaned
// lock after staleLockAge without ever stealing a live holder's lock.
// It is a var, as in v1 (wrapper/config.go), so tests can
// shorten it (and restore it); the production default is 10s.
var lockHeartbeatInterval = 10 * time.Second

// defaultBoundary is the multipart boundary passed to isolated
// (merge/stub) compiles when the invocation carries no -bnd (v1 value).
const defaultBoundary = "-----------boundary-----------"

// registrationIDPrefix is the key prefix searched for in
// EditorGenSymbol.json. The "REGISTERATION" spelling is the compiler's
// real (mis)spelling in generated files; do not "correct" it.
const registrationIDPrefix = "EDITOR_GEN_RESOURCE_REGISTERATION_ID"

var regFingerprintExts = map[string]bool{
	".prefab": true,
	".ui":     true,
	".scene":  true,
	".fab":    true,
}

// inputHashExts are the source extensions hashed for the cache key in
// fileHashes (plus their ".meta" sidecars).
var inputHashExts = map[string]bool{
	".fcg":  true,
	".fcc":  true,
	".fcgt": true,
}

// WrapperVersion is a var (not a const) so a build can stamp it with
// -ldflags -X main.wrapperVersion (root main forwards to WrapperVersion)=<version>. The v1 default was
// "v9.10-reggate" in source; the v2 skeleton default is deliberately
// distinct so shadow-v2 and v1 shadow-log records are never confused.
var WrapperVersion = "v2.0-skeleton"
