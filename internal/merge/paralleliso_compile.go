package merge

import (
	"fmt"
	"path/filepath"
	"sync"

	"craftland/internal/isocompile"
)

// stageAndCompileFullShard stages one shard's full isolated compile
// via the shared isocompile staging protocol (closure staged real
// plus contracts, Libraries, fcconfig.json and its own editorGen
// copy). Caller owns isoDir cleanup.
func stageAndCompileFullShard(opts Options, cwd string, vals map[string]string, hasFlags map[string]bool, egenAbs, realExe, cacheRoot string, closure map[string]bool, g2p map[string]string) (string, string, []byte, []byte, float64, error) {
	_, compiled, outBuf, errBuf, sec, _, runErr := isocompile.StageProjectTree(opts.Compiler, cwd, vals, hasFlags, egenAbs, realExe, cacheRoot, ".i-", closure, g2p, nil, nil, 0)
	isoDir := filepath.Dir(compiled)
	if compiled == "" {
		isoDir = ""
	}
	return compiled, isoDir, outBuf, errBuf, sec, runErr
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
	if workers < 1 {
		workers = 1 // never deadlock on an unbuffered jobs channel
	}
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
					if useStub && opts.Compiler != nil {
						compiled, dir, out, errB, sec, runErr := opts.stageStub(cwd, vals, hasFlags, egenAbs, realExe, cacheRoot, plan.Closure, plan.ChangedGIDSet, g2p, nil, nil)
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
