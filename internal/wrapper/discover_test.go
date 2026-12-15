package wrapper

import (
	"craftland/internal/generation"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func canonicalArgs() []string {
	return []string{"-i", "Assets", "-o", "compiled", "-e", "Temp/UGCLanguage/editorGen", "-s", "some-script"}
}

func TestDiscoverCanonical(t *testing.T) {
	cwd := t.TempDir()
	exeDir := t.TempDir()
	inv := discover(canonicalArgs(), cwd, exeDir)
	if inv.Delegate {
		t.Fatalf("canonical args delegated: %s", inv.DelegateReason)
	}
	if len(inv.InDirs) != 1 || inv.InDirs[0] != "Assets" {
		t.Fatalf("InDirs = %v", inv.InDirs)
	}
	wantOut := filepath.Join(cwd, "compiled")
	wantEgen := filepath.Join(cwd, "Temp", "UGCLanguage", "editorGen")
	if inv.OutAbs != wantOut {
		t.Fatalf("OutAbs = %q, want %q", inv.OutAbs, wantOut)
	}
	if inv.EgenAbs != wantEgen {
		t.Fatalf("EgenAbs = %q, want %q", inv.EgenAbs, wantEgen)
	}
	if inv.Vals["-s"] != "some-script" || !inv.HasFlags["-i"] {
		t.Fatalf("vals/hasFlags wrong: %v %v", inv.Vals, inv.HasFlags)
	}
}

func TestDiscoverDelegateTable(t *testing.T) {
	cwd := t.TempDir()
	exeDir := t.TempDir()
	canon := canonicalArgs()
	withExtra := func(extra ...string) []string {
		out := append([]string(nil), canon...)
		return append(out, extra...)
	}
	cases := []struct {
		name   string
		args   []string
		reason string // substring of DelegateReason; "" means must NOT delegate
	}{
		{"canonical", canon, ""},
		{"bool flags ok", withExtra("-d", "-g", "-k", "-m", "-beta"), ""},
		{"bnd value ok", withExtra("-bnd", "boundary"), ""},
		{"c bool ok", withExtra("-c"), ""},
		{"c following token delegates", withExtra("-c", "cfg.json"), "positional:cfg.json"},
		{"help token", []string{"-h"}, "delegate-token:-h"},
		{"help long", []string{"--help"}, "delegate-token:--help"},
		{"ver token", []string{"-ver"}, "delegate-token:-ver"},
		{"agent token", []string{"-agent", "x"}, "delegate-token:-agent"},
		{"session token", []string{"-session", "x"}, "delegate-token:-session"},
		{"elog token", []string{"-elog", "x"}, "delegate-token:-elog"},
		{"positional", append(canon, "foo"), "positional:foo"},
		{"unknown flag", withExtra("-zzz"), "unknown-flag:-zzz"},
		{"missing value at end", []string{"-i"}, "missing-value:-i"},
		{"missing required -s", []string{"-i", "Assets", "-o", "compiled", "-e", "Temp/UGCLanguage/editorGen"}, "missing-required:-s"},
		{"empty args", nil, "missing-required:-i"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			inv := discover(tc.args, cwd, exeDir)
			if tc.reason == "" {
				if inv.Delegate {
					t.Fatalf("delegated unexpectedly: %s", inv.DelegateReason)
				}
				return
			}
			if !inv.Delegate {
				t.Fatalf("expected delegate (%s), got canonical invocation", tc.reason)
			}
			if !strings.Contains(inv.DelegateReason, tc.reason) {
				t.Fatalf("DelegateReason = %q, want substring %q", inv.DelegateReason, tc.reason)
			}
		})
	}
}

func TestDiscoverValueFlagTableParity(t *testing.T) {
	// The flagSpec table must encode exactly v1's valueFlags map and
	// delegate/bool sets, or parity with v1 delegate decisions breaks.
	for name, wantVal := range valueFlags {
		spec, ok := flagSpecByName[name]
		if !ok {
			t.Fatalf("flagSpecs missing %s (valueFlags parity)", name)
		}
		if wantVal && !spec.TakesValue {
			t.Fatalf("%s: valueFlags says takes-value, flagSpecs disagrees", name)
		}
		if delegateTokens[name] && !spec.Delegate {
			t.Fatalf("%s: delegateTokens says delegate, flagSpecs disagrees", name)
		}
		if boolFlags[name] && !spec.BoolFlag {
			t.Fatalf("%s: boolFlags says bool, flagSpecs disagrees", name)
		}
	}
}

