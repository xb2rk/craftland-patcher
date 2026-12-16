package cli

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"craftland/internal/asarbuild"
	"craftland/internal/loader"
	"craftland/internal/pathutil"
	"craftland/internal/release"
)

type manifestArtifact struct {
	File   string `json:"file"`
	SHA256 string `json:"sha256"`
	Mode   string `json:"mode,omitempty"`
}

type manifestDoc struct {
	Features  []string `json:"features,omitempty"`
	Version   string   `json:"version"`
	BuiltAt   string   `json:"built_at"`
	Artifacts struct {
		Wrapper   *manifestArtifact `json:"fccompile_wrapper,omitempty"`
		Candidate *manifestArtifact `json:"app_asar_candidate,omitempty"`
		Loader    *manifestArtifact `json:"app_asar_loader,omitempty"`
	} `json:"artifacts"`
	Runtime []release.ManifestRuntimeFile `json:"runtime,omitempty"`
	Stock   struct {
		AppAsar           *manifestArtifact `json:"app_asar,omitempty"`
		FCCompileReal     *manifestArtifact `json:"fccompile_real,omitempty"`
		FCCompileRealLive *manifestArtifact `json:"fccompile_real_live,omitempty"`
	} `json:"stock"`
	Rollback struct {
		WrapperPark     string `json:"wrapper_park"`
		AsarStockBackup string `json:"asar_stock_backup"`
		LoaderPatchmods string `json:"loader_patchmods"`
	} `json:"rollback"`
}

func runCmdPrint(dir string, name string, args ...string) error {
	fmt.Println("$", name, strings.Join(args, " "))
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("command failed: %s %s: %w", name, strings.Join(args, " "), err)
	}
	return nil
}

