package main

import (
	"os"
	"path/filepath"
	"strings"
)

// discover: turn os.Args + cwd + exeDir into a validated Invocation, or
// a Delegate decision (data only -- discover never runs the compiler).
// Argument semantics are v1's exactly (see run() in v1 main.go):
// delegate tokens, value flags, allowed boolean flags, positional and
// unknown flags delegate untouched; a canonical invocation needs
// -i/-o/-e/-s values. The delegate behaviour is a data table
// (flagSpecs) so adding a flag is a one-line change, not a switch edit.

// Invocation is the validated result of parsing one spawn.
type Invocation struct {
	Args           []string
	Vals           map[string]string
	HasFlags       map[string]bool
	Delegate       bool
	DelegateReason string // "delegate-token:-h", "missing-value:-i", "unknown-flag:-x", "positional:foo", "missing-required:-s"
	Cwd            string
	ExeDir         string
	RealExe        string // primary when found or when neither exists; fallback when only it exists
	CompilerExe    string // sibling real compiler (hash identity), executor-independent
	RealExeFound   bool
	CacheRoot      string
	InDirs         []string
	OutAbs         string
	EgenAbs        string
}

// flagSpec is one row of the delegate/value/bool table.
type flagSpec struct {
	Name       string
	TakesValue bool
	BoolFlag   bool // allowed bare flag, recorded in HasFlags
	Delegate   bool // presence delegates untouched to the real compiler
}

// flagSpecs is the delegate table as data. Ordering of checks in
// discover(): Delegate first, then TakesValue, then BoolFlag.
var flagSpecs = []flagSpec{
	{"-h", false, false, true},
	{"--help", false, false, true},
	{"-help", false, false, true},
	{"-ver", false, false, true},
	{"-i", true, false, false},
	{"-o", true, false, false},
	{"-e", true, false, false},
	{"-s", true, false, false},
	{"-bnd", true, false, false},
	{"-c", false, true, false},
	{"-agent", true, false, true},
	{"-session", true, false, true},
	{"-elog", false, false, true},
	{"-d", false, true, false},
	{"-g", false, true, false},
	{"-k", false, true, false},
	{"-m", false, true, false},
	{"-beta", false, true, false},
}

var flagSpecByName = buildFlagSpecIndex()

func buildFlagSpecIndex() map[string]flagSpec {
	m := make(map[string]flagSpec, len(flagSpecs))
	for _, s := range flagSpecs {
		m[s.Name] = s
	}
	return m
}

// valueFlags mirrors v1's inline map exactly (including the
// "-elog": false quirk: -elog delegates via the token check before the
// value-flag branch is ever reached). Kept as data for parity checks;
// discover() parses from flagSpecs, which encodes the same decisions.
var valueFlags = map[string]bool{
	"-i": true, "-o": true, "-e": true, "-s": true,
	"-bnd": true, "-c": false, "-agent": true, "-session": true, "-elog": false,
}

// delegateTokens are the bare tokens that delegate immediately (v1).
var delegateTokens = map[string]bool{
	"-h": true, "--help": true, "-help": true, "-ver": true,
	"-agent": true, "-session": true, "-elog": true,
}

// boolFlags are the allowed bare flags recorded in HasFlags (v1).
var boolFlags = map[string]bool{
	"-d": true, "-g": true, "-k": true, "-m": true, "-beta": true,
}

// executorOverride (ldflags -X main.executorOverride=<path>) redirects
// execution to an alternate binary (shadow-parity soak: chain v1 as
// executor). Empty = sibling resolution as in production. Hashing
// identity always uses the sibling compiler (CompilerExe), never
// the override, so soak decisions compare like-for-like with v1.
var executorOverride string

// resolveRealExe is the single real-exe resolver (v1 had two: one in
// run(), one in serve.go realExePath). Returns (primary, true) when
// fccompile_external.real.exe exists beside the wrapper, (fallback,
// true) when only fccompile.exe exists, and (primary, false) when
// neither exists (primary named so the missing-compiler error matches
// v1's message).
func resolveRealExe(exeDir string) (string, bool) {
	if executorOverride != "" {
		p := executorOverride
		if !filepath.IsAbs(p) {
			p = filepath.Join(exeDir, p)
		}
		if _, err := os.Stat(p); err == nil {
			return p, true
		}
		return filepath.Join(exeDir, realExePrimaryName), false
	}
	primary := filepath.Join(exeDir, realExePrimaryName)
	if _, err := os.Stat(primary); err == nil {
		return primary, true
	}
	fallback := filepath.Join(exeDir, realExeFallbackName)
	if _, err := os.Stat(fallback); err == nil {
		return fallback, true
	}
	return primary, false
}

