package cli

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"craftland/internal/asar"
)

// nodeCheck runs `node --check` on every .js leaf in the set.
func nodeCheck(leaves map[string][]byte, label string) error {
	var jsPaths []string
	for p := range leaves {
		if strings.HasSuffix(p, ".js") {
			jsPaths = append(jsPaths, p)
		}
	}
	sort.Strings(jsPaths)
	if len(jsPaths) == 0 {
		fmt.Printf("node --check (%s): no JS leaves to check\n", label)
		return nil
	}
	node, err := exec.LookPath("node")
	if err != nil {
		return fmt.Errorf("node not found on PATH; cannot syntax-check patched leaves (pass --no-syntax-check to skip deliberately)")
	}
	td, err := os.MkdirTemp("", "asar-nodecheck-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(td)
	var failures []string
	for i, p := range jsPaths {
		fpath := filepath.Join(td, fmt.Sprintf("leaf%d.js", i))
		if err := os.WriteFile(fpath, leaves[p], 0o644); err != nil {
			return err
		}
		cmd := exec.Command(node, "--check", fpath)
		out, runErr := cmd.CombinedOutput()
		if runErr != nil {
			msg := strings.TrimSpace(string(out))
			if len(msg) > 600 {
				msg = msg[:600]
			}
			failures = append(failures, fmt.Sprintf("NODE --CHECK FAILED %s:\n%s", p, msg))
		}
	}
	if len(failures) > 0 {
		for _, f := range failures {
			fmt.Println(f)
		}
		return fmt.Errorf("node --check failed for %d patched leaf/leaves (%s)", len(failures), label)
	}
	fmt.Printf("node --check (%s): %d patched JS leaf/leaves OK\n", label, len(jsPaths))
	return nil
}

// atomicWriteAndVerify writes to a same-dir temp file, fsyncs, verifies
// the on-disk bytes leaf-by-leaf, then renames over the destination.
// Any failure leaves a previous destination untouched.
func atomicWriteAndVerify(outPath string, outBytes []byte, repls, blobs map[string][]byte, stockLeafCount int, syntaxCheck bool) error {
	dir := filepath.Dir(outPath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, "."+filepath.Base(outPath)+".tmp-*.partial")
	if err != nil {
		return err
	}
	tmpPath := f.Name()
	committed := false
	defer func() {
		f.Close()
		if !committed {
			os.Remove(tmpPath)
		}
	}()
	if _, err := f.Write(outBytes); err != nil {
		return err
	}
	if err := f.Sync(); err != nil {
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	disk, err := os.ReadFile(tmpPath)
	if err != nil {
		return err
	}
	parsed2, err := asar.Parse(disk)
	if err != nil {
		return fmt.Errorf("temp output does not reparse: %v", err)
	}
	blobs2, err := parsed2.ExtractBlobs(disk)
	if err != nil {
		return err
	}
	if len(parsed2.Leaves) != stockLeafCount {
		return fmt.Errorf("verify failed: leaf count %d != stock %d", len(parsed2.Leaves), stockLeafCount)
	}
	var mismatches []string
	for p := range parsed2.Leaves {
		want := repls[p]
		if want == nil {
			want = blobs[p]
		}
		if !bytes.Equal(blobs2[p], want) {
			mismatches = append(mismatches, p)
		}
	}
	fmt.Printf("verify leaves: %d mismatches: %d\n", len(parsed2.Leaves), len(mismatches))
	if len(mismatches) > 0 {
		for _, p := range mismatches[:min(10, len(mismatches))] {
			fmt.Println("MISMATCH leaf:", p)
		}
		return fmt.Errorf("verification failed (temp file, destination untouched)")
	}
	if syntaxCheck {
		patched := map[string][]byte{}
		for p := range repls {
			patched[p] = blobs2[p]
		}
		if err := nodeCheck(patched, "temp output"); err != nil {
			return err
		}
	}
	if err := os.Rename(tmpPath, outPath); err != nil {
		return err
	}
	committed = true
	// Best-effort directory fsync (not available on every platform).
	if d, err := os.Open(dir); err == nil {
		d.Sync()
		d.Close()
	}
	return nil
}

func extractPatched(root, outPath string, patchedPaths []string, repls map[string][]byte, extractedArg string) error {
	extracted := extractedArg
	if extracted == "" {
		extracted = filepath.Join(filepath.Dir(outPath), "extracted")
	}
	absExtracted, err := filepath.Abs(extracted)
	if err != nil {
		return err
	}
	absOut, _ := filepath.Abs(outPath)
	absRoot, _ := filepath.Abs(root)
	if absExtracted == absRoot || absExtracted == absOut || strings.HasPrefix(absOut, absExtracted+string(filepath.Separator)) {
		return fmt.Errorf("refusing to use unsafe --extracted-dir: %s", extracted)
	}
	if _, err := os.Stat(absExtracted); err == nil {
		if err := os.RemoveAll(absExtracted); err != nil {
			return err
		}
	}
	for _, p := range patchedPaths {
		outp := filepath.Join(absExtracted, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(outp), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(outp, repls[p], 0o644); err != nil {
			return err
		}
	}
	fmt.Printf("extracted patched files to: %s (%d files)\n", absExtracted, len(patchedPaths))
	return nil
}
