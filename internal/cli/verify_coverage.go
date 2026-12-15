package cli

import (
	"fmt"
	"os"
	"sort"
	"strings"
)

// coverageFloors are per-package statement-coverage floors (percent)
// for the pure/internal packages whose tests run in-process. They
// are ratchets: set just below measured coverage; raise when tests
// improve, never lower to make a red gate pass silently.
//
// Baseline measured 2026-12-15 (refactor P0, base 45c7e09,
// `go test ./... -coverprofile`, no FC_TEST_* env): wrapper 71.8,
// merge 40.6, compwire 72.0, store 50.0. Floors below sit ~2-3 points
// under those numbers. internal/generation has no floor yet: it has
// no in-package tests (its coverage arrives when the wrapper-side
// characterization tests move into the package, refactor P2), and
// the coverprofile only instruments each package's own test binary,
// so a floor now would read a permanent 0%. internal/cli (18.9% at
// baseline) likewise stays unfloored until the verify split.
var coverageFloors = map[string]float64{
	"internal/asar":     75,
	"internal/specs":    73,
	"internal/gen":      74,
	"internal/loader":   75,
	"internal/accept":   67,
	"internal/audit":    40,
	"internal/release":  70,
	"internal/ops":      52,
	"internal/fixture":  74,
	"internal/publish":  68,
	"internal/install":  73,
	"internal/analyze":  57,
	"internal/scunion":  84,
	"internal/wrapper":  69,
	"internal/merge":    38,
	"internal/compwire": 70,
	"internal/store":    47,
}

// checkCoverageFloors parses the coverprofile from the go test step
// and enforces per-package statement coverage floors.
func (r *verifyRunner) checkCoverageFloors() error {
	if r.coverProfile == "" {
		return fmt.Errorf("no coverprofile captured")
	}
	data, err := os.ReadFile(r.coverProfile)
	if err != nil {
		return err
	}
	type agg struct{ total, covered int }
	pkgs := map[string]*agg{}
	for _, line := range strings.Split(string(data), "\n") {
		// craftland/internal/asar/asar.go:10.1,20.2 3 1
		parts := strings.Fields(line)
		if len(parts) != 3 {
			continue
		}
		file := parts[0]
		colon := strings.Index(file, ":")
		if colon < 0 {
			continue
		}
		full := file[:colon]
		segs := strings.Split(full, "/")
		if len(segs) < 3 || segs[0] != "craftland" {
			continue
		}
		pkg := strings.Join(segs[:3], "/") // craftland/internal/<pkg>
		key := strings.TrimPrefix(pkg, "craftland/")
		var stmts, count int
		if _, err := fmt.Sscanf(parts[1], "%d", &stmts); err != nil {
			continue
		}
		if _, err := fmt.Sscanf(parts[2], "%d", &count); err != nil {
			continue
		}
		a := pkgs[key]
		if a == nil {
			a = &agg{}
			pkgs[key] = a
		}
		a.total += stmts
		if count > 0 {
			a.covered += stmts
		}
	}
	var failed []string
	keys := make([]string, 0, len(coverageFloors))
	for k := range coverageFloors {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, key := range keys {
		floor := coverageFloors[key]
		a := pkgs[key]
		if a == nil || a.total == 0 {
			failed = append(failed, fmt.Sprintf("%s: no coverage data", key))
			continue
		}
		pct := 100.0 * float64(a.covered) / float64(a.total)
		fmt.Printf("cov %s: %.1f%% (floor %.0f%%)\n", key, pct, floor)
		if pct < floor {
			failed = append(failed, fmt.Sprintf("%s %.1f%% < floor %.0f%%", key, pct, floor))
		}
	}
	if len(failed) > 0 {
		return fmt.Errorf("%s", strings.Join(failed, "; "))
	}
	return nil
}
