package cli

import (
	"bytes"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"craftland/internal/asar"
	"craftland/internal/asarbuild"
	"craftland/internal/gen"
	"craftland/internal/loader"
	"craftland/internal/specs"
)

type verifyRunner struct {
	work         string
	root         string
	failures     []string
	skipped      []string
	coverProfile string
	// only, when non-empty, runs just the steps whose name contains
	// it (case-insensitive substring); fast skips the slow
	// subprocess batteries (fake-compiler scenarios, node harnesses,
	// synthetic stock replay) while keeping vet/gofmt/go-test/
	// coverage/specs/generated checks. Defaults off preserve the
	// full battery byte-for-byte.
	only string
	fast bool
}

func (r *verifyRunner) want(name string) bool {
	if r.only != "" && !strings.Contains(strings.ToLower(name), strings.ToLower(r.only)) {
		// The coverage-floors step consumes the coverprofile the
		// go-test step produces; filtering to floors alone would
		// always fail with "no coverage data". Keep its producer.
		if strings.Contains(strings.ToLower(name), "go test") && strings.Contains(strings.ToLower(r.only), "coverage") {
			return true
		}
		return false
	}
	if r.fast {
		lower := strings.ToLower(name)
		for _, slow := range []string{"fake-compiler scenarios", "loader tests", "loader dedupe", "loader freeze", "loader read-probe", "loader cache", "loader log", "loader startup", "harness ", "synthetic stock"} {
			if strings.Contains(lower, slow) {
				return false
			}
		}
	}
	return true
}

func (r *verifyRunner) step(name string, run func() error) bool {
	if !r.want(name) {
		fmt.Printf("SKIP %s (filtered)\n", name)
		r.skipped = append(r.skipped, name+" (filtered)")
		return true
	}
	fmt.Printf("== %s ==\n", name)
	start := time.Now()
	err := run()
	ok := err == nil
	dur := time.Since(start).Round(time.Millisecond)
	if ok {
		fmt.Printf("PASS %s (%s)\n", name, dur)
	} else {
		fmt.Printf("FAIL %s: %v (%s)\n", name, err, dur)
		r.failures = append(r.failures, name)
	}
	return ok
}

func (r *verifyRunner) execStep(name, dir, exe string, args ...string) bool {
	return r.execStepWork(name, dir, r.work, exe, args...)
}

