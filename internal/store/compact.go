// Package store owns the on-disk snapshot layout: compact slot paths,
// the uncompressed graphs.zip archive backend, and byte-remapping tree
// copies. It is deliberately free of generation/registry knowledge —
// callers pass archive identity (key + ArchiveSHA) and a meta-key
// lookup callback — so it can be exercised without a compiler fixture.
//
// Backend choice (2026-12-15 benchmark on two real PVZ snapshots,
// 292 blobs / ~20MB): compact-zip materializes in ~1.1-1.3s like a
// directory copy, verifies the whole archive in ~25ms (5x faster than
// hashing 292 files), and stores one file per snapshot. A
// content-addressed blob store measured only 10.4% cross-snapshot
// dedup and 0% within one snapshot (compiler output is not
// byte-stable across compiles), so CAS is not worth its GC/locking
// complexity here. Hardlink materialization (~0.28s) is faster but
// only safe with break-before-write discipline and same-volume
// trees; the default stays copy.
package store

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const (
	BlobArchive        = "graphs.zip"
	CompiledDirName    = "compiled"
	EditorGenDirName   = "editorGen"
	ScriptManifestName = "ScriptManifest.json"
)

// CopyRemap carries a registration-ID byte replacement applied only to
// destination copies, never to cached snapshots. Count accumulates the
// number of replaced occurrences.
type CopyRemap struct {
	OldID string
	NewID string
	Count int
}

// RemapIDInBytes replaces all occurrences of oldID with newID in b.
func RemapIDInBytes(b []byte, oldID, newID string) ([]byte, int) {
	n := bytes.Count(b, []byte(oldID))
	if n == 0 {
		return b, 0
	}
	return bytes.ReplaceAll(b, []byte(oldID), []byte(newID)), n
}

// CopyTreeDir copies a tree byte-for-byte.
func CopyTreeDir(src, dst string) error {
	return CopyTreeWithRemap(src, dst, nil)
}

// CopyTreeWithRemap copies a tree, applying the remap substitutions to
// destination bytes only. Only the destination receives substitutions;
// a cached snapshot is never mutated through it.
func CopyTreeWithRemap(src, dst string, remap *CopyRemap) error {
	return filepath.WalkDir(src, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		// WalkDir has already created the parent before visiting this file.
		var count int
		if remap != nil {
			data, count = RemapIDInBytes(data, remap.OldID, remap.NewID)
		}
		if err := os.WriteFile(target, data, 0o644); err != nil {
			return err
		}
		if remap != nil {
			remap.Count += count
		}
		return nil
	})
}

// ClearCompiledDir removes stale outputs from the editor's compiled
// dir before serving a snapshot, so blobs from older generations
// cannot leak into this run. Guarded to dirs named compiled that look
// like compiler output (contain manifestName).
func ClearCompiledDir(dir, manifestName string) {
	if filepath.Base(dir) != CompiledDirName {
		return
	}
	if _, err := os.Stat(filepath.Join(dir, manifestName)); err != nil {
		return
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		_ = os.RemoveAll(filepath.Join(dir, e.Name()))
	}
}

// RemapIDInDir byte-replaces oldID with newID in every file under dir
// that contains it; returns the total number of replacements.
func RemapIDInDir(dir, oldID, newID string) int {
	total := 0
	_ = filepath.WalkDir(dir, func(p string, e os.DirEntry, err error) error {
		if err != nil || e.IsDir() {
			return nil
		}
		data, err2 := os.ReadFile(p)
		if err2 != nil {
			return nil
		}
		if out, n := RemapIDInBytes(data, oldID, newID); n > 0 {
			if os.WriteFile(p, out, 0o644) == nil {
				total += n
			}
		}
		return nil
	})
	return total
}

// CompactPath resolves a snapshot directory for key: the first free
// s-<slot> directory, or the slot already holding that key. Only the
// folder is shortened; full input identity stays in the metadata. A
// prefix collision never grants a hit or overwrites another snapshot:
// callers re-validate the full key from meta before serving.
func CompactPath(root, key string, keyOf func(dir string) (string, bool)) string {
	if b, err := hex.DecodeString(key); err != nil || len(b) != 32 {
		return filepath.Join(root, key)
	}
	var free string
	for _, suffix := range CompactSlots(key) {
		dir := filepath.Join(root, "s-"+suffix)
		if _, err := os.Lstat(dir); os.IsNotExist(err) {
			if free == "" {
				free = dir
			}
			continue
		}
		if k, ok := keyOf(dir); ok && k == key {
			return dir
		}
	}
	if free != "" {
		return free
	}
	return filepath.Join(root, key)
}

// CompactSlots returns the three slot suffixes for a 64-hex-char key.
// Short or malformed keys yield nil (CompactPath pre-validates, so a
// nil result here means a caller bypassed it; never panic).
func CompactSlots(key string) []string {
	if len(key) < 48 {
		return nil
	}
	return []string{key[:24], key[24:48], key[40:]}
}

