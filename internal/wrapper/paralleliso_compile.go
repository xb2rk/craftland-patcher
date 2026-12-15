package wrapper

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

var parallelIsoDirSeq uint64

// stageAndCompileFullShard stages one shard's full isolated compile:
// the shard closure staged real (no stubbing) plus contracts,
// Libraries, fcconfig.json and its own editorGen copy, mirroring the
// sequential full-iso staging in tryMergeServe. Caller owns isoDir cleanup.
func stageAndCompileFullShard(cwd string, vals map[string]string, hasFlags map[string]bool, egenAbs, realExe, cacheRoot string, closure map[string]bool, g2p map[string]string) (string, string, []byte, []byte, float64, error) {
	ts := time.Now().UnixNano()
	seq := atomic.AddUint64(&parallelIsoDirSeq, 1)
	isoDir := filepath.Join(cacheRoot, fmt.Sprintf("shadow-iso-%d-%d-%d", os.Getppid(), ts, seq))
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
	_ = filepath.WalkDir(filepath.Join(cwd, assetsDirName), func(p string, e os.DirEntry, err error) error {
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
	_ = copyTreeDir(filepath.Join(cwd, librariesDirName), filepath.Join(isoDir, librariesDirName))
	if data, err2 := os.ReadFile(filepath.Join(cwd, fcConfigName)); err2 == nil {
		_ = os.WriteFile(filepath.Join(isoDir, fcConfigName), data, 0o644)
	}
	copyTempFCConfig(cwd, isoDir)
	isoEgen := filepath.Join(isoDir, "Temp", "UGCLanguage", editorGenDirName)
	_ = copyTreeDir(egenAbs, isoEgen)
	created := prepRoot(isoDir, isoEgen)
	defer cleanRoot(created)
	bnd := vals["-bnd"]
	if bnd == "" {
		bnd = defaultBoundary
	}
	isoArgs := []string{"-i", assetsDirName, "-o", compiledDirName, "-e", "Temp/UGCLanguage/" + editorGenDirName, "-s", "Temp/UGCLanguage/" + editorGenDirName + "/" + editorGenSymbolName, "-g", "-bnd", bnd}
	if hasFlags["-d"] {
		isoArgs = append(isoArgs, "-d")
	}
	cmd := exec.Command(realExe, isoArgs...)
	cmd.Dir = isoDir
	var outBuf, errBuf bytes.Buffer
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf
	t0 := time.Now()
	runErr := runCompiler(cmd)
	sec := time.Since(t0).Seconds()
	compiled := filepath.Join(isoDir, compiledDirName)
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
// most parallelIsoWorkers() compiler processes in flight. Results are
// indexed by shard position (deterministic order regardless of finish
// order). Each shard stages in its own temp dir with its own editorGen
// copy inside stageAndCompileStub/stageAndCompileFullShard.
func compileShardsConcurrently(cwd string, vals map[string]string, hasFlags map[string]bool, egenAbs, realExe, cacheRoot string, plans []isoShardPlan, g2p map[string]string, useStub bool) []shardCompileResult {
	results := make([]shardCompileResult, len(plans))
	workers := parallelIsoWorkers()
	if workers > len(plans) {
		workers = len(plans)
	}
	if workers < 1 {
		workers = 1
	}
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
					if useStub {
						compiled, dir, out, errB, sec, runErr := stageAndCompileStub(cwd, vals, hasFlags, egenAbs, realExe, cacheRoot, plan.Closure, plan.ChangedGIDSet, g2p, nil, nil)
						results[idx] = shardCompileResult{compiledDir: compiled, stageDir: dir, out: out, errB: errB, sec: sec, runErr: runErr}
					} else {
						compiled, dir, out, errB, sec, runErr := stageAndCompileFullShard(cwd, vals, hasFlags, egenAbs, realExe, cacheRoot, plan.Closure, g2p)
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