// execStepWork is execStep with an explicit verify work dir (the
// CRAFT_VERIFY_DIR handed to harnesses for extracted-leaf lookup), so
// trial harnesses can read the trial extracted tree while production
// checks keep theirs.
func (r *verifyRunner) execStepWork(name, dir, work, exe string, args ...string) bool {
	return r.step(name, func() error {
		cmd := exec.Command(exe, args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "CRAFT_VERIFY_DIR="+work)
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
	verifyName := fs.String("verify-name", "app.verify.asar", "candidate filename inside the private verification directory if an earlier ASAR is open")
	fast := fs.Bool("fast", false, "skip slow subprocess batteries (fake scenarios, node harnesses, synthetic stock); keep vet/gofmt/go-test/coverage/specs/generated checks")
	only := fs.String("only", "", "run only steps whose name contains this substring (case-insensitive)")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if filepath.Base(*verifyName) != *verifyName || strings.Contains(*verifyName, ":") || !strings.HasSuffix(*verifyName, ".asar") {
		return fail("--verify-name must be an .asar filename without a directory")
	}
	verifyDir := filepath.Join(root, "out", "verify")
	if err := os.MkdirAll(verifyDir, 0755); err != nil {
		return fail("%v", err)
	}
	work, err := os.MkdirTemp(verifyDir, "run-")
	if err != nil {
		return fail("%v", err)
	}
	fmt.Println("verification output:", work)
	r := &verifyRunner{root: root, work: work, only: *only, fast: *fast}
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
		errs := specs.ValidateDir(filepath.Join(root, "asar", "specs"))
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
		wirePath := filepath.Join(root, "internal", "compwire", "wire.go")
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
		loaderDir := filepath.Join(root, "asar", "runtime")
		rendered, err := loader.GenerateSpec(loaderDir, loader.DefaultAnchors, func(string) {})
		if err != nil {
			return err
		}
		current, err := os.ReadFile(filepath.Join(root, "asar", "specs", "loader.spec.json"))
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
	loaderDir := filepath.Join(root, "asar", "tests", "loader")
	for _, tc := range []struct{ name, file string }{
		{"loader tests (node)", "test_loader_proto.js"},
		{"loader dedupe harness (node)", "test_compile_dedupe.js"},
		{"loader freeze-guard harness (node)", "test_freeze_guard.js"},
		{"loader read-probe harness (node)", "test_read_probe.js"},
		{"loader cache-uptodate harness (node)", "test_cache_uptodate.js"},
		{"loader log-method-filters harness (node)", "test_log_method_filters.js"},
		{"loader startup-cache harness (node)", "test_startup_cache.js"},
	} {
		r.execStep(tc.name, loaderDir, "node", tc.file)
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
		hdir := filepath.Join(root, "asar", "tests", "harnesses")
		embedded, readers := classifyHarnesses(hdir)
		if *skipAsar {
			for _, h := range embedded {
				r.execStep("harness "+filepath.Base(h), root, "node", h)
			}
			r.step("synthetic stock candidate build + presence", func() error {
				staging, err := asarbuild.StageCombined(root, r.work)
				if err != nil {
					return err
				}
				stockBytes, err := loader.GenerateSyntheticStock(staging)
				if err != nil {
					return err
				}
				synthPath := filepath.Join(r.work, "synthetic-stock.asar")
				if err := os.WriteFile(synthPath, stockBytes, 0o644); err != nil {
					return err
				}
				synthOut := filepath.Join(r.work, "app.synthetic.asar")
				synthResult, err := asarbuild.Build(asarbuild.Options{
					Root:         root,
					BasePath:     synthPath,
					SpecsDir:     staging,
					OutPath:      synthOut,
					Exclude:      []string{"cache-server-v2"},
					SyntaxCheck:  false,
					Synthetic:    true,
					EnforceGates: true,
					Log:          func(s string) { fmt.Println(s) },
				})
				if err != nil {
					return err
				}
				all, err := specs.LoadSpecs(staging)
				if err != nil {
					return err
				}
				// Presence mirrors the builder: only the selected set
				// (active.json order) was applied to the synthetic stock.
				selected := all
				if ids, present, aerr := specs.ActiveSelection(staging); aerr != nil {
					return aerr
				} else if present {
					sel, _, serr := specs.SelectActive(all, ids)
					if serr != nil {
						return fmt.Errorf("synthetic presence selection: %w", serr)
					}
					selected = sel
				}
				fmt.Println("synthetic gates: anchor-lint, apply exact-count, repack, presence | stock-only gates not run here: signature dispositions, dupscan, node --check (production candidate)")
				sParsed, err := asar.Parse(stockBytes)
				if err != nil {
					return fmt.Errorf("synthetic stock parse: %w", err)
				}
				sBlobs, err := sParsed.ExtractBlobs(stockBytes)
				if err != nil {
					return fmt.Errorf("synthetic stock extract: %w", err)
				}
				chunks, _ := specs.ChunkMap(sBlobs)
				extractedRoot := synthResult.ExtractedDir
				if extractedRoot == "" {
					extractedRoot = filepath.Join(r.work, "extracted")
				}
				// Presence by replay: apply the selected replacements to
				// the synthetic stock in builder order and require the
				// result to equal the extracted leaf byte-for-byte. A
				// substring check on the final leaf is wrong for chained
				// specs (a later replace legitimately rewrites text an
				// earlier replace inserted, e.g. loader head anchor then
				// trial-timing on the same head).
				type replaySeq struct {
					specID, selector, find, replace string
					count                           int
				}
				byLeaf := map[string][]replaySeq{}
				var leafOrder []string
				for _, spec := range selected {
					if specs.DenyList[spec.ID] {
						continue
					}
					for _, entry := range spec.Files {
						if entry.ReplaceFile != nil {
							continue
						}
						leaf, rerr := specs.ResolvePath(entry.Path, sBlobs, chunks)
						if rerr != nil {
							return fmt.Errorf("spec %s selector %s: %w", spec.ID, entry.Path, rerr)
						}
						if _, ok := byLeaf[leaf]; !ok {
							leafOrder = append(leafOrder, leaf)
						}
						for _, repl := range entry.Replacements {
							byLeaf[leaf] = append(byLeaf[leaf], replaySeq{spec.ID, entry.Path, repl.Find, repl.Replace, repl.CountOrDefault()})
						}
					}
				}
				checked := 0
				for _, leaf := range leafOrder {
					data, err := os.ReadFile(filepath.Join(extractedRoot, filepath.FromSlash(leaf)))
					if err != nil {
						return fmt.Errorf("leaf %s: extracted leaf missing: %w", leaf, err)
					}
					text := string(sBlobs[leaf])
					for _, sq := range byLeaf[leaf] {
						if c := strings.Count(text, sq.find); c != sq.count {
							return fmt.Errorf("spec %s selector %s (leaf %s): replay count %d (want %d) for find %q", sq.specID, sq.selector, leaf, c, sq.count, sq.find[:min(len(sq.find), 60)])
						}
						text = strings.Replace(text, sq.find, sq.replace, sq.count)
						checked++
					}
					if text != string(data) {
						return fmt.Errorf("leaf %s: extracted output diverges from replayed application of %d replacement(s)", leaf, len(byLeaf[leaf]))
					}
				}
				fmt.Printf("synthetic presence check: %d replacement(s) replayed equal\n", checked)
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
