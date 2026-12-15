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
