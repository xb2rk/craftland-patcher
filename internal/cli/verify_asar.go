package cli

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"craftland/internal/accept"
	"craftland/internal/loader"
	"craftland/internal/release"
)

func (r *verifyRunner) verifyAsar(verifyName string) {
	root := r.root
	stock, err := release.FindStockAsar(true)
	if err != nil {
		fmt.Printf("SKIP asar builds: %v\n", err)
		r.skipped = append(r.skipped, "asar builds ("+firstLine(err.Error())+")")
		return
	}
	if stock == "" {
		fmt.Println("SKIP asar builds: no stock app.asar found (set CRAFTLAND_STOCK_ASAR or CRAFTLAND_STUDIO_DIR)")
		r.skipped = append(r.skipped, "asar builds (no stock app.asar found)")
		return
	}
	loaderDir := filepath.Join(root, "asar-loader")
	loaderOut := filepath.Join(r.work, "loader", "app.loader-dedupe.asar")
	specPath := filepath.Join(loaderDir, "specs", "loader.spec.json")
	if r.step("build loader candidate", func() error {
		return loader.BuildCandidate(loader.BuildOptions{
			OutputDir: filepath.Join(r.work, "loader"),
			LoaderDir: loaderDir, BasePath: stock, SpecPath: specPath,
			OutPath: loaderOut, StudioDir: release.StudioDir(), Out: os.Stdout,
		})
	}) {
		r.step("verify loader candidate", func() error {
			return loader.VerifyCandidate(loader.VerifyOptions{
				OutputDir: filepath.Join(r.work, "loader"),
				LoaderDir: loaderDir, StockPath: stock, CandidatePath: loaderOut,
				SpecPath: specPath, ReportPath: filepath.Join(r.work, "loader", "verify-report.json"), Out: os.Stdout,
			})
		})
	}
	r.step("loader anchors", func() error {
		return loader.VerifyAnchors(loader.AnchorsOptions{StockPath: stock, SpecPath: specPath, Out: os.Stdout})
	})

	staging, stageErr := stageCombinedSpecs(root, r.work)
	versionBytes, _ := os.ReadFile(filepath.Join(root, "VERSION"))
	version := strings.TrimSpace(string(versionBytes))
	adir := filepath.Join(root, "asar-patches")
	candidate := filepath.Join(r.work, verifyName)
	var expected string
	if man, err := release.LoadManifest(filepath.Join(root, "releases", "v"+version+".json")); err != nil {
		r.step("release manifest", func() error { return err })
	} else {
		r.step("release build features", func() error {
			if man.Version != version || man.Artifacts["app_asar_candidate"].SHA256 == "" {
				return fmt.Errorf("missing or mismatched release ASAR pin")
			}
			want, err := selectedSpecIDs(staging)
			if err != nil {
				return err
			}
			if !slices.Equal(man.Features, want) {
				return fmt.Errorf("pinned features differ from selected build pipeline: %v vs %v", man.Features, want)
			}
			return nil
		})
		if art, ok := man.Artifacts["app_asar_candidate"]; ok {
			expected = art.SHA256
		}
	}
	ok := false
	if stageErr != nil {
		ok = r.step("build asar (verify)", func() error { return stageErr })
	} else {
		ok = r.step("build asar (verify)", func() error {
			return buildCandidateInternal(root, stock, staging, candidate, []string{"cache-server-v2"}, true)
		})
	}
	if ok && expected != "" {
		r.step("release ASAR hash", func() error {
			got, err := release.SHA256File(candidate)
			if err != nil {
				return err
			}
			if !strings.EqualFold(got, expected) {
				return fmt.Errorf("ASAR hash %s differs from pin %s", got, expected)
			}
			return nil
		})
	}
	// COW test: generate from the production extracted chunk, then run.
	r.step("gen cow test", func() error {
		return accept.GenerateCowTest(
			filepath.Join(r.work, "extracted", "js", "common~E.09b29c2c.js"),
			filepath.Join(r.work, "cow-test.mjs"),
			os.Stdout)
	})
	r.execStep("cow test", adir, "node", filepath.Join(r.work, "cow-test.mjs"))
	hdir := filepath.Join(adir, "tests", "harnesses")
	matches, _ := filepath.Glob(filepath.Join(hdir, "harness_*.js"))
	sort.Strings(matches)
	// Recheck optional harnesses on the extended build. The focus harness
	// checks promoted build phases on the actual release candidate.
	var prodHarnesses, trialHarnesses []string
	for _, h := range matches {
		data, _ := os.ReadFile(h)
		if harnessSetOf(data) == "trial" {
			trialHarnesses = append(trialHarnesses, h)
		} else {
			prodHarnesses = append(prodHarnesses, h)
		}
	}
	for _, h := range prodHarnesses {
		r.execStep("harness "+filepath.Base(h), root, "node", h)
	}
	// node --check on the production extracted leaves, before the
	// trial build overwrites the extracted directory.
	extractedRoot := filepath.Join(r.work, "extracted")
	var jsFiles []string
	_ = filepath.WalkDir(extractedRoot, func(path string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.HasSuffix(path, ".js") {
			jsFiles = append(jsFiles, path)
		}
		return nil
	})
	sort.Strings(jsFiles)
	for _, p := range jsFiles {
		r.execStep("node --check "+filepath.Base(p), adir, "node", "--check", p)
	}
	// Trial-extended candidate (production specs + trials) builds into
	// its own trial/ subdir so its extracted leaves never overwrite the
	// production extracted tree validated above.
	trialDir := filepath.Join(r.work, "trial")
	trialStaging, trialStageErr := stageTrialSpecs(root, staging)
	trialOK := false
	if trialStageErr != nil {
		r.step("build asar (verify trials)", func() error { return trialStageErr })
	} else {
		trialOK = r.step("build asar (verify trials)", func() error {
			if err := os.MkdirAll(trialDir, 0o755); err != nil {
				return err
			}
			return buildCandidateInternal(root, stock, trialStaging,
				filepath.Join(trialDir, "app.verify-trial.asar"),
				[]string{"cache-server-v2"}, true)
		})
	}
	for _, h := range trialHarnesses {
		if !trialOK {
			r.step("harness "+filepath.Base(h), func() error {
				return fmt.Errorf("trial candidate build failed")
			})
			continue
		}
		r.execStepWork("harness "+filepath.Base(h), root, trialDir, "node", h)
	}
}

