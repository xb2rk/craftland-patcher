package wrapper

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestClassifyCC12Delta(t *testing.T) {
	cases := []struct {
		name string
		cur  map[string]string
		prev map[string]string
		want string
	}{
		{"none", map[string]string{"A.fcg": "1"}, map[string]string{"A.fcg": "1"}, "none"},
		{"meta only", map[string]string{"A.fcg": "1", "A.meta": "2"}, map[string]string{"A.fcg": "1", "A.meta": "1"}, "meta-only"},
		{"body candidate", map[string]string{"A.fcg": "2"}, map[string]string{"A.fcg": "1"}, "body-candidate"},
		{"body plus meta", map[string]string{"A.fcg": "2", "A.meta": "9"}, map[string]string{"A.fcg": "1", "A.meta": "1"}, "body-candidate"},
		{"graph add", map[string]string{"A.fcg": "1", "B.fcg": "1"}, map[string]string{"A.fcg": "1"}, "graph-add"},
		{"fcc interface risk", map[string]string{"A.fcc": "2"}, map[string]string{"A.fcc": "1"}, "interface-risk"},
		{"fcgt interface risk", map[string]string{"A.fcgt": "2"}, map[string]string{"A.fcgt": "1"}, "interface-risk"},
		{"deletion interface risk", map[string]string{}, map[string]string{"A.fcg": "1"}, "interface-risk"},
		{"fcc beats graph add", map[string]string{"A.fcc": "2", "B.fcg": "1"}, map[string]string{"A.fcc": "1"}, "interface-risk"},
		{"unknown ext", map[string]string{"A.txt": "2"}, map[string]string{"A.txt": "1"}, "other-risk"},
		{"case insensitive fcg", map[string]string{"A.FCG": "2"}, map[string]string{"A.FCG": "1"}, "body-candidate"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			d := classifyCC12Delta(c.cur, c.prev)
			if d.Kind != c.want {
				t.Fatalf("kind = %q, want %q (delta %+v)", d.Kind, c.want, d)
			}
		})
	}

	d := classifyCC12Delta(
		map[string]string{"Assets/B.fcg": "2", "Assets/A.fcg": "2", "Assets/C.fcg": "1"},
		map[string]string{"Assets/B.fcg": "1", "Assets/A.fcg": "1"})
	if len(d.ChangedFCG) != 3 || d.ChangedFCG[0] != "Assets/A.fcg" || d.ChangedFCG[2] != "Assets/C.fcg" {
		t.Fatalf("ChangedFCG = %v", d.ChangedFCG)
	}
	if d.FCG != 3 || d.Modified != 2 || d.Added != 1 {
		t.Fatalf("counts = %+v", d)
	}
}

func TestLexFCGSpansAndErrors(t *testing.T) {
	src := "func Foo(x int) // hi\r\n  return \"a\\\"b\" + 0x1F;\r\n/* multi\nline */ y?.z"
	toks, err := lexFCG([]byte(src))
	if err != nil {
		t.Fatalf("lex err: %v", err)
	}
	byText := map[string]lexToken{}
	for _, tok := range toks {
		byText[tok.Text] = tok
	}
	foo := byText["Foo"]
	if foo.Kind != lexIdent || foo.Start != 5 || foo.Line != 1 || foo.Col != 6 {
		t.Fatalf("Foo token = %+v", foo)
	}
	s := byText[`"a\"b"`]
	if s.Kind != lexString || s.Line != 2 {
		t.Fatalf("string token = %+v", s)
	}
	if n := byText["0x1F"]; n.Kind != lexNumber {
		t.Fatalf("hex token = %+v", n)
	}
	// The block comment opens on line 3 and swallows one newline,
	// so the following ident lands on line 4.
	if c := byText["/* multi\nline */"]; c.Kind != lexComment || c.Line != 3 {
		t.Fatalf("block comment token = %+v", c)
	}
	if y := byText["y"]; y.Line != 4 {
		t.Fatalf("after block comment line = %+v, want line 4", y)
	}
	if toks[len(toks)-1].Kind != lexEOF {
		t.Fatalf("last token = %+v", toks[len(toks)-1])
	}
	// Spans must slice back to Text.
	for _, tok := range toks {
		if tok.Kind != lexEOF && src[tok.Start:tok.End] != tok.Text {
			t.Fatalf("span mismatch for %q: got %q", tok.Text, src[tok.Start:tok.End])
		}
	}

	if _, err := lexFCG([]byte(`"unterminated`)); err == nil {
		t.Fatal("unterminated string must error")
	}
	if _, err := lexFCG([]byte("/* unterminated")); err == nil {
		t.Fatal("unterminated block comment must error")
	}
}

