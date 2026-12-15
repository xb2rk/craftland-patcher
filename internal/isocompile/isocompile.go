// Package isocompile owns isolated compiler execution for
// merge-serve: staging a project subset/stub tree, preparing the
// project root (.fcc streams), running the genuine compiler in
// isolation, and the stub-slice/shadow orchestration around it.
//
// It was extracted from internal/wrapper (stage*.go, stubserve.go,
// runner prep helpers) and internal/merge (compile staging in
// mergeiso_compile.go / paralleliso_compile.go) in refactor P3.
// The merge engine (internal/merge) no longer executes compilers or
// stages trees itself; it consumes the Compiler interface below.
// Wrapper keeps only policy: discover, gates, serve/full-compile
// orchestration, snapshot store.
package isocompile

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"craftland/internal/compwire"
	"craftland/internal/generation"
	"craftland/internal/runtimecfg"
	"craftland/internal/store"
)

// Compiler is the narrow capability merge needs from the compile
// side. The wrapper supplies the production implementation
// (ExecCompiler below, wired in defaultMergeOptions); tests can
// substitute fakes.
type Compiler interface {
	// RunCompiler runs one compiler process (counts launches,
	// profiles editor children). Nil-safe implementations fail
	// closed.
	RunCompiler(cmd *exec.Cmd) error
	// PrepRoot/CleanRoot prepare and undo project-root .fcc streams.
	PrepRoot(cwd, egenAbs string) any
	CleanRoot(preps any)
	CopyTempFCConfig(cwd, isoDir string)
	// StageStub stages a stub-sliced isolated compile and runs it.
	// Implemented by StageStubCompile below.
	StageStub(cwd string, vals map[string]string, hasFlags map[string]bool, egenAbs, realExe, cacheRoot string, closure, changedGIDSet map[string]bool, g2p map[string]string, added []string, detail *generation.Detail) (string, string, []byte, []byte, float64, error)
}

// ExecCompiler is the production Compiler. RunCompiler is supplied
// by the wrapper (it owns launch counting/profiling); PrepRoot/
// CleanRoot/CopyTempFCConfig are implemented here over the moved
// root-prep bodies; StageStub delegates to StageStubCompile.
type ExecCompiler struct {
	Run func(cmd *exec.Cmd) error
}

func (c ExecCompiler) RunCompiler(cmd *exec.Cmd) error {
	if c.Run == nil {
		return fmt.Errorf("isocompile: no compiler runner configured")
	}
	return c.Run(cmd)
}

func (c ExecCompiler) PrepRoot(cwd, egenAbs string) any { return PrepRoot(cwd, egenAbs) }
func (c ExecCompiler) CleanRoot(preps any) {
	if p, ok := preps.([]RootPrep); ok {
		CleanRoot(p)
	}
}
func (c ExecCompiler) CopyTempFCConfig(cwd, isoDir string) { CopyTempFCConfig(cwd, isoDir) }
func (c ExecCompiler) StageStub(cwd string, vals map[string]string, hasFlags map[string]bool, egenAbs, realExe, cacheRoot string, closure, changedGIDSet map[string]bool, g2p map[string]string, added []string, detail *generation.Detail) (string, string, []byte, []byte, float64, error) {
	return StageStubCompile(c, cwd, vals, hasFlags, egenAbs, realExe, cacheRoot, closure, changedGIDSet, g2p, added, detail)
}

// StubAttemptFunc and StubShadowFunc are the signatures the merge
// engine's Options carries for the stub-slice attempt and the
// shadow probe. They are implemented in this package
// (TryStubServeAttempt / RunStubShadow) using a MergeFunc callback
// for the core merge, which keeps isocompile free of a merge import
// cycle (merge imports isocompile for Compiler/StageStubCompile;
// isocompile must not import merge for MergeFromIso).
type StubAttemptFunc func(ctx *generation.Context, cwd string, vals map[string]string, hasFlags map[string]bool, egenAbs, realExe, cacheRoot string, closure, changedGIDSet map[string]bool, g2p map[string]string, modified, changedGIDs, added []string, prevDir string, prevManifest map[string]any, detail *generation.Detail) (string, []byte, []byte, string, generation.RegRemapIDs, bool)

type StubShadowFunc func(ctx *generation.Context, cwd string, vals map[string]string, hasFlags map[string]bool, egenAbs, isoCompiledDir, realExe, cacheRoot string, closure, changedGIDSet map[string]bool, g2p map[string]string, modified, added []string, detail *generation.Detail)

// CanonFunc renders a graph in name space for the stub-shadow
// equivalence probe. The wrapper binds merge.CanonGraphStr; taking
// it as a parameter keeps isocompile free of a merge import.
type CanonFunc func(ctx *generation.Context, g *compwire.Msg, maps generation.GenMaps, propNames, eventNames map[uint64]string) string

// MergeFunc is the core-merge operation the stub attempt needs,
// injected by the wrapper (which knows both packages) to avoid an
// isocompile<->merge import cycle. The wrapper binds merge.Options
// (with StubAttempt cleared) into the closure.
type MergeFunc func(ctx *generation.Context, isoCompiled string, isoManifest map[string]any, prevDir string, egenAbs string, prevManifest map[string]any, g2p map[string]string, changedGIDSet map[string]bool, modified, added []string, cacheRoot string, isoOut, isoErr []byte, detail *generation.Detail) (string, []byte, []byte, string, *generation.Detail, generation.RegRemapIDs)

// StubServeEnabled reports whether the stub-isolated compile is the
// primary merge path (FCC_STUB_SERVE, default on).
func StubServeEnabled() bool { return runtimecfg.StubServeEnabled() }