// stageTrialSpecs stages production specs plus every trial spec into
// the run directory/_specs-trial for the trial-extended candidate build.
func stageTrialSpecs(root, prodStaging string) (string, error) {
	trialStaging := filepath.Join(filepath.Dir(prodStaging), "_specs-trial")
	if err := os.RemoveAll(trialStaging); err != nil {
		return "", err
	}
	if err := os.MkdirAll(trialStaging, 0o755); err != nil {
		return "", err
	}
	prodFiles, err := filepath.Glob(filepath.Join(prodStaging, "*.json"))
	if err != nil {
		return "", err
	}
	for _, src := range prodFiles {
		if err := copyFile(src, filepath.Join(trialStaging, filepath.Base(src))); err != nil {
			return "", err
		}
	}
	// The trial candidate intentionally applies production specs plus
	// every trial spec; the production active.json selection must not
	// restrict it to the promoted subset.
	_ = os.Remove(filepath.Join(trialStaging, "active.json"))
	trialFiles, err := filepath.Glob(filepath.Join(root, "asar-patches", "specs", "trials", "*.json"))
	if err != nil {
		return "", err
	}
	for _, src := range trialFiles {
		dst := filepath.Join(trialStaging, filepath.Base(src))
		if _, err := os.Stat(dst); err == nil {
			a, e := os.ReadFile(src)
			b, f := os.ReadFile(dst)
			if e == nil && f == nil && bytes.Equal(a, b) {
				continue
			}
			return "", fmt.Errorf("trial spec %s collides with a production spec of the same name", filepath.Base(src))
		}
		if err := copyFile(src, dst); err != nil {
			return "", err
		}
	}
	return trialStaging, nil
}

// classifyHarnesses splits harness files into embedded guards
// (self-contained, no extracted reads) and extracted readers
// (use _lib's readExtracted against a built candidate).
// harnessDecl reads a `// harness-<key>: <value>` declaration from
// the head of a harness file. Declared inputs/set replace the legacy
// content-sniffing heuristics (readExtracted / specs/trials/
// substrings); undeclared harnesses keep legacy behavior so the
// classification changes only where a harness declares itself.
func harnessDecl(data []byte, key string) string {
	head := data
	if len(head) > 2048 {
		head = head[:2048]
	}
	for _, ln := range strings.Split(string(head), "\n") {
		t := strings.TrimSpace(ln)
		if strings.HasPrefix(t, "// "+key+":") {
			return strings.TrimSpace(strings.TrimPrefix(t, "// "+key+":"))
		}
	}
	return ""
}

// harnessSetOf classifies a harness into the production or trial set.
func harnessSetOf(data []byte) string {
	if set := harnessDecl(data, "harness-set"); set == "production" || set == "trial" {
		return set
	}
	if bytes.Contains(data, []byte("specs/trials/")) {
		return "trial"
	}
	return "production"
}

func classifyHarnesses(hdir string) (embedded, readers []string) {
	matches, _ := filepath.Glob(filepath.Join(hdir, "harness_*.js"))
	sort.Strings(matches)
	for _, h := range matches {
		data, _ := os.ReadFile(h)
		switch harnessDecl(data, "harness-inputs") {
		case "embedded":
			embedded = append(embedded, h)
		case "extracted", "stock":
			readers = append(readers, h)
		default:
			if bytes.Contains(data, []byte("readExtracted")) {
				readers = append(readers, h)
			} else {
				embedded = append(embedded, h)
			}
		}
	}
	return embedded, readers
}
