package wrapper

import (
	"archive/zip"
	"bytes"
	"craftland/internal/store"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

type zipMember struct {
	name   string
	method uint16
	body   string
}

// unpackCompiled must reject hostile archives before writing anything:
// traversal names, subdirectories, case-duplicate entries, non-Store
// methods, a missing manifest, and truncated streams (even with a
// recomputed ArchiveSHA, the zip structure itself must fail).
func TestCompactHostileArchive(t *testing.T) {
	build := func(t *testing.T, members []zipMember) (src string, meta Meta, zipBytes []byte) {
		t.Helper()
		var buf bytes.Buffer
		zw := zip.NewWriter(&buf)
		for _, m := range members {
			h := &zip.FileHeader{Name: m.name, Method: m.method}
			w, err := zw.CreateHeader(h)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := w.Write([]byte(m.body)); err != nil {
				t.Fatal(err)
			}
		}
		if err := zw.Close(); err != nil {
			t.Fatal(err)
		}
		zipBytes = buf.Bytes()
		src = t.TempDir()
		if err := os.WriteFile(filepath.Join(src, store.BlobArchive), zipBytes, 0o644); err != nil {
			t.Fatal(err)
		}
		h := sha256.New()
		fmt.Fprintln(h, "hostile-key")
		h.Write(zipBytes)
		return src, Meta{Key: "hostile-key", ArchiveSHA: hex.EncodeToString(h.Sum(nil))}, zipBytes
	}
	manifest := zipMember{scriptManifestName, zip.Store, "{}"}
	cases := []struct {
		name    string
		members []zipMember
	}{
		{"traversal member", []zipMember{manifest, {"../evil", zip.Store, "x"}}},
		{"subdir member", []zipMember{manifest, {"sub/file", zip.Store, "x"}}},
		{"case duplicate manifest", []zipMember{manifest, {"scriptmanifest.json", zip.Store, "{}"}}},
		{"deflate method", []zipMember{manifest, {"a.fccb", zip.Deflate, "x"}}},
		{"missing manifest", []zipMember{{"a.fccb", zip.Store, "x"}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			src, meta, _ := build(t, tc.members)
			dst := filepath.Join(t.TempDir(), "out")
			if err := unpackCompiled(src, dst, meta, nil); err == nil {
				t.Fatalf("hostile archive accepted: %s", tc.name)
			}
			if _, err := os.Stat(filepath.Join(filepath.Dir(dst), "evil")); !os.IsNotExist(err) {
				t.Fatal("traversal member escaped the destination")
			}
		})
	}
	t.Run("truncated with recomputed checksum", func(t *testing.T) {
		src, meta, zipBytes := build(t, []zipMember{manifest, {"a.fccb", zip.Store, "payload"}})
		truncated := zipBytes[:len(zipBytes)/2]
		if err := os.WriteFile(filepath.Join(src, store.BlobArchive), truncated, 0o644); err != nil {
			t.Fatal(err)
		}
		h := sha256.New()
		fmt.Fprintln(h, meta.Key)
		h.Write(truncated)
		meta.ArchiveSHA = hex.EncodeToString(h.Sum(nil))
		if err := unpackCompiled(src, filepath.Join(t.TempDir(), "out"), meta, nil); err == nil {
			t.Fatal("truncated archive accepted")
		}
	})
	t.Run("valid archive round-trips", func(t *testing.T) {
		src, meta, _ := build(t, []zipMember{manifest, {"a.fccb", zip.Store, "payload"}})
		dst := filepath.Join(t.TempDir(), "out")
		if err := unpackCompiled(src, dst, meta, nil); err != nil {
			t.Fatal(err)
		}
		if b, err := os.ReadFile(filepath.Join(dst, "a.fccb")); err != nil || string(b) != "payload" {
			t.Fatalf("payload = %q err=%v", b, err)
		}
	})
}
