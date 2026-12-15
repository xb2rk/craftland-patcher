package merge

import (
	"errors"
	"os/exec"

	"craftland/internal/generation"
)

// Options carries the wrapper-side capabilities the merge engine
// needs from internal/wrapper: compiler execution, project-root
// preparation, temp fcconfig mirroring, and the stub-compile hooks
// (stageAndCompileStub, tryStubServeAttempt, runStubShadow), which
// stay in wrapper. The zero value is valid for the core merge
// (MergeFromIso); compile paths fail closed on a nil RunCompiler
// and skip stub paths when the stub hooks are nil.
//
// PrepRoot returns an opaque handle (any) because the concrete
// undo token ([]rootPrep) is an unexported wrapper type that this
// package cannot name. The wrapper adapter converts it; the merge
// engine only passes the token back to CleanRoot, in the same
// order wrapper code did (prep -> compile -> clean).
type Options struct {
	// ParallelEnabled/Workers mirror wrapper parallelSettings()
	// (ldflags defaults + env), resolved by the wrapper when it
	// builds Options. Workers is only read when ParallelEnabled.
	ParallelEnabled bool
	Workers         int
	// RunCompiler runs one compiler process (wrapper runCompiler).
	RunCompiler func(cmd *exec.Cmd) error
	// PrepRoot/CleanRoot are wrapper prepRoot/cleanRoot adapted
	// across the opaque handle described above.
	PrepRoot         func(cwd, egenAbs string) any
	CleanRoot        func(preps any)
	CopyTempFCConfig func(cwd, isoDir string)
	// StubAttempt is wrapper tryStubServeAttempt. Nil skips the
	// stub-serve attempt exactly like FCC_STUB_SERVE=0. The
	// wrapper's own stub attempt passes Options with StubAttempt
	// nil for its inner MergeFromIso call, so the core merge
	// never re-enters the stub hook.
	StubAttempt func(ctx *generation.Context, cwd string, vals map[string]string, hasFlags map[string]bool, egenAbs, realExe, cacheRoot string, closure, changedGIDSet map[string]bool, g2p map[string]string, modified, changedGIDs, added []string, prevDir string, prevManifest map[string]any, detail map[string]any) (string, []byte, []byte, string, RegRemapIDs, bool)
	// StubShadow is wrapper runStubShadow (probe only; nil skips
	// it, which never changes a verdict or detail verdict keys).
	StubShadow func(ctx *generation.Context, cwd string, vals map[string]string, hasFlags map[string]bool, egenAbs, isoCompiledDir, realExe, cacheRoot string, closure, changedGIDSet map[string]bool, g2p map[string]string, modified, added []string, detail map[string]any)
	// StageStub is wrapper stageAndCompileStub. Nil falls back to
	// the full shard compile in the parallel path.
	StageStub func(cwd string, vals map[string]string, hasFlags map[string]bool, egenAbs, realExe, cacheRoot string, closure, changedGIDSet map[string]bool, g2p map[string]string, added []string, detail map[string]any) (string, string, []byte, []byte, float64, error)
}

// PreGateResult carries the validated merge inputs out of the
// wrapper-side pre-gates (mergeiso_pre.go in internal/wrapper) into
// the compile paths here. It mirrors the wrapper preGateResult
// fields consumed by TryEarlyServeAttempts/RunIsolatedCompile.
type PreGateResult struct {
	Modified      []string
	Added         []string
	CompileEgen   string
	PrevCompiled  string
	PrevManifest  map[string]any
	G2p           map[string]string
	ChangedGIDs   []string
	ChangedGIDSet map[string]bool
	Closure       map[string]bool
	CacheRoot     string
}

var errNoCompiler = errors.New("merge: no compiler runner configured")

func (o Options) runCompiler(cmd *exec.Cmd) error {
	if o.RunCompiler == nil {
		return errNoCompiler
	}
	return o.RunCompiler(cmd)
}

func (o Options) prepRoot(cwd, egenAbs string) any {
	if o.PrepRoot == nil {
		return nil
	}
	return o.PrepRoot(cwd, egenAbs)
}

func (o Options) cleanRoot(preps any) {
	if o.CleanRoot != nil {
		o.CleanRoot(preps)
	}
}

func (o Options) copyTempFCConfig(cwd, isoDir string) {
	if o.CopyTempFCConfig != nil {
		o.CopyTempFCConfig(cwd, isoDir)
	}
}