// realExePath locates the real compiler beside this wrapper executable
// (v1 serve.go signature, kept for call-site compatibility).
func realExePath() string {
	exePath, _ := os.Executable()
	return siblingCompilerPath(filepath.Dir(exePath))
}

// siblingCompilerPath returns the hash-identity compiler beside the
// wrapper: primary when it exists, else fallback when it exists, else
// primary (named so missing-compiler errors match). Executor overrides
// deliberately do not affect this path.
func siblingCompilerPath(exeDir string) string {
	primary := filepath.Join(exeDir, realExePrimaryName)
	if _, err := os.Stat(primary); err == nil {
		return primary
	}
	fallback := filepath.Join(exeDir, realExeFallbackName)
	if _, err := os.Stat(fallback); err == nil {
		return fallback
	}
	return primary
}

// resolveCacheRoot mirrors v1 exactly: FCC_CACHE_DIR when absolute,
// else UserCacheDir/craftland-fccompile-cache, else <exeDir>/.fc-cache.
func resolveCacheRoot(exeDir string) string {
	cacheRoot := filepath.Join(exeDir, cacheFallbackDirName)
	if cd := os.Getenv(envCacheDir); filepath.IsAbs(cd) {
		return cd
	} else if d, err := os.UserCacheDir(); err == nil && d != "" {
		return filepath.Join(d, cacheDirName)
	}
	return cacheRoot
}

// discover parses args into an Invocation. It has no side effects
// beyond stat-ing for the real exe (read-only).
func discover(args []string, cwd, exeDir string) Invocation {
	inv := Invocation{
		Args:      append([]string(nil), args...),
		Vals:      map[string]string{},
		HasFlags:  map[string]bool{},
		Cwd:       cwd,
		ExeDir:    exeDir,
		CacheRoot: resolveCacheRoot(exeDir),
	}
	inv.RealExe, inv.RealExeFound = resolveRealExe(exeDir)
	inv.CompilerExe = siblingCompilerPath(exeDir)

	delegate := false
	reason := ""
	for i := 0; i < len(args); i++ {
		a := args[i]
		spec, known := flagSpecByName[a]
		if known && spec.Delegate {
			delegate = true
			reason = "delegate-token:" + a
			break
		}
		if known && spec.TakesValue {
			if i+1 >= len(args) {
				delegate = true
				reason = "missing-value:" + a
				break
			}
			inv.Vals[a] = args[i+1]
			inv.HasFlags[a] = true
			i++
			continue
		}
		if strings.HasPrefix(a, "-") {
			if known && spec.BoolFlag {
				inv.HasFlags[a] = true
				continue
			}
			delegate = true
			reason = "unknown-flag:" + a
			break
		}
		delegate = true
		reason = "positional:" + a
		break
	}
	if !delegate {
		for _, req := range []string{"-i", "-o", "-e", "-s"} {
			if inv.Vals[req] == "" {
				delegate = true
				reason = "missing-required:" + req
				break
			}
		}
	}
	inv.Delegate = delegate
	inv.DelegateReason = reason
	if v := inv.Vals["-i"]; v != "" {
		inv.InDirs = strings.Split(v, ";")
	}
	if v := inv.Vals["-o"]; v != "" {
		inv.OutAbs = filepath.Join(cwd, filepath.FromSlash(v))
	}
	if v := inv.Vals["-e"]; v != "" {
		inv.EgenAbs = filepath.Join(cwd, filepath.FromSlash(v))
	}
	return inv
}

// parseInvocation is an alias for discover.
func parseInvocation(args []string, cwd, exeDir string) Invocation {
	return discover(args, cwd, exeDir)
}

// discoverCurrent parses the live process arguments.
func discoverCurrent() Invocation {
	cwd, _ := os.Getwd()
	exePath, _ := os.Executable()
	return discover(os.Args[1:], cwd, filepath.Dir(exePath))
}
