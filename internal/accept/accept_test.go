package accept

import (
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func writeBytes(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func appendVarint(dst []byte, v uint64) []byte {
	var tmp [binary.MaxVarintLen64]byte
	n := binary.PutUvarint(tmp[:], v)
	return append(dst, tmp[:n]...)
}

func feFileBytes(t *testing.T, suffix string, occurrences int) []byte {
	t.Helper()
	var body bytes.Buffer
	zw := gzip.NewWriter(&body)
	payload := strings.Repeat("x "+Marker+suffix+" y ", occurrences)
	if _, err := zw.Write([]byte(payload)); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	out := appendVarint(nil, 8)
	out = appendVarint(out, 16)
	out = appendVarint(out, 18)
	out = appendVarint(out, uint64(body.Len()))
	out = append(out, body.Bytes()...)
	return out
}

func makeProject(t *testing.T, symbolSuffix, compiledSuffix, feSuffix string) string {
	t.Helper()
	project := t.TempDir()
	writeBytes(t, filepath.Join(project, "Temp", "UGCLanguage", "editorGen", "EditorGenSymbol.json"),
		[]byte(`{"k":"`+Marker+symbolSuffix+`"}`))
	writeBytes(t, filepath.Join(project, "Temp", "UGCLanguage", "compiled", "blob1"),
		[]byte("blob "+Marker+compiledSuffix+" blob"))
	writeBytes(t, filepath.Join(project, "Temp", "Debug", "FEUserLevelData.bytes"),
		feFileBytes(t, feSuffix, 2))
	return project
}

func TestCheckSuffixesMatchMismatchInconclusive(t *testing.T) {
	var out bytes.Buffer
	project := makeProject(t, "abc123", "abc123", "abc123")
	verdict, code := CheckSuffixes(project, &out)
	if verdict != "MATCH" || code != 0 {
		t.Fatalf("all-agree: verdict=%s code=%d out=\n%s", verdict, code, out.String())
	}

	out.Reset()
	project = makeProject(t, "abc123", "xyz999", "abc123")
	verdict, code = CheckSuffixes(project, &out)
	if verdict != "MISMATCH" || code != 1 {
		t.Fatalf("compiled differs: verdict=%s code=%d out=\n%s", verdict, code, out.String())
	}

	out.Reset()
	project = t.TempDir()
	verdict, code = CheckSuffixes(project, &out)
	if verdict != "INCONCLUSIVE" || code != 1 {
		t.Fatalf("empty project: verdict=%s code=%d out=\n%s", verdict, code, out.String())
	}
}

func TestAnalyseLogText(t *testing.T) {
	text := "Send UpdateResourceByData x Send UpdateResourceByData\n[tier3] ok\nFailed to read cache here\n"
	counts, examples := AnalyseLogText(text)
	if counts["Send UpdateResourceByData"] != 2 || counts["[tier3]"] != 1 || counts["Failed to read cache"] != 1 {
		t.Fatalf("counts = %v", counts)
	}
	if examples["[tier3]"] != "[tier3] ok" {
		t.Fatalf("examples = %v", examples)
	}
	if _, ok := examples["Send UpdateResourceByData"]; ok {
		t.Fatal("volumetric pattern must not be exemplified")
	}
}

func makePackagesProject(t *testing.T) string {
	t.Helper()
	project := t.TempDir()
	writeBytes(t, filepath.Join(project, "Cache", "packages", "pkgA", "a.pck"), []byte("payload-a"))
	writeBytes(t, filepath.Join(project, "Cache", "packages", "pkgA", "a.pck.fp.json"), []byte("{}"))
	writeBytes(t, filepath.Join(project, "Cache", "packages", "pkgB", "b.pck"), []byte("payload-b"))
	writeBytes(t, filepath.Join(project, "Cache", "Atlas", "atlas1.pck"), []byte("atlas"))
	writeBytes(t, filepath.Join(project, "Cache", "Atlas", "atlas1.pck.fp.json"), []byte("{}"))
	writeBytes(t, filepath.Join(project, "Cache", "Atlas", "notes.txt"), []byte("not inventoried by default"))
	// Deterministic mtimes for stable snapshot/compare.
	mtime := time.Date(2026, 12, 11, 4, 25, 56, 0, time.UTC)
	_ = filepath.WalkDir(project, func(path string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			_ = os.Chtimes(path, mtime, mtime)
		}
		return nil
	})
	return project
}

func TestPackagesSnapshotAndCompare(t *testing.T) {
	project := makePackagesProject(t)
	snapPath := filepath.Join(t.TempDir(), "snap.json")
	var out, errOut bytes.Buffer
	code := RunPackages(PackagesOptions{Project: project, SnapshotPath: snapPath, Out: &out, ErrOut: &errOut})
	if code != 0 {
		t.Fatalf("snapshot code=%d out=%s err=%s", code, out.String(), errOut.String())
	}
	if !strings.Contains(out.String(), "SNAPSHOT files=5") {
		t.Fatalf("snapshot summary wrong:\n%s", out.String())
	}
	if !strings.Contains(out.String(), "packages payload without sidecar: 1/2") {
		t.Fatalf("sidecar stats wrong:\n%s", out.String())
	}

	out.Reset()
	code = RunPackages(PackagesOptions{Project: project, ComparePath: snapPath, Out: &out, ErrOut: &errOut})
	if code != 0 || !strings.Contains(out.String(), "SUMMARY unchanged=5 changed=0 added=0 deleted=0") {
		t.Fatalf("clean compare code=%d out=\n%s", code, out.String())
	}

	// Mutate one payload (content + mtime), add one file, delete one.
	writeBytes(t, filepath.Join(project, "Cache", "packages", "pkgB", "b.pck"), []byte("payload-b-changed"))
	writeBytes(t, filepath.Join(project, "Cache", "packages", "pkgC", "c.pck"), []byte("new"))
	if err := os.Remove(filepath.Join(project, "Cache", "Atlas", "atlas1.pck.fp.json")); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	code = RunPackages(PackagesOptions{Project: project, ComparePath: snapPath, Out: &out, ErrOut: &errOut})
	if code != 1 {
		t.Fatalf("dirty compare code=%d, want 1; out=\n%s", code, out.String())
	}
	for _, want := range []string{"CHANGED Cache/packages/pkgB/b.pck", "ADDED Cache/packages/pkgC/c.pck", "DELETED Cache/Atlas/atlas1.pck.fp.json", "SUMMARY unchanged=3 changed=1 added=1 deleted=1"} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("compare output missing %q:\n%s", want, out.String())
		}
	}
}

