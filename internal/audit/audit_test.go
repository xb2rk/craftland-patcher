package audit

import (
	"archive/zip"
	"bytes"
	"compress/gzip"
	"crypto/sha1"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"craftland/internal/compwire"
)

func writeZip(t *testing.T, path string, members map[string][]byte, manifest []byte) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	zw := zip.NewWriter(f)
	defer zw.Close()
	w, err := zw.Create("manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write(manifest); err != nil {
		t.Fatal(err)
	}
	for name, data := range members {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(data); err != nil {
			t.Fatal(err)
		}
	}
}

func TestAuditZipPackage(t *testing.T) {
	dir := t.TempDir()
	zipPath := filepath.Join(dir, "fixture.zip")
	name := "packages/example/Client"
	data := []byte("sample")
	sum := sha1.Sum(data)
	record := map[string]any{
		"path": name, "sha1": base64.StdEncoding.EncodeToString(sum[:]), "size": len(data),
	}
	manifest, _ := json.Marshal(map[string]any{"filelist": []any{record}})

	good := map[string]bool{"example": true}
	writeZip(t, zipPath, map[string][]byte{name: data}, manifest)
	var out bytes.Buffer
	if err := AuditZip(zipPath, good, &out); err != nil {
		t.Fatalf("good zip must pass: %v", err)
	}
	if err := AuditZip(zipPath, map[string]bool{"missing": true}, &out); err == nil || !strings.Contains(err.Error(), "missing package") {
		t.Fatalf("missing package must fail: %v", err)
	}
	for _, actual := range [][]byte{[]byte("broken"), []byte("GameApp.fc-u7.wasm")} {
		writeZip(t, zipPath, map[string][]byte{name: actual}, manifest)
		err := AuditZip(zipPath, good, &out)
		if err == nil || !(strings.Contains(err.Error(), "mismatch") || strings.Contains(err.Error(), "unexpected profiler")) {
			t.Fatalf("actual %q must fail size/hash or marker check, got %v", actual, err)
		}
	}
}

func writeGzip(t *testing.T, value []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	if _, err := zw.Write(value); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestAuditRejectsDiagnosticProject(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "UI-PROBE-DO-NOT-PUBLISH.txt"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	err := Audit(dir, "", "", &out)
	if err == nil || !strings.Contains(err.Error(), "Diagnostic project copy") {
		t.Fatalf("diagnostic project must be rejected, got %v", err)
	}
}

func TestLevelEnvelope(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "FEUserLevelData.bytes")
	for _, value := range [][]byte{[]byte("level"), []byte("fc_ms_createHud")} {
		payload := writeGzip(t, value)
		raw := []byte{8, 16, 18, byte(len(payload))}
		raw = append(raw, payload...)
		if err := os.WriteFile(path, raw, 0o644); err != nil {
			t.Fatal(err)
		}
		got, err := Level(path)
		if string(value) == "level" {
			if err != nil || !bytes.HasSuffix(got, value) {
				t.Fatalf("level envelope = %v err %v", got, err)
			}
			// Truncated-envelope detection is exercised on the benign
			// payload only: a marker payload can trip the raw-bytes
			// marker scan first depending on how the gzip encoder
			// happened to store the deflate stream.
			truncated := raw[:len(raw)-1]
			if err := os.WriteFile(path, truncated, 0o644); err != nil {
				t.Fatal(err)
			}
			// A truncated payload field is dropped by the shared wire
			// parser, so the envelope fails as empty rather than with
			// the former hand-rolled walker's "truncated" text; the
			// safety property (corrupt envelope never audits clean)
			// is unchanged.
			if _, err := Level(path); err == nil {
				t.Fatalf("truncated envelope must fail")
			}
		} else if err == nil || !strings.Contains(err.Error(), "unexpected profiler") {
			t.Fatalf("marker payload must fail, got %v", err)
		}
	}
}

func TestLevelEnvelopeRejectsMalformed(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "FEUserLevelData.bytes")
	payload := writeGzip(t, []byte("level"))
	field2 := compwire.RawField{Num: 2, Wire: 2, Data: payload}
	cases := []struct {
		name    string
		fields  []compwire.RawField
		wantErr string
	}{
		{"unsupported wire 5", []compwire.RawField{{Num: 3, Wire: 5, Data: []byte{1, 2, 3, 4}}}, "unsupported envelope"},
		{"field zero", []compwire.RawField{{Num: 0, Wire: 0, Var: 1}}, "unsupported envelope"},
		{"duplicate payload", []compwire.RawField{field2, field2}, "duplicate level payload"},
		{"payload not gzip", []compwire.RawField{{Num: 2, Wire: 2, Data: []byte("not-gzip")}}, ""},
	}
	for _, tc := range cases {
		if err := os.WriteFile(path, compwire.EncodeFields(tc.fields), 0o644); err != nil {
			t.Fatal(err)
		}
		_, err := Level(path)
		if err == nil {
			t.Fatalf("%s: malformed envelope must fail", tc.name)
		}
		if tc.wantErr != "" && !strings.Contains(err.Error(), tc.wantErr) {
			t.Fatalf("%s: got %v, want substring %q", tc.name, err, tc.wantErr)
		}
	}
}
