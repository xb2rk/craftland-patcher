package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"craftland/internal/generation"
	"craftland/internal/phase310trial"
)

const previewManifestName = "phase310-preview.json"

var errPreviewRestore = errors.New("could not restore Studio compiled directory")

type previewManifest struct {
	Stock        string
	Compiler     string
	Sources      []string
	Projects     map[string]string
	ParseWorkers int
}

type previewInvocation struct {
	assets, editor, output string
	boundary               string
	debug                  bool
}

func parsePreviewInvocation(args []string) (previewInvocation, bool) {
	flags, values := map[string]bool{}, map[string]string{}
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if flags[arg] {
			return previewInvocation{}, false
		}
		flags[arg] = true
		switch arg {
		case "-g", "-d":
		case "-i", "-o", "-e", "-s", "-bnd":
			i++
			if i == len(args) || strings.HasPrefix(args[i], "-") && arg != "-bnd" {
				return previewInvocation{}, false
			}
			values[arg] = args[i]
		default:
			return previewInvocation{}, false
		}
	}
	assets, editor, output, symbol := values["-i"], values["-e"], values["-o"], values["-s"]
	if !flags["-g"] || assets != "Assets" ||
		!strings.EqualFold(filepath.Clean(editor), filepath.Join("Temp", "UGCLanguage", "editorGen")) ||
		!strings.EqualFold(filepath.Clean(output), filepath.Join("Temp", "UGCLanguage", "compiled")) ||
		!strings.EqualFold(filepath.Clean(symbol), filepath.Join(editor, generation.EditorGenSymbolName)) {
		return previewInvocation{}, false
	}
	return previewInvocation{assets: assets, editor: editor, output: output, boundary: values["-bnd"], debug: flags["-d"]}, true
}

// Hash source names and bytes so the Studio trial uses only corpus inputs
// that already passed the optimized and debug differential gates.
func previewSourcePin(root string) (string, error) {
	manifest := sha256.New()
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("symlink in trial source: %s", entry.Name())
		}
		if entry.IsDir() {
			return nil
		}
		switch filepath.Ext(entry.Name()) {
		case ".fcg", ".fcc", ".fcgt":
		default:
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		digest, err := generation.HashFileHex(path)
		if err != nil {
			return err
		}
		fmt.Fprintf(manifest, "%s\x00%s\n", filepath.ToSlash(rel), digest)
		return nil
	})
	return hex.EncodeToString(manifest.Sum(nil)), err
}

func loadPreviewManifest(dir string) (previewManifest, error) {
	var manifest previewManifest
	data, err := os.ReadFile(filepath.Join(dir, previewManifestName))
	if err != nil {
		return manifest, err
	}
	if err := json.Unmarshal(data, &manifest); err != nil {
		return manifest, err
	}
	if !filepath.IsLocal(manifest.Stock) || filepath.Base(manifest.Stock) != manifest.Stock ||
		!strings.EqualFold(filepath.Ext(manifest.Stock), ".exe") || len(manifest.Compiler) != 64 ||
		(len(manifest.Sources) == 0 && len(manifest.Projects) == 0) ||
		(manifest.ParseWorkers != 0 && manifest.ParseWorkers != 1 && manifest.ParseWorkers != 2 && manifest.ParseWorkers != 4) {
		return manifest, errors.New("invalid trial manifest")
	}
	for name, pin := range manifest.Projects {
		if name != strings.ToLower(name) || !filepath.IsLocal(name) || filepath.Base(name) != name || len(pin) != 64 {
			return manifest, errors.New("invalid trial project entry")
		}
	}
	return manifest, nil
}

func (m previewManifest) allows(project, pin string) bool {
	if len(m.Projects) == 0 {
		return slices.Contains(m.Sources, pin)
	}
	expected, ok := m.Projects[strings.ToLower(project)]
	return ok && expected == pin
}