func runBuild(args []string) int {
	root, err := findRepoRoot()
	if err != nil {
		return fail("%v", err)
	}
	fs := flag.NewFlagSet("build", flag.ContinueOnError)
	skipAsar := fs.Bool("skip-asar", false, "skip both asar candidates")
	skipWrapper := fs.Bool("skip-wrapper", false, "skip wrapper build")
	mode := fs.String("mode", "shadow", "wrapper mode baked in: off|shadow|serve")
	options := parallelFlags(fs)
	localManifest := fs.Bool("local-manifest", false, "write manifest under out/manifests instead of releases/")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	settings, err := options()
	if err != nil {
		return fail("%v", err)
	}
	if settings.Parallel != nil || settings.Workers != nil {
		if *skipWrapper {
			return fail("parallel options require a wrapper build")
		}
		if !*localManifest {
			fmt.Println("parallel build defaults: using a local manifest to preserve release pins")
			*localManifest = true
		}
	}
	switch *mode {
	case "off", "shadow", "serve":
	default:
		return fail("--mode must be off|shadow|serve")
	}
	versionBytes, err := os.ReadFile(filepath.Join(root, "VERSION"))
	if err != nil {
		return fail("%v", err)
	}
	version := strings.TrimSpace(string(versionBytes))

	var doc manifestDoc
	doc.Version = version
	doc.BuiltAt = time.Now().UTC().Format("2006-01-02T15:04:05.000000Z07:00")

	if !*skipWrapper {
		wdir := filepath.Join(root, "out", "bin")
		if err := os.MkdirAll(wdir, 0755); err != nil {
			return fail("%v", err)
		}
		ldflags := fmt.Sprintf("-s -w -buildid= -X main.wrapperVersion=%s", version)
		if *mode != "off" {
			ldflags += fmt.Sprintf(" -X main.defaultWrapperMode=%s", *mode)
		}
		if settings.Parallel != nil && *settings.Parallel {
			ldflags += " -X craftland/internal/wrapper.defaultParallel=1"
		}
		if settings.Workers != nil {
			ldflags += fmt.Sprintf(" -X craftland/internal/wrapper.defaultIsoWorkers=%d", *settings.Workers)
		}
		exePath := filepath.Join(wdir, "fccompile_wrapper.exe")
		if err := runCmdPrint(root, "go", "build", "-buildvcs=false", "-trimpath", "-ldflags", ldflags, "-o", exePath, "./cmd/fcwrap"); err != nil {
			return fail("%v", err)
		}
		sha, err := release.SHA256File(exePath)
		if err != nil {
			return fail("%v", err)
		}
		doc.Artifacts.Wrapper = &manifestArtifact{File: "out/bin/fccompile_wrapper.exe", SHA256: sha, Mode: *mode}
		fmt.Println("wrapper mode (baked):", *mode)
		fmt.Println("wrapper:", sha)
	}

	stockName := release.StockBackupName()
	if !*skipAsar {
		stock, err := release.FindStockAsar(false)
		if err != nil {
			return fail("%v", err)
		}
		stockSHA, err := release.SHA256File(stock)
		if err != nil {
			return fail("%v", err)
		}
		doc.Stock.AppAsar = &manifestArtifact{File: filepath.Base(stock), SHA256: stockSHA}
		stockName = filepath.Base(stock)

		// Combined production candidate (static specs + loader spec).
		staging, err := asarbuild.StageCombined(root, filepath.Join(root, "out", "staging"))
		if err != nil {
			return fail("%v", err)
		}
		combinedOut := filepath.Join(root, "out", "asar", "app.candidate.asar")
		result, err := asarbuild.Build(asarbuild.Options{
			Root:         root,
			BasePath:     stock,
			SpecsDir:     staging,
			OutPath:      combinedOut,
			Exclude:      []string{"cache-server-v2"},
			SyntaxCheck:  true,
			EnforceGates: true,
			Log:          func(s string) { fmt.Println(s) },
		})
		if err != nil {
			return fail("%v", err)
		}
		combinedSHA := result.CandidateSHA256
		doc.Features = result.SpecIDs
		doc.Runtime = result.Runtime
		doc.Artifacts.Candidate = &manifestArtifact{File: "out/asar/app.candidate.asar", SHA256: combinedSHA}
		fmt.Println("asar candidate (loader+specs):", combinedSHA)

		// Loader-only candidate via the Go loader builder (ported
		// from build_loader_proto.py; output is byte-identical).
		loaderDir := filepath.Join(root, "asar", "runtime")
		loaderOut := filepath.Join(root, "out", "loader", "app.loader-dedupe.asar")
		if err := loader.BuildCandidate(loader.BuildOptions{
			OutputDir: filepath.Join(root, "out", "loader"),
			LoaderDir: loaderDir,
			BasePath:  stock,
			SpecPath:  filepath.Join(root, "asar", "specs", "loader.spec.json"),
			OutPath:   loaderOut,
			StudioDir: release.StudioDir(),
			Out:       os.Stdout,
		}); err != nil {
			return fail("%v", err)
		}
		loaderSHA, err := release.SHA256File(loaderOut)
		if err != nil {
			return fail("%v", err)
		}
		doc.Artifacts.Loader = &manifestArtifact{File: "out/loader/app.loader-dedupe.asar", SHA256: loaderSHA}
		fmt.Println("asar candidate (loader):", loaderSHA)
	}

	releaseDir := filepath.Join(release.StudioDir(), "resources", "LocalData", "Utilities", "UGCLanguage", "release")
	real := filepath.Join(releaseDir, "fccompile_external.real.exe")
	liveName := "fccompile_external.exe"
	if pathutil.FileExists(filepath.Join(releaseDir, "fccompile.exe")) {
		liveName = "fccompile.exe"
	}
	if _, err := os.Stat(real); err == nil {
		sha, err := release.SHA256File(real)
		if err != nil {
			return fail("%v", err)
		}
		doc.Stock.FCCompileReal = &manifestArtifact{File: filepath.Base(real), SHA256: sha}
	} else if live := filepath.Join(releaseDir, liveName); pathutil.FileExists(live) {
		sha, err := release.SHA256File(live)
		if err != nil {
			return fail("%v", err)
		}
		doc.Stock.FCCompileRealLive = &manifestArtifact{File: filepath.Base(live), SHA256: sha}
	}
	doc.Rollback.WrapperPark = "park live " + liveName + " before publish (see crafttool publish)"
	doc.Rollback.AsarStockBackup = stockName
	doc.Rollback.LoaderPatchmods = "delete LocalData/Utilities/_patchmods to disable the loader"

	relDir := filepath.Join(root, "releases")
	if *localManifest {
		relDir = filepath.Join(root, "out", "manifests")
	}
	if err := os.MkdirAll(relDir, 0o755); err != nil {
		return fail("%v", err)
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(doc); err != nil {
		return fail("%v", err)
	}
	relPath := filepath.Join(relDir, "v"+version+".json")
	if err := os.WriteFile(relPath, buf.Bytes(), 0o644); err != nil {
		return fail("%v", err)
	}
	fmt.Println("wrote", relPath)
	return 0
}