// IsoRetryLimit bounds an isolated compile when stub-serve is on
// (the sequential retry after a stub failure must not hang).
const IsoRetryLimit = 5 * time.Second

// StageProjectTree copies closure graphs (real or stubbed per
// stubFor), added graphs, contract files, Libraries, fcconfig and
// the editorGen copy into a fresh staging dir, then prepares the
// root and runs the compiler. It is the shared staging protocol
// behind the full-isolated and parallel-shard compiles (previously
// hand-synced copies in internal/merge). Caller owns cleanup of the
// returned dir. stubFor, when non-nil, decides per rel path whether
// the staged file content is replaced (receives raw bytes, returns
// staged bytes). timeout>0 bounds the compiler process; timedOut
// reports whether the run died by that deadline.
func StageProjectTree(c Compiler, cwd string, vals map[string]string, hasFlags map[string]bool, egenAbs, realExe, cacheRoot, tmpPrefix string, closure map[string]bool, g2p map[string]string, added []string, stubFor func(rel string, data []byte) []byte, timeout time.Duration) (isoDir, compiled string, outBuf, errBuf []byte, sec float64, timedOut bool, err error) {
	isoDir, stageErr := os.MkdirTemp(cacheRoot, tmpPrefix)
	if stageErr != nil {
		return "", "", nil, nil, 0, false, stageErr
	}
	for gid := range closure {
		rel := g2p[gid]
		if rel == "" {
			continue
		}
		cleanRel := strings.TrimPrefix(rel, "./")
		src := filepath.Join(cwd, filepath.FromSlash(cleanRel))
		dst := filepath.Join(isoDir, filepath.FromSlash(cleanRel))
		_ = os.MkdirAll(filepath.Dir(dst), 0o755)
		data, err2 := os.ReadFile(src)
		if err2 != nil {
			continue
		}
		if stubFor != nil {
			data = stubFor(cleanRel, data)
		}
		_ = os.WriteFile(dst, data, 0o644)
	}
	for _, rel := range added {
		src := filepath.Join(cwd, filepath.FromSlash(rel))
		dst := filepath.Join(isoDir, filepath.FromSlash(rel))
		_ = os.MkdirAll(filepath.Dir(dst), 0o755)
		if data, err2 := os.ReadFile(src); err2 == nil {
			_ = os.WriteFile(dst, data, 0o644)
		}
	}
	_ = filepath.WalkDir(filepath.Join(cwd, generation.AssetsDirName), func(p string, e os.DirEntry, err error) error {
		if err != nil || e.IsDir() {
			return nil
		}
		low := strings.ToLower(e.Name())
		if strings.HasSuffix(low, ".fcc") || strings.HasSuffix(low, ".fcgt") {
			rel, _ := filepath.Rel(cwd, p)
			dst := filepath.Join(isoDir, rel)
			_ = os.MkdirAll(filepath.Dir(dst), 0o755)
			if data, err2 := os.ReadFile(p); err2 == nil {
				_ = os.WriteFile(dst, data, 0o644)
			}
		}
		return nil
	})
	// The compiler reads project-root inputs (Libraries, fcconfig.json)
	// in a full compile; mirror them into the isolated staging dir.
	_ = store.CopyTreeDir(filepath.Join(cwd, generation.LibrariesDirName), filepath.Join(isoDir, generation.LibrariesDirName))
	if data, err2 := os.ReadFile(filepath.Join(cwd, generation.FCConfigName)); err2 == nil {
		_ = os.WriteFile(filepath.Join(isoDir, generation.FCConfigName), data, 0o644)
	}
	c.CopyTempFCConfig(cwd, isoDir)
	isoEgen := filepath.Join(isoDir, "Temp", "UGCLanguage", generation.EditorGenDirName)
	_ = store.CopyTreeDir(egenAbs, isoEgen)
	created := c.PrepRoot(isoDir, isoEgen)
	defer c.CleanRoot(created)
	bnd := vals["-bnd"]
	if bnd == "" {
		bnd = generation.DefaultBoundary
	}
	isoArgs := []string{"-i", generation.AssetsDirName, "-o", generation.CompiledDirName, "-e", "Temp/UGCLanguage/" + generation.EditorGenDirName, "-s", "Temp/UGCLanguage/" + generation.EditorGenDirName + "/" + generation.EditorGenSymbolName, "-g", "-bnd", bnd}
	if hasFlags["-d"] {
		isoArgs = append(isoArgs, "-d")
	}
	compiled = filepath.Join(isoDir, generation.CompiledDirName)
	return runIsolated(c, realExe, isoArgs, isoDir, compiled, timeout)
}

// runIsolated executes the compiler in isoDir and returns its
// captured output and wall seconds. timeout>0 bounds the process
// via context; timedOut reports a deadline kill.
func runIsolated(c Compiler, realExe string, isoArgs []string, isoDir, compiled string, timeout time.Duration) (string, string, []byte, []byte, float64, bool, error) {
	ctx := context.Background()
	if timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, timeout)
		defer cancel()
	}
	cmd := exec.CommandContext(ctx, realExe, isoArgs...)
	cmd.Dir = isoDir
	var outBuf, errBuf bytes.Buffer
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf
	t0 := time.Now()
	runErr := c.RunCompiler(cmd)
	sec := time.Since(t0).Seconds()
	timedOut := timeout > 0 && runErr != nil && ctx.Err() == context.DeadlineExceeded
	if runErr != nil {
		return compiled, isoDir, outBuf.Bytes(), errBuf.Bytes(), sec, timedOut, runErr
	}
	return compiled, isoDir, outBuf.Bytes(), errBuf.Bytes(), sec, false, nil
}
