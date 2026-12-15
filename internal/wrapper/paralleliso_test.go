package wrapper

import (
	"runtime"
	"sort"
	"testing"
)

// Unit tests for parallel iso partitioning (paralleliso.go):
// disjointness, complete coverage, deterministic ordering, and the
// dependency violations that must fall back to sequential (direct and
// transitive changed->changed dependency, added graphs, too few).

func parallelTestManifest(deps map[string][]string, paths map[string]string) map[string]any {
	sd := map[string]any{}
	for gid, ds := range deps {
		arr := make([]any, 0, len(ds))
		for _, d := range ds {
			arr = append(arr, d)
		}
		sd[gid] = map[string]any{"Scripts": arr}
	}
	g2p := map[string]any{}
	for gid, p := range paths {
		g2p[gid] = p
	}
	return map[string]any{"GraphID2Path": g2p, "ScriptDepend": sd}
}

func parallelTestG2P(paths map[string]string) map[string]string {
	out := map[string]string{}
	for gid, p := range paths {
		out[gid] = p
	}
	return out
}

func shardGIDSets(plans []isoShardPlan) [][]string {
	out := make([][]string, 0, len(plans))
	for _, pl := range plans {
		out = append(out, append([]string{}, pl.ChangedGIDs...))
	}
	return out
}

func TestParallelPartitionDisjointCoverage(t *testing.T) {
	paths := map[string]string{
		"A": "./Assets/Scripts/A.fcg", "B": "./Assets/Scripts/B.fcg",
		"C": "./Assets/Scripts/C.fcg", "D": "./Assets/Scripts/D.fcg",
		"U": "./Assets/Scripts/U.fcg",
	}
	// A,B independent; C and D both depend on the same *unchanged* U
	// (allowed: stubbed/real-staged in every shard, design 4.2).
	deps := map[string][]string{
		"A": {}, "B": {}, "C": {"U"}, "D": {"U"}, "U": {},
	}
	manifest := parallelTestManifest(deps, paths)
	changed := []string{"D", "A", "C", "B"} // unsorted input must not matter
	plans, reason := buildIsoShardPlans(manifest, changed, parallelTestG2P(paths), nil)
	if reason != "" {
		t.Fatalf("reason = %q, want empty (plans=%v)", reason, shardGIDSets(plans))
	}
	if len(plans) < 2 {
		t.Fatalf("shards = %d, want >=2 (%v)", len(plans), shardGIDSets(plans))
	}
	// Coverage complete + pairwise disjoint.
	seen := map[string]bool{}
	for _, pl := range plans {
		for _, gid := range pl.ChangedGIDs {
			if seen[gid] {
				t.Fatalf("gid %s in two shards: %v", gid, shardGIDSets(plans))
			}
			seen[gid] = true
		}
		// Shard Modified rels must match its GIDs by path.
		if len(pl.Modified) != len(pl.ChangedGIDs) {
			t.Fatalf("shard %v Modified = %v, want %d rels", pl.ChangedGIDs, pl.Modified, len(pl.ChangedGIDs))
		}
	}
	for _, gid := range []string{"A", "B", "C", "D"} {
		if !seen[gid] {
			t.Fatalf("changed gid %s missing from shards %v", gid, shardGIDSets(plans))
		}
	}
	// Each shard closure must not contain a changed gid of another shard.
	changedSet := map[string]bool{"A": true, "B": true, "C": true, "D": true}
	for _, pl := range plans {
		for gid := range pl.Closure {
			if changedSet[gid] && !pl.ChangedGIDSet[gid] {
				t.Fatalf("shard %v closure contains foreign changed gid %s", pl.ChangedGIDs, gid)
			}
		}
	}
	// Deterministic: same input in reverse order yields same plans.
	plans2, reason2 := buildIsoShardPlans(manifest, []string{"B", "C", "A", "D"}, parallelTestG2P(paths), nil)
	if reason2 != "" || len(plans2) != len(plans) {
		t.Fatalf("reorder plans mismatch: %q %v vs %v", reason2, shardGIDSets(plans2), shardGIDSets(plans))
	}
	for i := range plans {
		if stringsJoin(plans[i].ChangedGIDs) != stringsJoin(plans2[i].ChangedGIDs) {
			t.Fatalf("shard %d order differs: %v vs %v", i, plans[i].ChangedGIDs, plans2[i].ChangedGIDs)
		}
	}
}

func stringsJoin(s []string) string {
	out := ""
	for i, x := range s {
		if i > 0 {
			out += ","
		}
		out += x
	}
	return out
}