func safeStockPath(dir, path string) bool {
	base := strings.ToLower(filepath.Base(path))
	if !filepath.IsAbs(path) || (base != "fccompile_external.exe" && base != "fccompile.exe") {
		return false
	}
	a, errA := os.Stat(dir)
	b, errB := os.Stat(filepath.Dir(path))
	return errA == nil && errB == nil && os.SameFile(a, b)
}

func runStudioCompiler(stock string, args []string) int {
	cmd := exec.Command(stock, args...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			return exit.ExitCode()
		}
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return 0
}

func studioPreview(dir, fallback string, args []string) int {
	if !safeStockPath(dir, fallback) {
		fmt.Fprintln(os.Stderr, "invalid Studio compiler path")
		return 1
	}
	started := time.Now()
	in, supported := parsePreviewInvocation(args)
	if !supported {
		previewLog("stock", "unsupported preview invocation", started, 0)
		return runStudioCompiler(fallback, args)
	}
	manifest, err := loadPreviewManifest(dir)
	if err != nil {
		previewLog("stock", "preview manifest unavailable", started, 0)
		return runStudioCompiler(fallback, args)
	}
	stock := filepath.Join(dir, manifest.Stock)
	compiler, err := generation.HashFileHex(stock)
	if err != nil || compiler != manifest.Compiler {
		previewLog("stock", "compiler changed", started, 0)
		return runStudioCompiler(fallback, args)
	}
	cwd, err := os.Getwd()
	if err != nil {
		return runStudioCompiler(fallback, args)
	}
	pin, err := previewSourcePin(in.assets)
	if err != nil || !manifest.allows(filepath.Base(cwd), pin) {
		previewLog("stock", "project or source outside reviewed corpus", started, 0)
		return runStudioCompiler(fallback, args)
	}
	workers := max(1, manifest.ParseWorkers)
	if _, err := publishPreview(in, stock, pin, workers, false); err != nil {
		if errors.Is(err, errPreviewRestore) {
			previewLog("error", err.Error(), started, workers)
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		previewLog("stock", err.Error(), started, workers)
		return runStudioCompiler(fallback, args)
	}
	previewLog("phase310", "verified preview bundle", started, workers)
	return 0
}

func studioPreviewOnly(stock string, args []string) int {
	started := time.Now()
	const workers = 4
	in, ok := parsePreviewInvocation(args)
	fail := func(err error) int {
		previewLog("phase310-only-error", err.Error(), started, workers)
		fmt.Fprintln(os.Stderr, "Phase 3.10-only:", err)
		var report *previewDiagnostics
		if errors.As(err, &report) {
			if in.boundary != "" {
				fmt.Fprintln(os.Stderr, in.boundary)
			}
			report.write(os.Stderr, in.boundary)
		}
		return 1
	}
	cwd, err := os.Getwd()
	if err != nil || !phase310trial.Requested(cwd) || !filepath.IsAbs(stock) {
		return fail(errors.New("unreviewed project, build mode or compiler path"))
	}
	if !ok {
		return fail(errors.New("unsupported invocation"))
	}
	pin, err := previewSourcePin(in.assets)
	if err != nil {
		return fail(err)
	}
	cache, err := publishPreview(in, stock, pin, workers, true)
	if err != nil {
		return fail(err)
	}
	previewLog("phase310-only", "verified preview bundle, cache "+cache, started, workers)
	return 0
}

func publishPreview(in previewInvocation, stock, pin string, workers int, warm bool) (status string, err error) {
	cwd, err := os.Getwd()
	if err != nil {
		return "", err
	}
	project, err := filepath.EvalSymlinks(cwd)
	if err != nil {
		return "", err
	}
	for _, path := range []string{in.assets, in.editor, in.output} {
		direct := filepath.Join(project, path)
		actual, err := filepath.EvalSymlinks(direct)
		if err != nil || !strings.EqualFold(actual, direct) {
			return "", errors.New("linked Studio paths are outside the preview contract")
		}
	}
	if _, err := studioPreviewCollection(in.output); err != nil {
		return "", err
	}
	dir, err := os.MkdirTemp(filepath.Dir(in.output), ".phase310-preview-")
	if err != nil {
		return "", err
	}
	defer func() {
		if !errors.Is(err, errPreviewRestore) {
			os.RemoveAll(dir)
		}
	}()
	candidate := filepath.Join(dir, "compiled")
	var cache *previewCache
	if warm {
		cache = previewCacheFor(in, stock, pin)
	}
	status = "off"
	hit := false
	if cache != nil {
		var detail string
		hit, detail = cache.restore(in, stock, candidate)
		if !hit {
			status = "miss (" + detail + ")"
		}
	}
	if hit {
		status = "hit"
	} else {
		if err := os.RemoveAll(candidate); err != nil {
			return status, err
		}
		if err := runEmitBundleWithWorkers(in.assets, stock, in.editor, candidate, in.debug, workers); err != nil {
			return status, fmt.Errorf("emitter rejected Preview: %w", err)
		}
		if err := os.Remove(filepath.Join(candidate, "LabGeneration.json")); err != nil {
			return status, err
		}
	}
	after, err := previewSourcePin(in.assets)
	if err != nil || after != pin {
		return status, errors.New("source changed during Preview")
	}
	if cache != nil {
		if cache.inputKey(in, stock, after) != cache.key {
			return status, errors.New("generation changed during Preview")
		}
		if !hit {
			if err := cache.save(candidate); err != nil {
				status += ", store unavailable"
			}
			// Storing can take time. Recheck before publishing the candidate.
			latest, err := previewSourcePin(in.assets)
			if err != nil || latest != pin || cache.inputKey(in, stock, latest) != cache.key {
				return status, errors.New("generation changed during Preview cache store")
			}
		}
	}
	err = installStudioPreviewBundle(in.output, candidate)
	return status, err
}

// Studio preserves its string collection between Run Game compiles. All
// other entries indicate that this directory is not ready for publication.
func studioPreviewCollection(dir string) (bool, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false, err
	}
	for _, entry := range entries {
		if entry.Name() != generation.StringCollectionName || !entry.Type().IsRegular() {
			return false, fmt.Errorf("unexpected entry in Studio compiled staging: %s", entry.Name())
		}
	}
	return len(entries) == 1, nil
}

