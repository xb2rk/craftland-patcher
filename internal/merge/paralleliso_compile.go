package merge

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"craftland/internal/generation"
	"craftland/internal/store"
)

// stageAndCompileFullShard stages one shard's full isolated compile:
// the shard closure staged real (no stubbing) plus contracts,
// Libraries, fcconfig.json and its own editorGen copy, mirroring the
// sequential full-iso staging in tryMergeServe. Caller owns isoDir cleanup.
func stageAndCompileFullShard(opts Options, cwd string, vals map[string]string, hasFlags map[string]bool, egenAbs, realExe, cacheRoot string, closure map[string]bool, g2p map[string]string) (string, string, []byte, []byte, float64, error) {
	isoDir, stageErr := os.MkdirTemp(cacheRoot, ".i-")
	if stageErr != nil {
		return "", "", nil, nil, 0, stageErr
	}
	for gid := range closure {
		rel := g2p[gid]
		if rel == "" {
			continue
		}
		src := filepath.Join(cwd, filepath.FromSlash(strings.TrimPrefix(rel, "./")))
		dst := filepath.Join(isoDir, filepath.FromSlash(strings.TrimPrefix(rel, "./")))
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
	_ = store.CopyTreeDir(filepath.Join(cwd, generation.LibrariesDirName), filepath.Join(isoDir, generation.LibrariesDirName))
	if data, err2 := os.ReadFile(filepath.Join(cwd, generation.FCConfigName)); err2 == nil {
		_ = os.WriteFile(filepath.Join(isoDir, generation.FCConfigName), data, 0o644)
	}
	opts.copyTempFCConfig(cwd, isoDir)
	isoEgen := filepath.Join(isoDir, "Temp", "UGCLanguage", generation.EditorGenDirName)
	_ = store.CopyTreeDir(egenAbs, isoEgen)
	created := opts.prepRoot(isoDir, isoEgen)
	defer opts.cleanRoot(created)
	bnd := vals["-bnd"]
	if bnd == "" {
		bnd = generation.DefaultBoundary
	}
	isoArgs := []string{"-i", generation.AssetsDirName, "-o", generation.CompiledDirName, "-e", "Temp/UGCLanguage/" + generation.EditorGenDirName, "-s", "Temp/UGCLanguage/" + generation.EditorGenDirName + "/" + generation.EditorGenSymbolName, "-g", "-bnd", bnd}
	if hasFlags["-d"] {
		isoArgs = append(isoArgs, "-d")
	}
	cmd := exec.Command(realExe, isoArgs...)
	cmd.Dir = isoDir
	var outBuf, errBuf bytes.Buffer
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf
	t0 := time.Now()
	runErr := opts.runCompiler(cmd)
	sec := time.Since(t0).Seconds()
	compiled := filepath.Join(isoDir, generation.CompiledDirName)
	if runErr != nil {
		return compiled, isoDir, outBuf.Bytes(), errBuf.Bytes(), sec, runErr
	}
	return compiled, isoDir, outBuf.Bytes(), errBuf.Bytes(), sec, nil
}

type shardCompileResult struct {
	compiledDir string
	stageDir    string
	out, errB   []byte
	sec         float64
	runErr      error
}

// compileShardsConcurrently runs one isolated compile per shard with at
// most workers compiler processes in flight. Results are
// indexed by shard position (deterministic order regardless of finish
// order). Each shard stages in its own temp dir with its own editorGen
// copy inside stageAndCompileStub/stageAndCompileFullShard.
func compileShardsConcurrently(opts Options, workers int, cwd string, vals map[string]string, hasFlags map[string]bool, egenAbs, realExe, cacheRoot string, plans []isoShardPlan, g2p map[string]string, useStub bool) []shardCompileResult {
	results := make([]shardCompileResult, len(plans))
	jobs := make(chan int)
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for idx := range jobs {
				func() {
					defer func() {
						if r := recover(); r != nil {
							results[idx].runErr = fmt.Errorf("panic %v", r)
						}
					}()
					plan := plans[idx]
					if useStub && opts.StageStub != nil {
						compiled, dir, out, errB, sec, runErr := opts.StageStub(cwd, vals, hasFlags, egenAbs, realExe, cacheRoot, plan.Closure, plan.ChangedGIDSet, g2p, nil, nil)
						results[idx] = shardCompileResult{compiledDir: compiled, stageDir: dir, out: out, errB: errB, sec: sec, runErr: runErr}
					} else {
						compiled, dir, out, errB, sec, runErr := stageAndCompileFullShard(opts, cwd, vals, hasFlags, egenAbs, realExe, cacheRoot, plan.Closure, g2p)
						results[idx] = shardCompileResult{compiledDir: compiled, stageDir: dir, out: out, errB: errB, sec: sec, runErr: runErr}
					}
				}()
			}
		}()
	}
	for i := range plans {
		jobs <- i
	}
	close(jobs)
	wg.Wait()
	return results
}
