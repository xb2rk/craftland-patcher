package merge

import (
	"errors"
	"os/exec"

	"craftland/internal/generation"
	"craftland/internal/isocompile"
)

// Options carries the capabilities the merge engine needs from the
// compile side. Since refactor P3 the compile/staging machinery
// lives in internal/isocompile behind the narrow Compiler
// interface; Options holds that interface value plus the stub
// attempt/shadow hooks (also isocompile-owned, injected by the
// wrapper because the stub attempt needs MergeFromIso, which would
// cycle). The zero value is valid for the core merge
// (MergeFromIso); compile paths fail closed on a nil Compiler and
// skip stub paths when the stub hooks are nil.
type Options struct {
	// ParallelEnabled/Workers mirror wrapper parallelSettings()
	// (ldflags defaults + env), resolved by the wrapper when it
	// builds Options. Workers is only read when ParallelEnabled.
	ParallelEnabled bool
	Workers         int
	// Compiler runs isolated compiles (production:
	// isocompile.ExecCompiler). Nil fails closed on compile paths.
	Compiler isocompile.Compiler
	// StubAttempt is isocompile.TryStubServeAttempt bound by the
	// wrapper (it needs MergeFromIso as MergeFunc). Nil skips the
	// stub-serve attempt exactly like FCC_STUB_SERVE=0.
	StubAttempt isocompile.StubAttemptFunc
	// StubShadow is isocompile.RunStubShadow bound by the wrapper
	// (probe only; nil skips it, never changing a verdict).
	StubShadow isocompile.StubShadowFunc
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
	if o.Compiler == nil {
		return errNoCompiler
	}
	return o.Compiler.RunCompiler(cmd)
}

func (o Options) prepRoot(cwd, egenAbs string) any {
	if o.Compiler == nil {
		return nil
	}
	return o.Compiler.PrepRoot(cwd, egenAbs)
}

func (o Options) cleanRoot(preps any) {
	if o.Compiler != nil {
		o.Compiler.CleanRoot(preps)
	}
}

func (o Options) copyTempFCConfig(cwd, isoDir string) {
	if o.Compiler != nil {
		o.Compiler.CopyTempFCConfig(cwd, isoDir)
	}
}

// stageStub delegates to the Compiler's stub staging (nil Compiler
// or nil StageStub implementation falls back to the full shard
// compile at the call site).
func (o Options) stageStub(cwd string, vals map[string]string, hasFlags map[string]bool, egenAbs, realExe, cacheRoot string, closure, changedGIDSet map[string]bool, g2p map[string]string, added []string, detail *generation.Detail) (string, string, []byte, []byte, float64, error) {
	return o.Compiler.StageStub(cwd, vals, hasFlags, egenAbs, realExe, cacheRoot, closure, changedGIDSet, g2p, added, detail)
}