// SnapshotPath resolves the compact slot for key. Pre-C4 full-key
// directories are no longer resolved: a stale legacy cache misses
// here and full-compiles (fail closed).
func SnapshotPath(root, key string, keyOf func(dir string) (string, bool)) string {
	return CompactPath(root, key, keyOf)
}

// PackCompiled packs the staged compiled payload into graphs.zip
// (Store method: byte-identical payloads, no compression) and returns
// the archive digest bound to key. The staged compiled dir keeps only
// ScriptManifest.json afterwards, mirroring the legacy layout stub.
func PackCompiled(stage, key string) (string, error) {
	dir := filepath.Join(stage, CompiledDirName)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", err
	}
	f, err := os.Create(filepath.Join(stage, BlobArchive))
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	fmt.Fprintln(h, key)
	w := zip.NewWriter(io.MultiWriter(f, h))
	for _, e := range entries {
		if !e.Type().IsRegular() {
			return "", fmt.Errorf("unexpected compiled entry %q", e.Name())
		}
		b, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			return "", err
		}
		dst, err := w.CreateHeader(&zip.FileHeader{Name: e.Name(), Method: zip.Store})
		if err != nil {
			return "", err
		}
		if _, err = dst.Write(b); err != nil {
			return "", err
		}
	}
	if err = w.Close(); err != nil {
		return "", err
	}
	if err = f.Close(); err != nil {
		return "", err
	}
	for _, e := range entries {
		if e.Name() != ScriptManifestName {
			if err = os.Remove(filepath.Join(dir, e.Name())); err != nil {
				return "", err
			}
		}
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// UnpackCompiled verifies the archive digest (key-bound SHA-256 over
// the zip bytes), rejects hostile members before writing anything,
// then materializes the payload into dst with optional remap.
func UnpackCompiled(src, dst, archiveSHA, key string, remap *CopyRemap) error {
	f, err := os.Open(filepath.Join(src, BlobArchive))
	if err != nil {
		return err
	}
	defer f.Close()
	h := sha256.New()
	fmt.Fprintln(h, key)
	n, err := io.Copy(h, f)
	if err != nil {
		return err
	}
	if hex.EncodeToString(h.Sum(nil)) != archiveSHA {
		return fmt.Errorf("snapshot checksum mismatch")
	}
	z, err := zip.NewReader(f, n)
	if err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, e := range z.File {
		name := e.Name
		k := strings.ToLower(name)
		if !filepath.IsLocal(name) || filepath.Base(name) != name || strings.ContainsAny(name, "/\\:") || strings.TrimRight(name, " .") != name || seen[k] || e.Method != zip.Store || e.UncompressedSize64 > uint64(n) || !e.Mode().IsRegular() {
			return fmt.Errorf("invalid compiled archive member %q", name)
		}
		seen[k] = true
	}
	if !seen[strings.ToLower(ScriptManifestName)] {
		return fmt.Errorf("missing archived manifest")
	}
	if err = os.MkdirAll(dst, 0755); err != nil {
		return err
	}
	for _, e := range z.File {
		r, err := e.Open()
		if err != nil {
			return err
		}
		b, err := io.ReadAll(r)
		r.Close()
		if err != nil {
			return err
		}
		if remap != nil {
			var count int
			b, count = RemapIDInBytes(b, remap.OldID, remap.NewID)
			remap.Count += count
		}
		if err = os.WriteFile(filepath.Join(dst, e.Name), b, 0644); err != nil {
			return err
		}
	}
	return nil
}

// ExpandPrevious materializes a snapshot into a short-lived workspace
// with original leaf names (isolated merge consumes original names):
// metadata files are copied, editorGen is copied whole, and the
// compiled payload is unpacked without remap. The caller owns the
// returned directory.
func ExpandPrevious(dir, archiveSHA, key string) (string, error) {
	tmp, err := os.MkdirTemp(filepath.Dir(dir), ".view-")
	if err != nil {
		return "", err
	}
	complete := false
	defer func() {
		if !complete {
			_ = os.RemoveAll(tmp)
		}
	}()
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", err
	}
	for _, e := range entries {
		if e.Name() == CompiledDirName || e.Name() == BlobArchive {
			continue
		}
		src, dst := filepath.Join(dir, e.Name()), filepath.Join(tmp, e.Name())
		if e.IsDir() {
			if e.Name() == EditorGenDirName {
				if err = CopyTreeDir(src, dst); err != nil {
					return "", err
				}
			}
			continue
		}
		if !e.Type().IsRegular() {
			return "", fmt.Errorf("invalid metadata")
		}
		b, err := os.ReadFile(src)
		if err != nil {
			return "", err
		}
		if err = os.WriteFile(dst, b, 0600); err != nil {
			return "", err
		}
	}
	if err = UnpackCompiled(dir, filepath.Join(tmp, CompiledDirName), archiveSHA, key, nil); err != nil {
		return "", err
	}
	complete = true
	return tmp, nil
}
