// Package spawn runs one canonical fccompile spawn without the
// editor, in a staging copy, ported from
// scripts/headless_spawn.py. The source project and the live install
// are never written; A/B measurements (e.g. parallel iso) run here.
package spawn

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"craftland/internal/pathutil"
	"craftland/internal/release"
	"craftland/internal/runtimecfg"
)

// SpawnArgs is the exact canonical editor spawn shape.
var SpawnArgs = []string{
	"-i", "Assets",
	"-o", `Temp\UGCLanguage\compiled`,
	"-e", `Temp\UGCLanguage\editorGen`,
	"-s", `Temp\UGCLanguage\editorGen\EditorGenSymbol.json`,
	"-g",
	"-bnd", "-----------boundary-----------",
	"-d",
}

// DefaultStageDir is the default staging root.
func DefaultStageDir() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "AppData", "Local", "Temp", "opencode", "headless-spawn")
}

// Options configures one spawn run.
type Options struct {
	Root       string // repo root (for go build)
	Project    string // source project (read-only)
	Mode       string // serve|shadow|off (baked)
	Compiler   string // real|fake
	Settings   runtimecfg.Options
	ReuseStage bool
	StageDir   string
	Out        io.Writer
	ErrOut     io.Writer
	// BuildWrapper and RunProcess are injectable for tests; nil uses
	// the real `go build` / process execution.
	BuildWrapper func(destExe, mode string) error
	RunProcess   func(wrapperExe, projDir string, env []string) (int, error)
}

func studioRealCompiler() (string, error) {
	rel := filepath.Join(release.StudioDir(), "resources", "LocalData", "Utilities", "UGCLanguage", "release")
	for _, name := range []string{"fccompile_external.real.exe", "fccompile_external.exe"} {
		cand := filepath.Join(rel, name)
		if _, err := os.Stat(cand); err == nil {
			return cand, nil
		}
	}
	return "", fmt.Errorf("real compiler not found under %s", rel)
}

func copyTree(src, dst string) error {
	return filepath.WalkDir(src, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, rerr := filepath.Rel(src, path)
		if rerr != nil {
			return rerr
		}
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		return pathutil.CopyPreserve(path, target)
	})
}

func stageProject(src, stageRoot string, reuse bool, out io.Writer) (string, error) {
	proj := filepath.Join(stageRoot, "proj")
	if reuse {
		if info, err := os.Stat(filepath.Join(proj, "Assets")); err == nil && info.IsDir() {
			fmt.Fprintf(out, "reusing staged project: %s\n", proj)
			return proj, nil
		}
	}
	if _, err := os.Stat(proj); err == nil {
		if err := os.RemoveAll(proj); err != nil {
			return "", err
		}
	}
	if err := os.MkdirAll(proj, 0o755); err != nil {
		return "", err
	}
	for _, name := range []string{"Assets", "Libraries"} {
		s := filepath.Join(src, name)
		if info, err := os.Stat(s); err != nil || !info.IsDir() {
			return "", fmt.Errorf("required project subdir missing: %s", s)
		}
		fmt.Fprintf(out, "copying %s ...\n", name)
		if err := copyTree(s, filepath.Join(proj, name)); err != nil {
			return "", err
		}
	}
	if cfg := filepath.Join(src, "fcconfig.json"); fileExists(cfg) {
		dst := filepath.Join(proj, "fcconfig.json")
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return "", err
		}
		if err := pathutil.CopyPreserve(cfg, dst); err != nil {
			return "", err
		}
	}
	// The editor-generated fcconfig carries the absolute CorePath the
	// compiler resolves StdLibrary.fcc through; without it the staged
	// compiler falls back to <proj>/StdLibrary.fcc and dies (P0 run).
	ugcCfg := filepath.Join(src, "Temp", "UGCLanguage", "fcconfig.json")
	if fileExists(ugcCfg) {
		ugcDst := filepath.Join(proj, "Temp", "UGCLanguage", "fcconfig.json")
		if err := os.MkdirAll(filepath.Dir(ugcDst), 0o755); err != nil {
			return "", err
		}
		if err := pathutil.CopyPreserve(ugcCfg, ugcDst); err != nil {
			return "", err
		}
	}
	egenSrc := filepath.Join(src, "Temp", "UGCLanguage", "editorGen")
	egenDst := filepath.Join(proj, "Temp", "UGCLanguage", "editorGen")
	if info, err := os.Stat(egenSrc); err == nil && info.IsDir() {
		fmt.Fprintln(out, "copying editorGen snapshot (read-only source) ...")
		if err := copyTree(egenSrc, egenDst); err != nil {
			return "", err
		}
	} else {
		if err := os.MkdirAll(egenDst, 0o755); err != nil {
			return "", err
		}
	}
	if err := os.MkdirAll(filepath.Join(proj, "Temp", "UGCLanguage", "compiled"), 0o755); err != nil {
		return "", err
	}
	return proj, nil
}

