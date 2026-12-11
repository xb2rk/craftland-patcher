package main

import "time"

// Centralised environment / file-layout / timeout / boundary constants.
// Values are unchanged from the pre-refactor literals; renaming only
// the identifiers is safe. Do not rename the string values themselves:
// env var spellings, snapshot file names and the registration prefix
// are an external contract with the editor / compiler and existing
// on-disk snapshots.

const (
	envWrapperDebug = "FCC_WRAPPER_DEBUG"
	envStubServe    = "FCC_STUB_SERVE"
	envStubShadow   = "FCC_STUB_SHADOW"
	envCacheDir     = "FCC_CACHE_DIR"
)

const (
	scriptManifestName      = "ScriptManifest.json"
	editorGenSymbolName     = "EditorGenSymbol.json"
	snapshotHashesName      = "hashes.json"
	snapshotMetaName        = "meta.json"
	contractsNormalizedName = "contracts-normalized.json"
	snapshotStdoutName      = "stdout.bin"
	snapshotStderrName      = "stderr.bin"
	lockDirName             = "locks"
	fcConfigName            = "fcconfig.json"
	shadowLogName           = "shadow-log.jsonl"
	stringCollectionName    = "StringCollection.json"

	assetsDirName        = "Assets"
	librariesDirName     = "Libraries"
	compiledDirName      = "compiled"
	editorGenDirName     = "editorGen"
	extFCCB              = ".fccb"
	cacheFallbackDirName = ".fc-cache"
	cacheDirName         = "craftland-fccompile-cache"

	realExePrimaryName  = "fccompile_external.real.exe"
	realExeFallbackName = "fccompile.exe"

	snapshotStageSuffix = ".stage"
	// snapshotOldPrefix is prepended to the ".old-<timestamp>" suffix
	// used when parking the previous cache dir during storeSnapshot.
	snapshotOldPrefix = ".old-"
)

const (
	lockWaitTimeout  = 240 * time.Second
	staleLockAge     = 60 * time.Second
	lockPollInterval = 250 * time.Millisecond

	waitStableEgenTimeout = 3 * time.Second
	waitStableEgenPoll    = 250 * time.Millisecond
)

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

// wrapperVersion is a var (not a const) so a build can stamp it with
// -ldflags -X main.wrapperVersion=<version>. The default value is
// unchanged from the pre-refactor build.
var lockHeartbeatInterval = 10 * time.Second

var wrapperVersion = "v9.10-reggate"