func installStudioPreviewBundle(output, candidate string) (err error) {
	previous := filepath.Join(filepath.Dir(candidate), "previous")
	if err = os.Rename(output, previous); err != nil {
		return err
	}
	defer func() {
		if err != nil {
			if restoreErr := os.Rename(previous, output); restoreErr != nil {
				err = errors.Join(err, fmt.Errorf("%w (original at %s): %w", errPreviewRestore, previous, restoreErr))
			}
		}
	}()
	carry, err := studioPreviewCollection(previous)
	if err != nil {
		return err
	}
	if carry {
		name := generation.StringCollectionName
		if err = os.Link(filepath.Join(previous, name), filepath.Join(candidate, name)); err != nil {
			return err
		}
	}
	return os.Rename(candidate, output)
}

func previewLog(route, reason string, started time.Time, workers int) {
	cwd, _ := os.Getwd()
	entry := struct {
		Time, Project, Route, Reason string
		Milliseconds                 int64
		ParseWorkers                 int `json:",omitempty"`
	}{time.Now().Format(time.RFC3339Nano), filepath.Base(cwd), route, reason, time.Since(started).Milliseconds(), workers}
	dir, err := os.UserCacheDir()
	if err != nil {
		return
	}
	dir = filepath.Join(dir, "craftland-fccompile-cache")
	if err := os.MkdirAll(dir, 0755); err != nil {
		return
	}
	f, err := os.OpenFile(filepath.Join(dir, "phase310-preview.jsonl"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		return
	}
	defer f.Close()
	line, err := json.Marshal(entry)
	if err == nil {
		_, _ = io.WriteString(f, string(line)+"\n")
	}
}