func TestParallelPartitionDependencyViolationsFallBack(t *testing.T) {
	paths := map[string]string{
		"A": "./Assets/Scripts/A.fcg", "B": "./Assets/Scripts/B.fcg",
		"C": "./Assets/Scripts/C.fcg", "U": "./Assets/Scripts/U.fcg",
	}
	g2p := parallelTestG2P(paths)
	cases := []struct {
		name    string
		deps    map[string][]string
		changed []string
		added   []string
		want    string // substring of fallback reason
	}{
		{
			name:    "direct changed depends on changed",
			deps:    map[string][]string{"A": {"B"}, "B": {}, "C": {}},
			changed: []string{"A", "B"},
			want:    "single-dependency-component",
		},
		{
			name:    "reverse direct dependency",
			deps:    map[string][]string{"A": {}, "B": {"A"}, "C": {}},
			changed: []string{"A", "B"},
			want:    "single-dependency-component",
		},
		{
			name:    "transitive through unchanged graph",
			deps:    map[string][]string{"A": {"U"}, "U": {"B"}, "B": {}, "C": {}},
			changed: []string{"A", "B"},
			want:    "single-dependency-component",
		},
		{
			name:    "all changed in one component with a bystander",
			deps:    map[string][]string{"A": {"B"}, "B": {"C"}, "C": {}},
			changed: []string{"A", "B", "C"},
			want:    "single-dependency-component",
		},
		{
			name:    "too few changed",
			deps:    map[string][]string{"A": {}, "B": {}},
			changed: []string{"A"},
			want:    "too-few-changed-graphs",
		},
		{
			name:    "added graphs present",
			deps:    map[string][]string{"A": {}, "B": {}},
			changed: []string{"A", "B"},
			added:   []string{"Assets/Scripts/New.fcg"},
			want:    "added-present",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			manifest := parallelTestManifest(tc.deps, paths)
			plans, reason := buildIsoShardPlans(manifest, tc.changed, g2p, tc.added)
			if plans != nil {
				t.Fatalf("plans = %v, want nil (fallback)", shardGIDSets(plans))
			}
			if reason == "" || !containsSubstr(reason, tc.want) {
				t.Fatalf("reason = %q, want substring %q", reason, tc.want)
			}
		})
	}
}

func containsSubstr(s, sub string) bool {
	return len(s) >= len(sub) && (func() bool {
		for i := 0; i+len(sub) <= len(s); i++ {
			if s[i:i+len(sub)] == sub {
				return true
			}
		}
		return false
	})()
}

func TestParallelPartitionGroupsLinkedChangedTogether(t *testing.T) {
	// A<->B linked (both changed, A depends on B), C independent:
	// exactly two shards {A,B} and {C} -- linked changed graphs are
	// never split across shards.
	paths := map[string]string{
		"A": "./Assets/Scripts/A.fcg", "B": "./Assets/Scripts/B.fcg", "C": "./Assets/Scripts/C.fcg",
	}
	deps := map[string][]string{"A": {"B"}, "B": {}, "C": {}}
	manifest := parallelTestManifest(deps, paths)
	plans, reason := buildIsoShardPlans(manifest, []string{"A", "B", "C"}, parallelTestG2P(paths), nil)
	if reason != "" {
		t.Fatalf("reason = %q", reason)
	}
	sets := shardGIDSets(plans)
	if len(sets) != 2 {
		t.Fatalf("shards = %v, want [{A B} {C}]", sets)
	}
	ss := []string{stringsJoin(sets[0]), stringsJoin(sets[1])}
	sort.Strings(ss)
	if ss[0] != "A,B" || ss[1] != "C" {
		t.Fatalf("shards = %v, want A,B and C", sets)
	}
}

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

func TestCanonicalManifestEquality(t *testing.T) {
	a := map[string]any{
		"ScriptDepend": map[string]any{
			"G1": map[string]any{"Scripts": []any{"S2", "S1"}, "ComponentItems": []any{float64(3), float64(1)}},
		},
		"GraphID2Path": map[string]any{"G1": "./Assets/Scripts/A.fcg"},
	}
	// Same content, different map/list order -> canonically equal.
	b := map[string]any{
		"GraphID2Path": map[string]any{"G1": "./Assets/Scripts/A.fcg"},
		"ScriptDepend": map[string]any{
			"G1": map[string]any{"ComponentItems": []any{float64(1), float64(3)}, "Scripts": []any{"S1", "S2"}},
		},
	}
	if canonicalManifestString(a) != canonicalManifestString(b) {
		t.Fatalf("canonically equal manifests differ:\n%s\nvs\n%s", canonicalManifestString(a), canonicalManifestString(b))
	}
	// Different ID multiset -> not equal.
	c := map[string]any{
		"ScriptDepend": map[string]any{
			"G1": map[string]any{"Scripts": []any{"S1", "S2"}, "ComponentItems": []any{float64(1), float64(4)}},
		},
		"GraphID2Path": map[string]any{"G1": "./Assets/Scripts/A.fcg"},
	}
	if canonicalManifestString(a) == canonicalManifestString(c) {
		t.Fatal("manifests with different ComponentItems must differ canonically")
	}
	// Duplicate-aware: [1,1,2] vs [1,2] differ (multiset projection).
	d := map[string]any{"X": []any{float64(1), float64(1), float64(2)}}
	e := map[string]any{"X": []any{float64(1), float64(2)}}
	if canonicalManifestString(d) == canonicalManifestString(e) {
		t.Fatal("duplicate counts must be preserved in canonical projection")
	}
}

func TestParallelPartitionMissingPathFallsBack(t *testing.T) {
	paths := map[string]string{"A": "./Assets/Scripts/A.fcg"}
	deps := map[string][]string{"A": {}, "B": {}}
	manifest := parallelTestManifest(deps, paths)
	plans, reason := buildIsoShardPlans(manifest, []string{"A", "B"}, parallelTestG2P(paths), nil)
	if plans != nil || reason != "missing-path:B" {
		t.Fatalf("plans=%v reason=%q, want nil + missing-path:B", shardGIDSets(plans), reason)
	}
}
