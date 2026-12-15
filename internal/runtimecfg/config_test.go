package runtimecfg

import (
	"os"
	"runtime"
	"testing"
)

func TestOptions(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("APPDATA", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("HOME", dir)
	path, err := Path()
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{ParallelEnv, WorkersEnv} {
		t.Setenv(key, "")
		os.Unsetenv(key)
	}
	b, n := true, 2
	if err := Save(path, Options{Parallel: &b, Workers: &n}); err != nil {
		t.Fatal(err)
	}
	if on, w := Effective(false, 4); on != (runtime.NumCPU() > 1) || w != min(2, runtime.NumCPU()) {
		t.Fatal(on, w)
	}
	t.Setenv(ParallelEnv, "0")
	t.Setenv(WorkersEnv, "3")
	if on, w := Effective(true, 4); on || w != min(3, runtime.NumCPU()) {
		t.Fatal(on, w)
	}
	if on, w := (Options{Parallel: &b, Workers: &n}).Resolve(false, 4); on != (runtime.NumCPU() > 1) || w != min(2, runtime.NumCPU()) {
		t.Fatal("explicit flags", on, w)
	}
	n = 5
	if Save(path, Options{Workers: &n}) == nil {
		t.Fatal("bad limit")
	}
	if err := os.WriteFile(path, []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	if on, _ := Effective(true, 4); on {
		t.Fatal("malformed config")
	}
}

func TestFeatureGates(t *testing.T) {
	for _, key := range []string{EnvM2Append, EnvFullIncremental, EnvStubServe, EnvAdaptive, EnvHashWorkers} {
		t.Setenv(key, "")
		os.Unsetenv(key)
	}
	if M2AppendEnabled() || FullIncrementalEnabled() || AppendServingEnabled() {
		t.Fatal("append gates must default off")
	}
	if !StubServeEnabled() || !AdaptiveEnabled() {
		t.Fatal("stub-serve and adaptive must default on")
	}
	if HashWorkers() != DefaultHashWorkers() {
		t.Fatal("hash workers must default to min(8, NumCPU)")
	}

	t.Setenv(EnvM2Append, "1")
	if !M2AppendEnabled() || !AppendServingEnabled() {
		t.Fatal("FCC_V2_M2_APPEND=1 must enable M2 and append serving")
	}
	t.Setenv(EnvFullIncremental, "1")
	if !FullIncrementalEnabled() {
		t.Fatal("FCC_V2_FULL_INCREMENTAL=1 must enable full incremental")
	}
	t.Setenv(EnvStubServe, "0")
	t.Setenv(EnvAdaptive, "0")
	if StubServeEnabled() || AdaptiveEnabled() {
		t.Fatal("=0 must disable stub-serve and adaptive")
	}
	t.Setenv(EnvHashWorkers, "3")
	if HashWorkers() != 3 {
		t.Fatalf("FCC_HASH_WORKERS=3: got %d", HashWorkers())
	}
	t.Setenv(EnvHashWorkers, "999")
	if HashWorkers() != 64 {
		t.Fatalf("FCC_HASH_WORKERS must clamp to 64, got %d", HashWorkers())
	}
	t.Setenv(EnvHashWorkers, "bogus")
	if HashWorkers() != DefaultHashWorkers() {
		t.Fatal("invalid FCC_HASH_WORKERS must fall back to default")
	}
	t.Setenv(EnvHashWorkers, "0")
	if HashWorkers() != DefaultHashWorkers() {
		t.Fatal("FCC_HASH_WORKERS=0 must fall back to default")
	}
}
