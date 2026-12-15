package isocompile

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"craftland/internal/generation"
)

// RootPrep is the undo token for PrepRoot: one staged root .fcc file.
type RootPrep struct {
	Path    string
	Existed bool
	Old     []byte
}

const (
	waitStableEgenTimeout = 3 * time.Second
	waitStableEgenPoll    = 250 * time.Millisecond
)

// PrepRoot copies editorGen .fcc streams to the project root and
// records undo info for CleanRoot. (Moved verbatim from
// internal/wrapper/runner.go in refactor P3; the wrapper's
// logf/egenSignature collaborators are inlined equivalents:
// logf only emitted to the wrapper debug log, and egenSignature
// re-derives here from the same file set the wrapper used.)
func PrepRoot(cwd, egenAbs string) []RootPrep {
	WaitStableEgen(egenAbs)
	entries, err := os.ReadDir(egenAbs)
	if err != nil {
		return nil
	}
	var preps []RootPrep
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(strings.ToLower(e.Name()), ".fcc") {
			continue
		}
		dst := filepath.Join(cwd, e.Name())
		data, err2 := os.ReadFile(filepath.Join(egenAbs, e.Name()))
		if err2 != nil {
			continue
		}
		rp := RootPrep{Path: dst}
		if old, err3 := os.ReadFile(dst); err3 == nil {
			rp.Existed = true
			rp.Old = old
		}
		if err2 := os.WriteFile(dst, data, 0o644); err2 != nil {
			continue
		}
		preps = append(preps, rp)
	}
	return preps
}

// CleanRoot undoes PrepRoot: restores overwritten root files or
// removes created ones.
func CleanRoot(preps []RootPrep) {
	for i := len(preps) - 1; i >= 0; i-- {
		if preps[i].Existed {
			_ = os.WriteFile(preps[i].Path, preps[i].Old, 0o644)
		} else {
			_ = os.Remove(preps[i].Path)
		}
	}
}

// CopyTempFCConfig mirrors the editor-generated
// Temp/UGCLanguage/fcconfig.json (absolute CorePath) into an iso
// staging dir. Without it the isolated compiler cannot resolve
// builtin type registrations from CorePath and allocates custom
// UIDs instead (observed: string return type -> unnamed rtype
// 100943, breaking added-graph seeding; 2026-12-13 A/B). No-op
// when the source project has no Temp fcconfig (tests).
func CopyTempFCConfig(cwd, isoDir string) {
	src := filepath.Join(cwd, "Temp", "UGCLanguage", generation.FCConfigName)
	data, err := os.ReadFile(src)
	if err != nil {
		return
	}
	dst := filepath.Join(isoDir, "Temp", "UGCLanguage", generation.FCConfigName)
	_ = os.MkdirAll(filepath.Dir(dst), 0o755)
	_ = os.WriteFile(dst, data, 0o644)
}

// WaitStableEgen waits until the editorGen .fcc set stops changing
// (or timeout) so PrepRoot copies a settled generation.
func WaitStableEgen(egenAbs string) {
	deadline := time.Now().Add(waitStableEgenTimeout)
	prev := ""
	for {
		sig := EgenSignature(egenAbs)
		if sig != "" && sig == prev {
			return
		}
		prev = sig
		if time.Now().After(deadline) {
			return
		}
		time.Sleep(waitStableEgenPoll)
	}
}

// EgenSignature fingerprints the editorGen directory listing (names,
// sizes, mtimes) for stability polling. Mirrors the wrapper's
// egenSignature (gate_symbol.go).
func EgenSignature(egenAbs string) string {
	entries, err := os.ReadDir(egenAbs)
	if err != nil {
		return ""
	}
	h := sha256.New()
	for _, e := range entries {
		info, err := e.Info()
		if err != nil {
			continue
		}
		fmt.Fprintf(h, "%s:%d:%d;", e.Name(), info.Size(), info.ModTime().UnixNano())
	}
	return fmt.Sprintf("%x", h.Sum(nil))
}
