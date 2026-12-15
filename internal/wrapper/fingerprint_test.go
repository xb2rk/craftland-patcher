package wrapper

import (
	"craftland/internal/generation"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeTestFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func goodSymbolJSON(suffix string) string {
	return `{"NameSpace":{"Name":"NS"},"FileSpaces":[],"reg":"` +
		registrationIDPrefix + suffix + `"}` + "\n"
}

// makeGoodEgen writes a minimal good editorGen: symbol with the given
// registration suffix plus one .fcc stream.
func makeGoodEgen(t *testing.T, dir, suffix string) {
	t.Helper()
	writeTestFile(t, filepath.Join(dir, editorGenSymbolName), goodSymbolJSON(suffix))
	writeTestFile(t, filepath.Join(dir, "stream.fcc"), "egen-stream-v1\n")
}

func TestNormalizeSymbolBytes(t *testing.T) {
	in := []byte(`{"a":"` + registrationIDPrefix + `abc123XYZ","b":"` + registrationIDPrefix + `zzz"}`)
	want := `{"a":"` + registrationIDPrefix + `X","b":"` + registrationIDPrefix + `X"}`
	if got := string(generation.NormalizeSymbolBytes(in)); got != want {
		t.Fatalf("normalize = %q\nwant      %q", got, want)
	}
	// Cross-session invariance: symbols differing only in the minted
	// suffix normalize equal (the property caches rely on).
	a := []byte(`x` + registrationIDPrefix + `111AAA` + `y`)
	b := []byte(`x` + registrationIDPrefix + `222BBB` + `y`)
	if string(generation.NormalizeSymbolBytes(a)) != string(generation.NormalizeSymbolBytes(b)) {
		t.Fatal("suffix-only difference must normalize away")
	}
	if normalizedSymbolHash(a) != normalizedSymbolHash(b) {
		t.Fatal("normalizedSymbolHash must be suffix-invariant")
	}
	// Suffix consumption stops at non-alphanumerics (v1: '_' stops).
	in2 := []byte(registrationIDPrefix + "ab12_cd")
	want2 := registrationIDPrefix + "X_cd"
	if got := string(generation.NormalizeSymbolBytes(in2)); got != want2 {
		t.Fatalf("underscore boundary: got %q want %q", got, want2)
	}
	// No prefix: unchanged.
	plain := []byte("hello world")
	if string(generation.NormalizeSymbolBytes(plain)) != "hello world" {
		t.Fatal("no-prefix input must be unchanged")
	}
	// Prefix with empty suffix still canonicalizes to prefix+X.
	in3 := []byte(registrationIDPrefix + `":"v"`)
	want3 := registrationIDPrefix + `X":"v"`
	if got := string(generation.NormalizeSymbolBytes(in3)); got != want3 {
		t.Fatalf("empty suffix: got %q want %q", got, want3)
	}
}

func TestEgenFingerprintFCCOnly(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, "b.fcc"), "two")
	writeTestFile(t, filepath.Join(dir, "a.fcc"), "one")
	writeTestFile(t, filepath.Join(dir, "note.txt"), "ignored")
	writeTestFile(t, filepath.Join(dir, editorGenSymbolName), "ignored too")
	fp1 := generation.EgenFingerprint(dir)
	if fp1 == "" {
		t.Fatal("generation.EgenFingerprint of populated dir must be non-empty")
	}
	if fp1 != generation.EgenFingerprint(dir) {
		t.Fatal("generation.EgenFingerprint must be deterministic")
	}
	// Non-.fcc changes do not affect it.
	writeTestFile(t, filepath.Join(dir, "note.txt"), "changed")
	writeTestFile(t, filepath.Join(dir, editorGenSymbolName), "changed symbol")
	if got := generation.EgenFingerprint(dir); got != fp1 {
		t.Fatal(".txt/symbol changes must not affect generation.EgenFingerprint (.fcc only)")
	}
	// .fcc content change does, name matters too.
	writeTestFile(t, filepath.Join(dir, "a.fcc"), "one!")
	if got := generation.EgenFingerprint(dir); got == fp1 {
		t.Fatal(".fcc content change must change generation.EgenFingerprint")
	}
	if got := generation.EgenFingerprint(filepath.Join(dir, "missing")); got != "" {
		t.Fatalf("missing dir fingerprint = %q, want empty", got)
	}
}

func TestRegFingerprintPathSetAndSymbol(t *testing.T) {
	cwd := t.TempDir()
	egen := filepath.Join(cwd, "Temp", "UGCLanguage", "editorGen")
	makeGoodEgen(t, egen, "AAA111")
	writeTestFile(t, filepath.Join(cwd, "Assets", "A.prefab"), "p")
	writeTestFile(t, filepath.Join(cwd, "Assets", "sub", "B.ui"), "u")
	writeTestFile(t, filepath.Join(cwd, "Assets", "C.txt"), "not registrable")

	base := generation.RegFingerprint(cwd, egen)
	if base == "" || base != generation.RegFingerprint(cwd, egen) {
		t.Fatal("generation.RegFingerprint must be non-empty and deterministic")
	}
	// Suffix-only change (new editor session): stable hash unchanged.
	writeTestFile(t, filepath.Join(egen, editorGenSymbolName), goodSymbolJSON("BBB222"))
	if got := generation.RegFingerprint(cwd, egen); got != base {
		t.Fatal("registration suffix change (same stable hash) must not change generation.RegFingerprint")
	}
	// Content change of a registrable file does NOT change it (path-set
	// semantics): rename/add does.
	writeTestFile(t, filepath.Join(cwd, "Assets", "A.prefab"), "p-modified")
	if got := generation.RegFingerprint(cwd, egen); got != base {
		t.Fatal("registrable content change must not change generation.RegFingerprint (path-set only)")
	}
	writeTestFile(t, filepath.Join(cwd, "Assets", "D.scene"), "s")
	if got := generation.RegFingerprint(cwd, egen); got == base {
		t.Fatal("adding a registrable file must change generation.RegFingerprint")
	}
	// Non-registrable files are irrelevant.
	writeTestFile(t, filepath.Join(cwd, "Assets", "E.txt"), "t")
	before := generation.RegFingerprint(cwd, egen)
	writeTestFile(t, filepath.Join(cwd, "Assets", "E.txt"), "t-modified")
	if got := generation.RegFingerprint(cwd, egen); got != before {
		t.Fatal("non-registrable file changes must not affect generation.RegFingerprint")
	}
}