func fileExists(p string) bool {
	info, err := os.Stat(p)
	return err == nil && !info.IsDir()
}

func realBuildWrapper(root string) func(destExe, mode string) error {
	return func(destExe, mode string) error {
		ldflags := "-s -w -X main.wrapperVersion=2.0.0"
		if mode != "off" {
			ldflags += fmt.Sprintf(" -X main.defaultWrapperMode=%s", mode)
		}
		cmd := exec.Command("go", "build", "-trimpath", "-ldflags", ldflags, "-o", destExe, "./cmd/fcwrap")
		cmd.Dir = root
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("go build failed: %w", err)
		}
		return nil
	}
}

// Run executes one staged spawn and returns the spawned process exit
// code (Python SystemExit errors are reported as code 1 with the
// message on ErrOut, matching the CLI contract).
func Run(opts Options) int {
	out := opts.Out
	if out == nil {
		out = io.Discard
	}
	errOut := opts.ErrOut
	if errOut == nil {
		errOut = io.Discard
	}
	fail := func(format string, args ...any) int {
		fmt.Fprintf(errOut, format+"\n", args...)
		return 1
	}
	src, err := filepath.Abs(opts.Project)
	if err != nil {
		return fail("%v", err)
	}
	stageRoot := opts.StageDir
	if stageRoot == "" {
		stageRoot = DefaultStageDir()
	}
	home, _ := os.UserHomeDir()
	liveGuard := pathutil.Resolve(filepath.Join(home, "AppData", "Local", "Programs", "Craftland Studio"))
	if isInsideOrEqual(pathutil.Resolve(src), liveGuard) || isInsideOrEqual(pathutil.Resolve(stageRoot), liveGuard) {
		return fail("refusing to stage from the live install dir")
	}
	if err := os.MkdirAll(stageRoot, 0o755); err != nil {
		return fail("%v", err)
	}
	proj, err := stageProject(src, stageRoot, opts.ReuseStage, out)
	if err != nil {
		return fail("%v", err)
	}
	stageBin := filepath.Join(stageRoot, "stage")
	if err := os.MkdirAll(stageBin, 0o755); err != nil {
		return fail("%v", err)
	}
	wrapperExe := filepath.Join(stageBin, "fccompile_external.exe")
	buildWrapper := opts.BuildWrapper
	if buildWrapper == nil {
		buildWrapper = realBuildWrapper(opts.Root)
	}
	fmt.Fprintf(out, "building wrapper (mode=%s) -> %s\n", opts.Mode, wrapperExe)
	if err := buildWrapper(wrapperExe, opts.Mode); err != nil {
		return fail("%v", err)
	}

	if opts.Compiler == "real" {
		realSrc, err := studioRealCompiler()
		if err != nil {
			return fail("%v", err)
		}
		realSHA, err := release.SHA256File(realSrc)
		if err != nil {
			return fail("%v", err)
		}
		wrapperSHA, err := release.SHA256File(wrapperExe)
		if err != nil {
			return fail("%v", err)
		}
		if realSHA == wrapperSHA {
			return fail("resolved 'real' compiler is the wrapper itself; park fccompile_external.real.exe first")
		}
		realDst := filepath.Join(stageBin, "fccompile_external.real.exe")
		if err := os.MkdirAll(filepath.Dir(realDst), 0o755); err != nil {
			return fail("%v", err)
		}
		if err := pathutil.CopyPreserve(realSrc, realDst); err != nil {
			return fail("%v", err)
		}
		fmt.Fprintf(out, "staged real compiler: %s sha256=%s...\n", filepath.Base(realSrc), realSHA[:12])
		// The genuine compiler resolves core .fcc libraries relative
		// to its own exe dir; stage the same core set beside the exes.
		corePath := resolveCorePath(src)
		if corePath != "" {
			if info, err := os.Stat(corePath); err == nil && info.IsDir() {
				copied := 0
				entries, _ := os.ReadDir(corePath)
				names := []string{}
				for _, e := range entries {
					if !e.IsDir() {
						names = append(names, e.Name())
					}
				}
				sort.Strings(names)
				for _, name := range names {
					ext := strings.ToLower(filepath.Ext(name))
					if ext == ".fcc" || ext == ".json" || ext == ".bytes" {
						dst := filepath.Join(stageBin, name)
						if err := os.MkdirAll(filepath.Dir(dst), 0o755); err == nil {
							if err := pathutil.CopyPreserve(filepath.Join(corePath, name), dst); err == nil {
								copied++
							}
						}
					}
				}
				fmt.Fprintf(out, "staged %d core file(s) from CorePath=%s\n", copied, corePath)
			} else {
				fmt.Fprintln(out, "warning: CorePath not resolvable; core staging skipped")
			}
		} else {
			fmt.Fprintln(out, "warning: CorePath not resolvable; core staging skipped")
		}
	} else {
		// Build in the private stage so a stale executable in the checkout
		// cannot affect a scenario. Go caches unchanged build inputs.
		fakeExe, err := filepath.Abs(filepath.Join(stageBin, "fccompile_external.real.exe"))
		if err != nil {
			return fail("%v", err)
		}
		cmd := exec.Command("go", "build", "-o", fakeExe, "./cmd/fakefc")
		cmd.Dir = opts.Root
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		if err := cmd.Run(); err != nil {
			return fail("fake-compiler build failed")
		}
		fmt.Fprintln(out, "staged fake compiler")
	}

	cache := filepath.Join(stageRoot, "cache")
	if err := os.MkdirAll(cache, 0o755); err != nil {
		return fail("%v", err)
	}
	if err := opts.Settings.Validate(); err != nil {
		return fail("%v", err)
	}
	enabled, workers := opts.Settings.Resolve(false, runtimecfg.MaxWorkers)
	env := []string{}
	for _, kv := range os.Environ() {
		key, _, _ := strings.Cut(kv, "=")
		switch strings.ToUpper(key) {
		case "FCC_WRAPPER_V2", "FCC_CACHE_DIR", runtimecfg.ParallelEnv, runtimecfg.WorkersEnv:
			continue
		}
		env = append(env, kv)
	}
	env = append(env, "FCC_CACHE_DIR="+cache)
	mode := "0"
	if enabled {
		mode = "1"
	}
	env = append(env, runtimecfg.ParallelEnv+"="+mode, fmt.Sprintf("%s=%d", runtimecfg.WorkersEnv, workers))
	fmt.Fprintf(out, "spawn (mode=%s parallel=%v workers=%d compiler=%s): %s %s\n",
		opts.Mode, enabled, workers, opts.Compiler, filepath.Base(wrapperExe), strings.Join(SpawnArgs, " "))

	runProcess := opts.RunProcess
	if runProcess == nil {
		runProcess = func(exe, dir string, env []string) (int, error) {
			cmd := exec.Command(exe, SpawnArgs...)
			cmd.Dir = dir
			cmd.Env = env
			cmd.Stdout = os.Stdout
			cmd.Stderr = os.Stderr
			cmd.Stdin = os.Stdin
			if err := cmd.Run(); err != nil {
				if ee, ok := err.(*exec.ExitError); ok {
					return ee.ExitCode(), nil
				}
				return 1, err
			}
			return 0, nil
		}
	}
	t0 := time.Now()
	code, err := runProcess(wrapperExe, proj, env)
	wall := time.Since(t0)
	if err != nil {
		return fail("spawn failed to run: %v", err)
	}
	fmt.Fprintf(out, "exit=%d wall=%.1fs\n", code, wall.Seconds())
	for _, logName := range []string{"shadow-log.jsonl", "shadow-v2.jsonl"} {
		logPath := filepath.Join(cache, logName)
		data, err := os.ReadFile(logPath)
		if err != nil {
			continue
		}
		lines := strings.Split(strings.TrimRight(string(data), "\n"), "\n")
		fmt.Fprintf(out, "--- %s (last record) ---\n", logName)
		if len(lines) > 0 {
			last := lines[len(lines)-1]
			if runes := []rune(last); len(runes) > 600 {
				last = string(runes[:600])
			}
			fmt.Fprintln(out, last)
		}
	}
	return code
}

func resolveCorePath(src string) string {
	for _, cfgName := range []string{filepath.Join("Temp", "UGCLanguage", "fcconfig.json"), "fcconfig.json"} {
		cfgFile := filepath.Join(src, cfgName)
		data, err := os.ReadFile(cfgFile)
		if err != nil {
			continue
		}
		var cfg struct {
			CorePath string `json:"CorePath"`
		}
		if err := json.Unmarshal(data, &cfg); err == nil && cfg.CorePath != "" {
			return cfg.CorePath
		}
	}
	return ""
}

func isInsideOrEqual(path, parent string) bool {
	rel, err := filepath.Rel(parent, path)
	if err != nil {
		return false
	}
	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)))
}