func TestResolveRealExe(t *testing.T) {
	exeDir := t.TempDir()
	if _, found := resolveRealExe(exeDir); found {
		t.Fatal("empty exeDir: must report not found")
	}
	fallback := filepath.Join(exeDir, realExeFallbackName)
	if err := os.WriteFile(fallback, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	p, found := resolveRealExe(exeDir)
	if !found || p != fallback {
		t.Fatalf("fallback only: got (%q,%v), want (%q,true)", p, found, fallback)
	}
	primary := filepath.Join(exeDir, realExePrimaryName)
	if err := os.WriteFile(primary, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	p, found = resolveRealExe(exeDir)
	if !found || p != primary {
		t.Fatalf("both present: got (%q,%v), want primary %q", p, found, primary)
	}
}

func TestProfiledSiblingCompiler(t *testing.T) {
	exeDir := t.TempDir()
	content := []byte("fake-real-compiler")
	seedPath := filepath.Join(exeDir, "seed.bin")
	writeTestFile(t, seedPath, string(content))
	sha := generation.CompilerHashOf(seedPath)
	if sha == "" {
		t.Fatal("hash of fixture failed")
	}
	name := "fccompile_external_" + sha[:8] + ".exe"
	path := filepath.Join(exeDir, name)
	if err := os.WriteFile(path, content, 0o644); err != nil {
		t.Fatal(err)
	}
	if got, ok := profiledSiblingCompiler(exeDir, map[string]bool{sha: true}); !ok || got != path {
		t.Fatalf("profiled sibling = (%q,%v), want (%q,true)", got, ok, path)
	}
	if _, ok := profiledSiblingCompiler(exeDir, map[string]bool{"0000000000000000000000000000000000000000000000000000000000000000": true}); ok {
		t.Fatal("unreviewed hash accepted")
	}
	if err := os.Rename(path, filepath.Join(exeDir, "fccompile_external_deadbeef.exe")); err != nil {
		t.Fatal(err)
	}
	if _, ok := profiledSiblingCompiler(exeDir, map[string]bool{sha: true}); ok {
		t.Fatal("suffix/hash mismatch accepted")
	}
}

func TestResolveCacheRootEnv(t *testing.T) {
	abs := t.TempDir()
	t.Setenv(envCacheDir, abs)
	if got := resolveCacheRoot(t.TempDir()); got != abs {
		t.Fatalf("absolute FCC_CACHE_DIR: got %q want %q", got, abs)
	}
	// Non-absolute env is ignored by v1 rules; result must fall back
	// to UserCacheDir-based root (or exeDir fallback), never the
	// relative value.
	t.Setenv(envCacheDir, filepath.Join("rel", "path"))
	got := resolveCacheRoot(t.TempDir())
	if !filepath.IsAbs(got) {
		t.Fatalf("non-absolute FCC_CACHE_DIR must be ignored, got %q", got)
	}
	if strings.Contains(got, "rel") {
		t.Fatalf("relative env leaked into cache root: %q", got)
	}
}

// TestDiscoverDashCBoolFlag: editor optimize compiles pass a bare -c;
// it must parse as a bool flag (canonical), never delegate.
func TestDiscoverDashCBoolFlag(t *testing.T) {
	dir := t.TempDir()
	exeDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(exeDir, realExePrimaryName), []byte("fake"), 0o644); err != nil {
		t.Fatal(err)
	}
	args := []string{"-i", "Assets", "-o", "Temp/UGCLanguage/compiled", "-e", "Temp/UGCLanguage/editorGen", "-s", "Temp/UGCLanguage/editorGen/EditorGenSymbol.json", "-g", "-bnd", "-----------boundary-----------", "-c"}
	inv := discover(args, dir, exeDir)
	if inv.Delegate {
		t.Fatalf("bare -c must not delegate: reason=%q", inv.DelegateReason)
	}
	if !inv.HasFlags["-c"] {
		t.Fatal("-c must be recorded as bool flag")
	}
	if inv.Vals["-bnd"] != "-----------boundary-----------" {
		t.Fatal("-bnd value must stay intact")
	}
}

// v1 flag tables, kept as test expectations for TestFlagSpecsParity.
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