// The trial's core assertion: digests are worker-count invariant.
func TestLexProbeWorkerInvariant(t *testing.T) {
	dir := t.TempDir()
	var paths []string
	for i := 0; i < 24; i++ {
		body := fmt.Sprintf("component C%d { func M%d() { return %d + \"s%d\"; } } // trail%d\n", i, i, i, i, i)
		p := filepath.Join(dir, fmt.Sprintf("F%02d.fcg", i))
		writeTestFile(t, p, body)
		paths = append(paths, p)
	}
	// One lex-error file: errors must also be worker-invariant.
	bad := filepath.Join(dir, "Bad.fcg")
	writeTestFile(t, bad, `"open`)
	paths = append(paths, bad)

	base := lexProbeFiles(paths, 1)
	if base.Errs != 1 {
		t.Fatalf("seq errs = %d, toks digest %s", base.Errs, base.Digest)
	}
	for _, w := range []int{2, 4, 8} {
		got := lexProbeFiles(paths, w)
		if got.Digest != base.Digest || got.Errs != base.Errs {
			t.Fatalf("workers=%d digest=%s errs=%d, want %s/%d", w, got.Digest, got.Errs, base.Digest, base.Errs)
		}
		t.Logf("workers=%d ms(par)=%d ms(seq)=%d files=%d", w, got.Ms, base.Ms, got.Files)
	}
}

// Trial attach: route identical with/without env; trial fields only
// when enabled; lex probe matches sequential on a real changed file.
func TestCC12TrialAttachShadowOnly(t *testing.T) {
	root := t.TempDir()
	prevDir := filepath.Join(root, "prev")
	writeTestFile(t, filepath.Join(prevDir, snapshotHashesName), `{"Assets/A.fcg":"old"}`)
	writeTestFile(t, filepath.Join(root, "Assets", "A.fcg"), "func A() { return 1; }\n")
	inv := Invocation{Cwd: root}
	in := &GateInput{Hashes: map[string]string{"Assets/A.fcg": "new"}}
	passDec := Decision{Pass: true, Path: "hit"}

	t.Setenv(cc12TrialEnv, "0")
	off := classifyPreflight(inv, in, passDec, prevDir, true, false)
	if off.Trial != nil {
		t.Fatalf("env off: Trial = %+v, want nil", off.Trial)
	}

	t.Setenv(cc12TrialEnv, "1")
	on := classifyPreflight(inv, in, passDec, prevDir, true, false)
	if on.Route != off.Route || on.Reason != off.Reason {
		t.Fatalf("route changed by trial: on=%+v off=%+v", on, off)
	}
	if on.Trial == nil {
		t.Fatal("env on: Trial nil")
	}
	tr := on.Trial
	if tr.DeltaKind != "body-candidate" || tr.LexFiles != 1 || !tr.LexMatch || tr.LexErrs != 0 {
		t.Fatalf("trial = %+v", tr)
	}
	if tr.LexWorkers != 4 {
		t.Fatalf("default workers = %d, want 4", tr.LexWorkers)
	}

	// Missing file degrades to a counted lex error, never a failure.
	in2 := &GateInput{Hashes: map[string]string{"Assets/Missing.fcg": "new"}}
	res := runCC12Trial(inv, in2, prevDir)
	if res.LexErrs != 1 || res.LexFiles != 1 {
		t.Fatalf("missing-file trial = %+v", res)
	}

	// Record stamping: trial fields present only via applyCC12Trial.
	rec := applyCC12Trial(ShadowV2Record{Key: "k"}, on)
	if rec.PlannerDeltaKind != "body-candidate" || rec.PlannerLexMatch != "match" {
		t.Fatalf("record trial fields = %+v", rec)
	}
	recOff := applyCC12Trial(ShadowV2Record{}, off)
	if recOff.PlannerDeltaKind != "" || recOff.PlannerLexMatch != "" {
		t.Fatalf("off record leaked trial fields: %+v", recOff)
	}
}

func TestCC12WorkersClamp(t *testing.T) {
	for env, want := range map[string]int{"": 4, "1": 1, "8": 8, "999": 16, "abc": 4, "0": 4, "-2": 4} {
		if got := cc12Workers(env); got != want {
			t.Fatalf("cc12Workers(%q) = %d, want %d", env, got, want)
		}
	}
	if !cc12TrialEnabled("1") || cc12TrialEnabled("0") || cc12TrialEnabled("") || cc12TrialEnabled("true") {
		t.Fatal("trial env must be exactly \"1\"")
	}
}

func TestLexStdlibImportsStayLocal(t *testing.T) {
	src, err := os.ReadFile("cc12lex.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, banned := range []string{"craftland/internal/generation", "net/http"} {
		if strings.Contains(string(src), banned) {
			t.Fatalf("cc12lex.go must stay dependency-free, found %q", banned)
		}
	}
}
