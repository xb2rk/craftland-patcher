package main

import (
	"bytes"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"craftland/internal/accept"
	"craftland/internal/gen"
	"craftland/internal/loader"
	"craftland/internal/release"
	"craftland/internal/specs"
)

type verifyRunner struct {
	root         string
	failures     []string
	skipped      []string
	coverProfile string
}

// coverageFloors are per-package statement-coverage floors (percent)
// for the pure/internal packages whose tests run in-process. They
// are ratchets: set just below measured coverage; raise when tests
// improve, never lower to make a red gate pass silently.
var coverageFloors = map[string]float64{
	"internal/asar":    75,
	"internal/specs":   73,
	"internal/gen":     74,
	"internal/loader":  75,
	"internal/accept":  67,
	"internal/audit":   40,
	"internal/release": 70,
	"internal/ops":     52,
	"internal/fixture": 74,
	"internal/publish": 68,
	"internal/install": 73,
	"internal/analyze": 57,
	"internal/scunion": 84,
}

func (r *verifyRunner) step(name string, run func() error) bool {
	fmt.Printf("== %s ==\n", name)
	err := run()
	ok := err == nil
	if ok {
		fmt.Printf("PASS %s\n", name)
	} else {
		fmt.Printf("FAIL %s\n", name)
		r.failures = append(r.failures, name)
	}
	return ok
}

func (r *verifyRunner) execStep(name, dir, exe string, args ...string) bool {
	return r.step(name, func() error {
		cmd := exec.Command(exe, args...)
		cmd.Dir = dir
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		cmd.Stdin = os.Stdin
		return cmd.Run()
	})
}

func pythonExe() (string, error) {
	if env := os.Getenv("PYTHON"); env != "" {
		return env, nil
	}
	if p, err := exec.LookPath("python"); err == nil {
		return p, nil
	}
	return exec.LookPath("python3")
}

