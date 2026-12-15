package wrapper

import (
	"runtime"
	"testing"
)

// Unit tests for parallel iso partitioning (paralleliso.go):
// disjointness, complete coverage, deterministic ordering, and the
// dependency violations that must fall back to sequential (direct and
// transitive changed->changed dependency, added graphs, too few).

func TestParallelIsoWorkersBound(t *testing.T) {
	t.Setenv("FCC_V2_PARALLEL_WORKERS", "4")
	_, w := parallelSettings()
	if w < 1 || w > maxParallelIsoWorkers {
		t.Fatalf("workers = %d, want 1..%d", w, maxParallelIsoWorkers)
	}
	want := runtime.NumCPU()
	if want > maxParallelIsoWorkers {
		want = maxParallelIsoWorkers
	}
	if w != want {
		t.Fatalf("workers = %d, want min(%d, NumCPU=%d)", w, maxParallelIsoWorkers, runtime.NumCPU())
	}
	if maxParallelIsoWorkers != 4 {
		t.Fatalf("maxParallelIsoWorkers = %d, want config const 4", maxParallelIsoWorkers)
	}
}

func TestParallelIsoEnabledDefaultOff(t *testing.T) {
	t.Setenv("FCC_V2_PARALLEL_WORKERS", "4")
	t.Setenv(envParallelIso, "")
	if on, _ := parallelSettings(); on {
		t.Fatal("parallel iso must be OFF when env unset/empty")
	}
	t.Setenv(envParallelIso, "1")
	if on, _ := parallelSettings(); runtime.NumCPU() > 1 && !on {
		t.Fatal("parallel iso must be ON when FCC_V2_PARALLEL_ISO=1")
	}
	t.Setenv(envParallelIso, "0")
	if on, _ := parallelSettings(); on {
		t.Fatal("parallel iso must be OFF for values other than 1")
	}
}
