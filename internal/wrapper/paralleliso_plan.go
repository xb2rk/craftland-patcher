package wrapper

import (
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// paralleliso_plan: shard partitioning and the canonical manifest
// oracle for parallel isolated compiles. Split from paralleliso.go
// (mechanical move; bodies unchanged). Pure planning only: no
// compiler process is started here. Execution lives in
// paralleliso.go. Tests: paralleliso_test.go.

// isoShardPlan is one disjoint shard of the changed-graph set.
type isoShardPlan struct {
	ChangedGIDs   []string // sorted prev-manifest graph IDs in this shard
	ChangedGIDSet map[string]bool
	Modified      []string // sorted .fcg rel paths (slash form) in this shard
	Closure       map[string]bool
}

// buildIsoShardPlans partitions changedGIDs into dependency-connected
// components. Two changed graphs land in the same component when either
// transitively depends on the other through ScriptDepend Scripts edges
// (closureBFS reachability), possibly through unchanged graphs. Changed
// graphs in different components therefore have no dependency path
// between them in either direction; their closures may share unchanged
// dependencies, which are stubbed (or staged real, for full iso) in
// every shard exactly as in the sequential paths (design 4.2 barrier 2).
// Returns (nil, reason) when parallel partitioning is not applicable:
// added graphs present, fewer than two changed graphs, a single
// component, or a defensive independence/coverage violation.
func buildIsoShardPlans(prevManifest map[string]any, changedGIDs []string, g2p map[string]string, added []string) ([]isoShardPlan, string) {
	if len(added) > 0 {
		return nil, "added-present"
	}
	seen := map[string]bool{}
	uniq := make([]string, 0, len(changedGIDs))
	for _, gid := range changedGIDs {
		if gid == "" || seen[gid] {
			continue
		}
		seen[gid] = true
		uniq = append(uniq, gid)
	}
	sort.Strings(uniq)
	if len(uniq) < 2 {
		return nil, "too-few-changed-graphs"
	}
	changedSet := map[string]bool{}
	for _, gid := range uniq {
		changedSet[gid] = true
	}
	// Transitive reachability per changed graph over ScriptDepend edges.
	reach := map[string]map[string]bool{}
	for _, gid := range uniq {
		reach[gid] = closureBFS(prevManifest, []string{gid})
	}
	// Connected components over the changed-induced reachability graph
	// (undirected: an edge exists when either side reaches the other).
	visited := map[string]bool{}
	var components [][]string
	for _, start := range uniq {
		if visited[start] {
			continue
		}
		visited[start] = true
		comp := []string{start}
		queue := []string{start}
		for len(queue) > 0 {
			cur := queue[0]
			queue = queue[1:]
			for _, other := range uniq {
				if visited[other] {
					continue
				}
				if reach[cur][other] || reach[other][cur] {
					visited[other] = true
					comp = append(comp, other)
					queue = append(queue, other)
				}
			}
		}
		sort.Strings(comp)
		components = append(components, comp)
	}
	if len(components) < 2 {
		return nil, "single-dependency-component"
	}
	sort.Slice(components, func(i, j int) bool { return components[i][0] < components[j][0] })
	plans := make([]isoShardPlan, 0, len(components))
	covered := map[string]bool{}
	for _, comp := range components {
		set := map[string]bool{}
		modified := []string{}
		for _, gid := range comp {
			if covered[gid] {
				return nil, "shard-overlap:" + gid
			}
			covered[gid] = true
			set[gid] = true
			rel := strings.TrimPrefix(g2p[gid], "./")
			if rel == "" {
				// A changed graph with no path in the prev manifest
				// cannot be staged; fail closed to sequential.
				return nil, "missing-path:" + gid
			}
			modified = append(modified, rel)
		}
		sort.Strings(modified)
		closure := closureBFS(prevManifest, comp)
		// Defensive independence check: no changed graph from another
		// shard may appear in this shard's closure. By construction the
		// components guarantee this; the check keeps the invariant
		// enforced even if reachability above ever changes.
		for gid := range closure {
			if changedSet[gid] && !set[gid] {
				return nil, "dependency-across-shards:" + gid
			}
		}
		plans = append(plans, isoShardPlan{
			ChangedGIDs:   append([]string{}, comp...),
			ChangedGIDSet: set,
			Modified:      modified,
			Closure:       closure,
		})
	}
	if len(covered) != len(uniq) {
		return nil, "coverage-incomplete"
	}
	return plans, ""
}

// canonicalManifestString renders a manifest (or any JSON-shaped value)
// in a generation/order-insensitive canonical form: map keys sorted,
// lists sorted by their canonical element rendering (duplicates kept,
// so this is a multiset projection, stricter than the serve path's
// setsEqualAny), numbers normalised to integer form when integral.
// Raw bytes are never compared: compiler generations allocate IDs in
// map-iteration order, so equality must go through name-space /
// prev-space projections like this one.
func canonicalManifestString(v any) string {
	switch t := v.(type) {
	case map[string]any:
		keys := make([]string, 0, len(t))
		for k := range t {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		parts := make([]string, 0, len(keys))
		for _, k := range keys {
			parts = append(parts, strconv.Quote(k)+":"+canonicalManifestString(t[k]))
		}
		return "{" + strings.Join(parts, ",") + "}"
	case []any:
		parts := make([]string, 0, len(t))
		for _, x := range t {
			parts = append(parts, canonicalManifestString(x))
		}
		sort.Strings(parts)
		return "[" + strings.Join(parts, ",") + "]"
	case string:
		return strconv.Quote(t)
	case float64:
		if t == float64(int64(t)) {
			return strconv.FormatInt(int64(t), 10)
		}
		return strconv.FormatFloat(t, 'f', -1, 64)
	case json.Number:
		return t.String()
	case bool:
		if t {
			return "true"
		}
		return "false"
	case nil:
		return "null"
	default:
		return fmt.Sprintf("%v", t)
	}
}

// canonicalManifestEqual reports canonical equality of two manifests.
func canonicalManifestEqual(a, b map[string]any) bool {
	return canonicalManifestString(a) == canonicalManifestString(b)
}

// deepCopyManifestValue deep-copies a JSON-shaped value via a JSON round trip.
func deepCopyManifestValue(v any) (any, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	var out any
	if err := json.Unmarshal(b, &out); err != nil {
		return nil, err
	}
	return out, nil
}