func runVerify(args []string) int {
	root, err := findRepoRoot()
	if err != nil {
		return fail("%v", err)
	}
	fs := flag.NewFlagSet("verify", flag.ContinueOnError)
	skipAsar := fs.Bool("skip-asar", false, "skip stock-dependent asar builds (loader node tests still run)")
	verifyName := fs.String("verify-name", "app.verify.asar", "candidate filename inside out-spec2 if an earlier ASAR is open")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if filepath.Base(*verifyName) != *verifyName || strings.Contains(*verifyName, ":") || !strings.HasSuffix(*verifyName, ".asar") {
		return fail("--verify-name must be an .asar filename without a directory")
	}
	r := &verifyRunner{root: root}
	if f, err := os.CreateTemp("", "crafttool-cover-*.out"); err == nil {
		r.coverProfile = f.Name()
		f.Close()
		defer os.Remove(r.coverProfile)
	}

	r.execStep("go vet (root module)", root, "go", "vet", "./...")
	r.step("gofmt (root module)", func() error {
		out, err := exec.Command("gofmt", "-l", "cmd", "internal").Output()
		if err != nil {
			return err
		}
		if strings.TrimSpace(string(out)) != "" {
			return fmt.Errorf("unformatted Go files:\n%s", out)
		}
		return nil
	})
	if r.coverProfile != "" {
		r.execStep("go test (root module)", root, "go", "test", "./...", "-coverprofile", r.coverProfile)
	} else {
		r.execStep("go test (root module)", root, "go", "test", "./...")
	}
	r.step("coverage floors (pure packages)", func() error {
		return r.checkCoverageFloors()
	})
	r.execStep("fake-compiler scenarios", root, "go", "test", "./cmd/fakefc/", "-run", "TestFakeScenarios", "-count=1", "-v")
	r.step("validate specs", func() error {
		errs := specs.ValidateDir(filepath.Join(root, "asar-patches", "specs"))
		if len(errs) > 0 {
			for _, e := range errs {
				fmt.Fprintln(os.Stderr, "ERROR:", e)
			}
			return fmt.Errorf("%d spec validation error(s)", len(errs))
		}
		return nil
	})
	if ruff, err := exec.LookPath("ruff"); err == nil {
		r.execStep("python format (ruff)", root, ruff, "format", "--check", ".")
		r.execStep("python lint (ruff)", root, ruff, "check", ".")
	} else {
		fmt.Println("SKIP python format/lint (ruff not installed; pip install ruff)")
		r.skipped = append(r.skipped, "python format/lint (ruff not installed)")
	}
	if py, err := pythonExe(); err == nil {
		r.execStep("python unittests (ui probe)", root, py, "lab/test_ui_probe.py")
	} else {
		r.step("python unittests (ui probe)", func() error { return fmt.Errorf("python not found on PATH: %w", err) })
	}
	r.step("generated schema-doc (crafttool gen schema-doc --check)", func() error {
		wirePath := filepath.Join(root, "internal", "wrapper", "wire.go")
		raw, err := os.ReadFile(wirePath)
		if err != nil {
			return err
		}
		messages, err := gen.ParseSchemas(raw)
		if err != nil {
			return err
		}
		rendered := gen.RenderSchemaDoc(messages)
		current, err := os.ReadFile(filepath.Join(root, "docs", "SCHEMA-REFERENCE.md"))
		if err != nil {
			return err
		}
		if string(current) != rendered {
			return fmt.Errorf("stale: SCHEMA-REFERENCE.md does not match wire.go Schemas")
		}
		return nil
	})
	r.step("generated loader spec (crafttool loader gen-spec --check)", func() error {
		loaderDir := filepath.Join(root, "asar-loader")
		rendered, err := loader.GenerateSpec(loaderDir, loader.DefaultAnchors, func(string) {})
		if err != nil {
			return err
		}
		current, err := os.ReadFile(filepath.Join(loaderDir, "specs", "loader.spec.json"))
		if err != nil {
			return err
		}
		if !bytes.Equal(current, rendered) {
			return fmt.Errorf("stale: loader.spec.json does not match snippets (regenerate with crafttool loader gen-spec)")
		}
		return nil
	})
	r.step("tsc checkJs (loader)", func() error {
		tscBin := filepath.Join(root, "node_modules", ".bin", "tsc")
		if _, err := os.Stat(tscBin); err != nil {
			if _, err := os.Stat(tscBin + ".cmd"); err == nil {
				tscBin += ".cmd"
			} else {
				fmt.Println("SKIP tsc checkJs (node_modules missing; run npm ci)")
				r.skipped = append(r.skipped, "tsc checkJs (node_modules missing)")
				return nil
			}
		}
		cmd := exec.Command(tscBin, "-p", "tsconfig.json")
		cmd.Dir = root
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		return cmd.Run()
	})
	loaderDir := filepath.Join(root, "asar-loader")
	for _, tc := range []struct{ name, file string }{
		{"loader tests (node)", "test_loader_proto.js"},
		{"loader dedupe harness (node)", "test_compile_dedupe.js"},
		{"loader freeze-guard harness (node)", "test_freeze_guard.js"},
		{"loader read-probe harness (node)", "test_read_probe.js"},
	} {
		r.execStep(tc.name, loaderDir, "node", "tools/"+tc.file)
	}

	// Embedded-guard harnesses are self-contained (embedded copies +
	// stubs) and need no stock candidate, so they run even in
	// --skip-asar mode. Extracted-reading harnesses need a real
	// candidate (their assertions depend on stock context around the
	// patch sites, which a synthetic stock cannot provide), so they
	// are skipped here; instead the synthetic-stock step smoke-tests
	// the full builder pipeline over the production spec set and
	// asserts every replacement text lands in the extracted leaves.
	{
		hdir := filepath.Join(root, "asar-patches", "tests", "harnesses")
		embedded, readers := classifyHarnesses(hdir)
		if *skipAsar {
			for _, h := range embedded {
				r.execStep("harness "+filepath.Base(h), root, "node", h)
			}
			r.step("synthetic stock candidate build + presence", func() error {
				staging, err := stageCombinedSpecs(root)
				if err != nil {
					return err
				}
				stockBytes, err := loader.GenerateSyntheticStock(staging)
				if err != nil {
					return err
				}
				synthPath := filepath.Join(root, "asar-patches", "out-spec2", "synthetic-stock.asar")
				if err := os.WriteFile(synthPath, stockBytes, 0o644); err != nil {
					return err
				}
				synthOut := filepath.Join(root, "asar-patches", "out-spec2", "app.synthetic.asar")
				if err := buildCandidateInternal(root, synthPath, staging, synthOut, []string{"cache-server-v2"}, false); err != nil {
					return err
				}
				all, err := specs.LoadSpecs(staging)
				if err != nil {
					return err
				}
				extractedRoot := filepath.Join(root, "asar-patches", "out-spec2", "extracted")
				checked := 0
				for _, spec := range all {
					if specs.DenyList[spec.ID] {
						continue
					}
					for _, entry := range spec.Files {
						if entry.ReplaceFile != nil {
							continue
						}
						data, err := os.ReadFile(filepath.Join(extractedRoot, filepath.FromSlash(entry.Path)))
						if err != nil {
							return fmt.Errorf("extracted leaf missing for %s: %w", entry.Path, err)
						}
						text := string(data)
						for _, repl := range entry.Replacements {
							if !strings.Contains(text, repl.Replace) {
								return fmt.Errorf("replacement text missing in extracted %s (spec %s)", entry.Path, spec.ID)
							}
							checked++
						}
					}
				}
				fmt.Printf("synthetic presence check: %d replacement(s) present\n", checked)
				return nil
			})
			if len(readers) > 0 {
				fmt.Printf("SKIP %d extracted-reading harness(es) (need stock candidate)\n", len(readers))
				r.skipped = append(r.skipped, fmt.Sprintf("%d extracted-reading harness(es) (need stock candidate)", len(readers)))
			}
		}
	}

	if !*skipAsar {
		r.verifyAsar(*verifyName)
	}

	if len(r.skipped) > 0 {
		fmt.Println("SKIPPED:", strings.Join(r.skipped, ", "))
	}
	if len(r.failures) > 0 {
		fmt.Println("RESULT: FAIL " + strings.Join(r.failures, ","))
		return 1
	}
	fmt.Println("RESULT: ALL PASS")
	return 0
}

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
	loaderOut := filepath.Join(loaderDir, "out", "app.loader-dedupe.asar")
	specPath := filepath.Join(loaderDir, "specs", "loader.spec.json")
	if r.step("build loader candidate", func() error {
		return loader.BuildCandidate(loader.BuildOptions{
			LoaderDir: loaderDir, BasePath: stock, SpecPath: specPath,
			OutPath: loaderOut, StudioDir: release.StudioDir(), Out: os.Stdout,
		})
	}) {
		r.step("verify loader candidate", func() error {
			return loader.VerifyCandidate(loader.VerifyOptions{
				LoaderDir: loaderDir, StockPath: stock, CandidatePath: loaderOut,
				SpecPath: specPath, ReportPath: filepath.Join(loaderDir, "out", "verify-report.json"), Out: os.Stdout,
			})
		})
	}
	r.step("loader anchors", func() error {
		return loader.VerifyAnchors(loader.AnchorsOptions{StockPath: stock, SpecPath: specPath, Out: os.Stdout})
	})

	versionBytes, _ := os.ReadFile(filepath.Join(root, "VERSION"))
	version := strings.TrimSpace(string(versionBytes))
	adir := filepath.Join(root, "asar-patches")
	candidate := filepath.Join(adir, "out-spec2", verifyName)
	var expected string
	if man, err := release.LoadManifest(filepath.Join(root, "releases", "v"+version+".json")); err == nil {
		if art, ok := man.Artifacts["app_asar_candidate"]; ok {
			expected = art.SHA256
		}
	}
	staging, stageErr := stageCombinedSpecs(root)
	ok := false
	if stageErr != nil {
		ok = r.step("build asar (verify)", func() error { return stageErr })
	} else {
		ok = r.step("build asar (verify)", func() error {
			return buildCandidateInternal(root, stock, staging, candidate, []string{"cache-server-v2"}, true)
		})
	}
	if ok && expected != "" {
		got, err := release.SHA256File(candidate)
		if err == nil {
			if strings.EqualFold(got, expected) {
				fmt.Printf("PASS asar hash matches release manifest (app_asar_candidate)\n")
			} else {
				fmt.Printf("DRIFT asar hash %s != manifest %s (app_asar_candidate) - specs evolved since release; informational, not a failure\n", got, expected)
			}
		}
	}
	// COW test: generate from the production extracted chunk, then run.
	r.step("gen cow test", func() error {
		return accept.GenerateCowTest(
			filepath.Join(adir, "out-spec2", "extracted", "js", "common~E.09b29c2c.js"),
			filepath.Join(adir, "out-spec2", "cow-test.mjs"),
			os.Stdout)
	})
	r.execStep("cow test", adir, "node", "out-spec2/cow-test.mjs")
	hdir := filepath.Join(adir, "tests", "harnesses")
	matches, _ := filepath.Glob(filepath.Join(hdir, "harness_*.js"))
	sort.Strings(matches)
	// Harnesses that require a trial spec need the trial-extended
	// candidate extracted (trial markers are absent from the
	// production candidate). They previously failed in full verify
	// with module-not-found after the trial specs moved to
	// specs/trials/; classify by their require paths and run them
	// after building the trial-extended candidate below.
	var prodHarnesses, trialHarnesses []string
	for _, h := range matches {
		data, _ := os.ReadFile(h)
		if bytes.Contains(data, []byte("specs/trials/")) {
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
	extractedRoot := filepath.Join(adir, "out-spec2", "extracted")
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
	// Trial-extended candidate (production specs + trials), extracted
	// over out-spec2/extracted for the trial harnesses.
	trialStaging, trialStageErr := stageTrialSpecs(root, staging)
	trialOK := false
	if trialStageErr != nil {
		r.step("build asar (verify trials)", func() error { return trialStageErr })
	} else {
		trialOK = r.step("build asar (verify trials)", func() error {
			return buildCandidateInternal(root, stock, trialStaging,
				filepath.Join(adir, "out-spec2", "app.verify-trial.asar"),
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
		r.execStep("harness "+filepath.Base(h), root, "node", h)
	}
}

// stageTrialSpecs stages production specs plus every trial spec into
// out-spec2/_specs-trial for the trial-extended candidate build.
func stageTrialSpecs(root, prodStaging string) (string, error) {
	trialStaging := filepath.Join(root, "asar-patches", "out-spec2", "_specs-trial")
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
	trialFiles, err := filepath.Glob(filepath.Join(root, "asar-patches", "specs", "trials", "*.json"))
	if err != nil {
		return "", err
	}
	for _, src := range trialFiles {
		dst := filepath.Join(trialStaging, filepath.Base(src))
		if _, err := os.Stat(dst); err == nil {
			return "", fmt.Errorf("trial spec %s collides with a production spec of the same name", filepath.Base(src))
		}
		if err := copyFile(src, dst); err != nil {
			return "", err
		}
	}
	return trialStaging, nil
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

// classifyHarnesses splits harness files into embedded guards
// (self-contained, no extracted reads) and extracted readers
// (use _lib's readExtracted against a built candidate).
func classifyHarnesses(hdir string) (embedded, readers []string) {
	matches, _ := filepath.Glob(filepath.Join(hdir, "harness_*.js"))
	sort.Strings(matches)
	for _, h := range matches {
		data, _ := os.ReadFile(h)
		if bytes.Contains(data, []byte("readExtracted")) {
			readers = append(readers, h)
		} else {
			embedded = append(embedded, h)
		}
	}
	return embedded, readers
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}