func TestGenerateCowTestSynthetic(t *testing.T) {
	chunk := strings.Join([]string{
		"function St(e){return 0!==(e&8)}",
		"function Mt(e,t){return 0}",
		"function At(e,t){}",
		"class Dt{static split(e){const __chunkArr=[];return i.i.EntityDataChunk.decode(e)}}",
	}, "\n")
	dir := t.TempDir()
	chunkPath := filepath.Join(dir, "common~E.js")
	outPath := filepath.Join(dir, "cow-test.mjs")
	writeBytes(t, chunkPath, []byte(chunk))
	var out bytes.Buffer
	if err := GenerateCowTest(chunkPath, outPath, &out); err != nil {
		t.Fatal(err)
	}
	generated, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	text := string(generated)
	for _, want := range []string{"function St(", "class Dt{", "__chunkArr", "COW TEST PASS", "splitStock"} {
		if !strings.Contains(text, want) {
			t.Fatalf("generated cow test missing %q", want)
		}
	}
	// Missing Dt marker must error, not write a partial test silently.
	badChunk := filepath.Join(dir, "bad.js")
	writeBytes(t, badChunk, []byte("function St(e){}\n"))
	if err := GenerateCowTest(badChunk, filepath.Join(dir, "bad.mjs"), &bytes.Buffer{}); err == nil {
		t.Fatal("missing Dt must error")
	}
}

func TestPackagesErrors(t *testing.T) {
	var errOut bytes.Buffer
	code := RunPackages(PackagesOptions{Project: filepath.Join(t.TempDir(), "nope"), SnapshotPath: "x.json", Out: &bytes.Buffer{}, ErrOut: &errOut})
	if code != 2 {
		t.Fatalf("missing project code=%d want 2", code)
	}
	empty := t.TempDir()
	code = RunPackages(PackagesOptions{Project: empty, SnapshotPath: filepath.Join(t.TempDir(), "s.json"), Out: &bytes.Buffer{}, ErrOut: &errOut})
	if code != 2 {
		t.Fatalf("no cache scopes code=%d want 2", code)
	}
	code = RunPackages(PackagesOptions{Project: makePackagesProject(t), ComparePath: filepath.Join(t.TempDir(), "missing.json"), Out: &bytes.Buffer{}, ErrOut: &errOut})
	if code != 2 {
		t.Fatalf("missing baseline code=%d want 2", code)
	}
}
