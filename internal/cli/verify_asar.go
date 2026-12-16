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
	"craftland/internal/asarbuild"
	"craftland/internal/loader"
	"craftland/internal/release"
	"craftland/internal/strutil"
)

func (r *verifyRunner) verifyAsar(verifyName string) {
	root := r.root
	stock, err := release.FindStockAsar(true)
	if err != nil {
		fmt.Printf("SKIP asar builds: %v\n", err)
		r.skipped = append(r.skipped, "asar builds ("+strutil.FirstLine(err.Error())+")")
		return
	}
	if stock == "" {
		fmt.Println("SKIP asar builds: no stock app.asar found (set CRAFTLAND_STOCK_ASAR or CRAFTLAND_STUDIO_DIR)")
		r.skipped = append(r.skipped, "asar builds (no stock app.asar found)")
		return
	}
	loaderDir := filepath.Join(root, "asar", "runtime")
	loaderOut := filepath.Join(r.work, "loader", "app.loader-dedupe.asar")
	specPath := filepath.Join(root, "asar", "specs", "loader.spec.json")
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

	staging, stageErr := asarbuild.StageCombined(root, r.work)
	versionBytes, _ := os.ReadFile(filepath.Join(root, "VERSION"))
	version := strings.TrimSpace(string(versionBytes))
	adir := filepath.Join(root, "asar")
	candidate := filepath.Join(r.work, verifyName)
	var expected string
	var pinRuntime []release.ManifestRuntimeFile
	if man, err := release.LoadManifest(filepath.Join(root, "releases", "v"+version+".json")); err != nil {
		r.step("release manifest", func() error { return err })
	} else {
		r.step("release build features", func() error {
			if man.Version != version || man.Artifacts["app_asar_candidate"].SHA256 == "" {
				return fmt.Errorf("missing or mismatched release ASAR pin")
			}
			want, err := asarbuild.SelectedIDs(staging)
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
		pinRuntime = man.Runtime
	}
	var prodResult asarbuild.BuildResult
	ok := false
	if stageErr != nil {
		ok = r.step("build asar (verify)", func() error { return stageErr })
	} else {
		ok = r.step("build asar (verify)", func() error {
			res, err := asarbuild.Build(asarbuild.Options{
				Root:         root,
				BasePath:     stock,
				SpecsDir:     staging,
				OutPath:      candidate,
				Exclude:      []string{"cache-server-v2"},
				SyntaxCheck:  true,
				EnforceGates: true,
				Log:          func(s string) { fmt.Println(s) },
			})
			prodResult = res
			return err
		})
	}
	if ok && expected != "" {
		r.step("release ASAR hash", func() error {
			got := prodResult.CandidateSHA256
			if got == "" {
				var err error
				got, err = release.SHA256File(candidate)
				if err != nil {
					return err
				}
			}
			if !strings.EqualFold(got, expected) {
				return fmt.Errorf("ASAR hash %s differs from pin %s", got, expected)
			}
			return nil
		})
	}
	// Combined-set pin: the staged runtime tree must match the
	// build result inventory exactly, and the inventory must match
	// the release pin when the manifest carries one (plan 5.3:
	// a one-byte module change with an unchanged ASAR must fail).
	if ok && len(prodResult.Runtime) > 0 {
		r.step("runtime inventory (combined pin)", func() error {
			if prodResult.RuntimeDir == "" {
				return fmt.Errorf("runtime staging missing from build result")
			}
			if err := release.VerifyRuntimeInventory(prodResult.RuntimeDir, prodResult.Runtime); err != nil {
				return err
			}
			if len(pinRuntime) > 0 {
				if len(pinRuntime) != len(prodResult.Runtime) {
					return fmt.Errorf("runtime inventory %d file(s) differs from pin %d file(s)", len(prodResult.Runtime), len(pinRuntime))
				}
				for i, f := range prodResult.Runtime {
					if f != pinRuntime[i] {
						return fmt.Errorf("runtime inventory entry %s differs from pin (sha256 %s size %d)", f.Path, pinRuntime[i].SHA256, pinRuntime[i].Size)
					}
				}
			}
			return nil
		})
	}
	prodExtracted := filepath.Join(r.work, "extracted")
	if prodResult.ExtractedDir != "" {
		prodExtracted = prodResult.ExtractedDir
	}
	// COW test: generate from the production extracted chunk, then run.
	r.step("gen cow test", func() error {
		chunk, err := resolveExtractedChunk(filepath.Join(prodExtracted, "js"), "common~E")
		if err != nil {
			return err
		}
		return accept.GenerateCowTest(
			chunk,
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
	extractedRoot := prodExtracted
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
	trialStaging, trialStageErr := asarbuild.StageTrial(root, staging)
	var trialResult asarbuild.BuildResult
	trialOK := false
	if trialStageErr != nil {
		r.step("build asar (verify trials)", func() error { return trialStageErr })
	} else {
		trialOK = r.step("build asar (verify trials)", func() error {
			if err := os.MkdirAll(trialDir, 0o755); err != nil {
				return err
			}
			res, err := asarbuild.Build(asarbuild.Options{
				Root:         root,
				BasePath:     stock,
				SpecsDir:     trialStaging,
				OutPath:      filepath.Join(trialDir, "app.verify-trial.asar"),
				Exclude:      []string{"cache-server-v2"},
				SyntaxCheck:  true,
				EnforceGates: true,
				Log:          func(s string) { fmt.Println(s) },
			})
			trialResult = res
			return err
		})
	}
	trialWork := trialDir
	if trialResult.ExtractedDir != "" {
		trialWork = filepath.Dir(trialResult.ExtractedDir)
	}
	for _, h := range trialHarnesses {
		if !trialOK {
			r.step("harness "+filepath.Base(h), func() error {
				return fmt.Errorf("trial candidate build failed")
			})
			continue
		}
		r.execStepWork("harness "+filepath.Base(h), root, trialWork, "node", h)
	}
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
