package wrapper

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const blobArchive = "graphs.zip"

// Only the folder is shortened. Full input identity stays in the metadata.
// A prefix collision never grants a hit or overwrites the other snapshot.
func compactPath(root, key string) string {
	if b, err := hex.DecodeString(key); err != nil || len(b) != 32 {
		return filepath.Join(root, key)
	}
	var free string
	for _, suffix := range compactSlots(key) {
		dir := filepath.Join(root, "s-"+suffix)
		if _, err := os.Lstat(dir); os.IsNotExist(err) {
			if free == "" {
				free = dir
			}
			continue
		}
		if m, ok := loadMeta(dir); ok && m.Key == key {
			return dir
		}
	}
	if free != "" {
		return free
	}
	return filepath.Join(root, key)
}
func compactSlots(key string) []string { return []string{key[:24], key[24:48], key[40:]} }
func snapshotPath(root, key string) string {
	dir := compactPath(root, key)
	if m, ok := loadMeta(dir); ok && m.Key == key {
		return dir
	}
	legacy := filepath.Join(root, key)
	if m, ok := loadMeta(legacy); ok && m.Key == key {
		return legacy
	}
	return dir
}

// ZIP Store keeps byte-identical compiler payloads without compression.
// Its central directory is our GraphID index, independent of filesystem paths.
func packCompiled(stage, key string) (string, error) {
	dir := filepath.Join(stage, compiledDirName)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", err
	}
	f, err := os.Create(filepath.Join(stage, blobArchive))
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
		if e.Name() != scriptManifestName {
			if err = os.Remove(filepath.Join(dir, e.Name())); err != nil {
				return "", err
			}
		}
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func unpackCompiled(src, dst string, m Meta, remap *copyRemap) error {
	f, err := os.Open(filepath.Join(src, blobArchive))
	if err != nil {
		return err
	}
	defer f.Close()
	h := sha256.New()
	fmt.Fprintln(h, m.Key)
	n, err := io.Copy(h, f)
	if err != nil {
		return err
	}
	if hex.EncodeToString(h.Sum(nil)) != m.ArchiveSHA {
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
	if !seen[strings.ToLower(scriptManifestName)] {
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
			b, count = remapIDInBytes(b, remap.oldID, remap.newID)
			remap.count += count
		}
		if err = os.WriteFile(filepath.Join(dst, e.Name), b, 0644); err != nil {
			return err
		}
	}
	return nil
}

// Isolated merge still consumes original names in a short-lived workspace.
func expandPrevious(dir string, m Meta) (string, error) {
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
		if e.Name() == compiledDirName || e.Name() == blobArchive {
			continue
		}
		src, dst := filepath.Join(dir, e.Name()), filepath.Join(tmp, e.Name())
		if e.IsDir() {
			if e.Name() == editorGenDirName {
				if err = copyTreeDir(src, dst); err != nil {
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
	if err = unpackCompiled(dir, filepath.Join(tmp, compiledDirName), m, nil); err != nil {
		return "", err
	}
	complete = true
	return tmp, nil
}

func migrateLegacy(in *GateInput) {
	dst := compactPath(in.CacheRoot, in.Key)
	if dst == in.CacheDir {
		return
	}
	m := in.Meta
	m.fullCompile = m.GraphSeal != ""
	out, e1 := os.ReadFile(filepath.Join(in.CacheDir, snapshotStdoutName))
	errOut, e2 := os.ReadFile(filepath.Join(in.CacheDir, snapshotStderrName))
	hashes := loadHashes(in.CacheDir)
	if e1 != nil || e2 != nil || len(hashes) == 0 {
		return
	}
	_ = storeSnapshotOnce(dst, m, hashes, in.SnapCompiled, in.SnapEgen, out, errOut, loadContractNorm(in.CacheDir))
}