func TestComputeKeyDeterminism(t *testing.T) {
	cwd := t.TempDir()
	hashes := map[string]string{"Assets/A.fcg": "h1", "Assets/B.fcg": "h2"}
	args := []string{"-i", "Assets", "-o", "compiled"}
	k1 := generation.ComputeKey(cwd, args, hashes)
	k2 := generation.ComputeKey(cwd, args, map[string]string{"Assets/B.fcg": "h2", "Assets/A.fcg": "h1"})
	if k1 != k2 {
		t.Fatal("generation.ComputeKey must not depend on map iteration order")
	}
	if k := generation.ComputeKey(cwd, args, map[string]string{"Assets/A.fcg": "h1", "Assets/B.fcg": "CHANGED"}); k == k1 {
		t.Fatal("generation.ComputeKey must change when an input hash changes")
	}
	if k := generation.ComputeKey(cwd, []string{"-i", "Assets", "-o", "other"}, hashes); k == k1 {
		t.Fatal("generation.ComputeKey must change when args change")
	}
	// NUL-joined args: ["ab"] vs ["a","b"] must differ.
	if generation.ComputeKey(cwd, []string{"ab"}, hashes) == generation.ComputeKey(cwd, []string{"a", "b"}, hashes) {
		t.Fatal("generation.ComputeKey args join must be unambiguous (NUL separator)")
	}
	if len(k1) != 64 {
		t.Fatalf("generation.ComputeKey hex length = %d, want 64", len(k1))
	}
}

func TestCompilerHashOf(t *testing.T) {
	if got := generation.CompilerHashOf(""); got != "" {
		t.Fatalf("empty path hash = %q, want empty", got)
	}
	p := filepath.Join(t.TempDir(), "fake.exe")
	if got := generation.CompilerHashOf(p); got != "" {
		t.Fatalf("missing file hash = %q, want empty", got)
	}
	writeTestFile(t, p, "compiler-v1")
	h1 := generation.CompilerHashOf(p)
	if h1 == "" || h1 != generation.CompilerHashOf(p) {
		t.Fatal("generation.CompilerHashOf must be stable for unchanged file")
	}
	writeTestFile(t, p, "compiler-v2-longer")
	if h2 := generation.CompilerHashOf(p); h2 == "" || h2 == h1 {
		t.Fatal("generation.CompilerHashOf must change when the binary changes")
	}
}

func TestRegistrationRemapPairTable(t *testing.T) {
	base := t.TempDir()
	mk := func(name, suffix string) string {
		d := filepath.Join(base, name)
		if suffix == "\x00missing" {
			return d // no symbol file at all
		}
		writeTestFile(t, filepath.Join(d, editorGenSymbolName), goodSymbolJSON(suffix))
		return d
	}
	cases := []struct {
		name        string
		old, new    string
		wantRemap   bool
		wantBlocked bool
	}{
		{"equal", mk("o1", "AAA111"), mk("n1", "AAA111"), false, false},
		{"diff same length", mk("o2", "AAA111"), mk("n2", "BBB222"), true, false},
		{"diff diff length", mk("o3", "AAA111"), mk("n3", "BB"), false, true},
		{"old missing", mk("o4", "\x00missing"), mk("n4", "BBB222"), false, false},
		{"new missing", mk("o5", "AAA111"), mk("n5", "\x00missing"), false, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, _, remap, blocked := generation.RegistrationRemapPair(tc.old, tc.new)
			if remap != tc.wantRemap || blocked != tc.wantBlocked {
				t.Fatalf("remap=%v blocked=%v, want remap=%v blocked=%v",
					remap, blocked, tc.wantRemap, tc.wantBlocked)
			}
			if blocked != registrationRemapBlocked(tc.old, tc.new) {
				t.Fatal("registrationRemapBlocked disagrees with pair")
			}
		})
	}
	// suffix extraction sanity
	if s := generation.RegistrationSuffix(mk("ox", "AbC-1_2")); s != "AbC-1_2" {
		t.Fatalf("generation.RegistrationSuffix = %q, want AbC-1_2", s)
	}
	if !strings.HasPrefix(generation.RegistrationIDOf(mk("oy", "ZZ")), registrationIDPrefix) {
		t.Fatal("generation.RegistrationIDOf must carry the prefix")
	}
}

// Test-local copies of production-removed helpers: the assertions that
// exercised them now pin the successor APIs directly, but these two
// helpers remain the clearest expression of the invariant under test.
func normalizedSymbolHash(data []byte) string {
	sh := sha256.Sum256(generation.NormalizeSymbolBytes(data))
	return hex.EncodeToString(sh[:])
}

func registrationRemapBlocked(oldEgenDir, newEgenDir string) bool {
	_, _, _, blocked := generation.RegistrationRemapPair(oldEgenDir, newEgenDir)
	return blocked
}
