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

	"craftland/internal/gen"
	"craftland/internal/loader"
	"craftland/internal/release"
	"craftland/internal/specs"
)

type verifyRunner struct {
	root     string
	failures []string
	skipped  []string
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
	legacy := fs.Bool("legacy", false, "also test the archived v1 wrapper")
	verifyName := fs.String("verify-name", "app.verify.asar", "candidate filename inside out-spec2 if an earlier ASAR is open")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if filepath.Base(*verifyName) != *verifyName || strings.Contains(*verifyName, ":") || !strings.HasSuffix(*verifyName, ".asar") {
		return fail("--verify-name must be an .asar filename without a directory")
	}
	r := &verifyRunner{root: root}

	r.execStep("go vet (root module)", root, "go", "vet", "./...")
	r.execStep("go test (root module)", root, "go", "test", "./...")
	// Transitional: fake-compiler scenarios are still a Python runner;
	// they port to Go tests with the fakefc increment.
	if py, err := pythonExe(); err == nil {
		r.execStep("fake-compiler scenarios", root, py, "fake-compiler/run_scenarios.py")
	} else {
		r.step("fake-compiler scenarios", func() error { return fmt.Errorf("python not found on PATH: %w", err) })
	}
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
		r.execStep("python unittests (ui probe)", root, py, "scripts/test_ui_probe.py")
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
	loaderDir := filepath.Join(root, "asar-loader")
	for _, tc := range []struct{ name, file string }{
		{"loader tests (node)", "test_loader_proto.js"},
		{"loader dedupe harness (node)", "test_compile_dedupe.js"},
		{"loader freeze-guard harness (node)", "test_freeze_guard.js"},
		{"loader read-probe harness (node)", "test_read_probe.js"},
	} {
		r.execStep(tc.name, loaderDir, "node", "tools/"+tc.file)
	}

	if *legacy {
		v1Dir := filepath.Join(root, "archive", "v1-wrapper")
		r.execStep("go vet (v1 legacy)", v1Dir, "go", "vet", "./...")
		r.execStep("go test (v1 legacy)", v1Dir, "go", "test", "./...")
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
			return buildCandidateInternal(root, stock, staging, candidate, []string{"cache-server-v2"})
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
	// COW test (Python generator + node runner; transitional until ported).
	genCow := filepath.Join(adir, "tests", "gen_cow_test.py")
	if _, err := os.Stat(genCow); err == nil {
		if py, err := pythonExe(); err == nil {
			r.execStep("gen cow test", adir, py, "tests/gen_cow_test.py")
			r.execStep("cow test", adir, "node", "out-spec2/cow-test.mjs")
		} else {
			fmt.Println("SKIP cow test (python not found)")
			r.skipped = append(r.skipped, "cow test (python not found)")
		}
	} else {
		fmt.Println("SKIP cow test (gen_cow_test.py not found)")
		r.skipped = append(r.skipped, "cow test (gen_cow_test.py not found)")
	}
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
				[]string{"cache-server-v2"})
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

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}
