package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

var debugLog = os.Getenv(envWrapperDebug) != ""

// logf writes a debug line to stderr only when FCC_WRAPPER_DEBUG is set.
func logf(format string, a ...interface{}) {
	if debugLog {
		fmt.Fprintf(os.Stderr, "[fcwrap] "+format+"\n", a...)
	}
}

type Meta struct {
	Key          string
	Cwd          string
	ParentPID    int
	Time         string
	Exit         int
	RegHash      string
	CompilerHash string
	SymbolBad    bool `json:",omitempty"`
}

// hashFileHex returns the SHA-256 hex digest of a file's contents.
func hashFileHex(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

type compilerHashCacheEntry struct {
	size        int64
	modTimeNano int64
	hash        string
}

var compilerHashCache = map[string]compilerHashCacheEntry{}

// compilerHashOf returns the SHA-256 hex of the file at path, cached in
// compilerHashCache keyed by path and invalidated when the file's
// size or mtime changes. Empty string means the file could not be read;
// callers must treat that as a mismatch, never as equal.
func compilerHashOf(path string) string {
	if path == "" {
		return ""
	}
	info, err := os.Stat(path)
	if err != nil {
		return ""
	}
	if ent, ok := compilerHashCache[path]; ok && ent.size == info.Size() && ent.modTimeNano == info.ModTime().UnixNano() {
		return ent.hash
	}
	hx, err := hashFileHex(path)
	if err != nil {
		return ""
	}
	compilerHashCache[path] = compilerHashCacheEntry{size: info.Size(), modTimeNano: info.ModTime().UnixNano(), hash: hx}
	return hx
}

// compilerHashGateOK reports whether meta was stored against the exact
// real compiler binary currently on disk. An empty CompilerHash (a
// snapshot predating this field) or an unreadable current binary hash
// never passes: the wrapper then falls back to a full compile, which
// re-establishes the hash.
func compilerHashGateOK(meta Meta, realExe string) bool {
	cur := compilerHashOf(realExe)
	return cur != "" && meta.CompilerHash != "" && meta.CompilerHash == cur
}

// compilerHashOKForDir is compilerHashGateOK for a snapshot directory,
// loading its meta first. A missing/unparseable meta never passes.
func compilerHashOKForDir(prevDir, realExe string) bool {
	pm, ok := loadMeta(prevDir)
	if !ok {
		return false
	}
	return compilerHashGateOK(pm, realExe)
}

// copyTreeDir recursively copies src to dst (dirs 0o755, files 0o644).
func copyTreeDir(src, dst string) error {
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
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		return os.WriteFile(target, data, 0o644)
	})
}

// symbolBad reports whether an editorGen generation cannot be trusted
// for cache/merge paths: EditorGenSymbol.json is missing/unparseable, or
// some ERes* group has Items but every item Value is empty (the editor
// wrote a half-generated resource table). A bad generation must never be
// served from a snapshot and must not become a new snapshot.
func symbolBad(egenAbs string) bool {
	data, err := os.ReadFile(filepath.Join(egenAbs, editorGenSymbolName))
	if err != nil {
		return true // missing generation info cannot be trusted for cache paths
	}
	var root interface{}
	if json.Unmarshal(data, &root) != nil {
		return true
	}
	bad := false
	var walk func(v interface{})
	walk = func(v interface{}) {
		switch t := v.(type) {
		case map[string]interface{}:
			if name, ok := t["Name"].(string); ok && strings.HasPrefix(name, "ERes") {
				if items, ok := t["Items"].([]interface{}); ok && len(items) > 0 {
					allEmpty := true
					for _, it := range items {
						if m, ok2 := it.(map[string]interface{}); ok2 {
							if v2, ok3 := m["Value"]; ok3 && v2 != nil {
								if sv, isStr := v2.(string); !isStr || sv != "" {
									allEmpty = false
								}
							}
						}
					}
					if allEmpty {
						bad = true
					}
				}
			}
			for _, val := range t {
				walk(val)
			}
		case []interface{}:
			for _, e := range t {
				walk(e)
			}
		}
	}
	walk(root)
	return bad
}

// fileHashes hashes compiler inputs (.fcg/.fcc/.fcgt plus .meta sidecars); complete=false on any read failure.
func fileHashes(cwd string, inDirs []string) (map[string]string, bool) {
	hashes := map[string]string{}
	complete := true
	for _, d := range inDirs {
		root := filepath.Join(cwd, d)
		_ = filepath.WalkDir(root, func(p string, e os.DirEntry, err error) error {
			if err != nil {
				complete = false
				return nil
			}
			if e.IsDir() {
				return nil
			}
			lowName := strings.ToLower(e.Name())
			if inputHashExts[filepath.Ext(lowName)] || (strings.HasSuffix(lowName, ".meta") && inputHashExts[filepath.Ext(strings.TrimSuffix(lowName, ".meta"))]) {
				rel, _ := filepath.Rel(cwd, p)
				if hx, err2 := hashFileHex(p); err2 == nil {
					hashes[filepath.ToSlash(rel)] = hx
				} else {
					complete = false
				}
			}
			return nil
		})
	}
	return hashes, complete
}

// computeKey derives the snapshot cache key from cwd, args, Libraries, fcconfig and input hashes.
func computeKey(cwd string, args []string, hashes map[string]string) string {
	h := sha256.New()
	fmt.Fprintf(h, "cwd:%s\n", cwd)
	fmt.Fprintf(h, "args:%s\n", strings.Join(args, string([]byte{0})))
	libDir := filepath.Join(cwd, librariesDirName)
	if entries, err := os.ReadDir(libDir); err == nil {
		names := []string{}
		for _, e := range entries {
			if strings.HasSuffix(strings.ToLower(e.Name()), ".library") {
				names = append(names, e.Name())
			}
		}
		sort.Strings(names)
		for _, n := range names {
			fmt.Fprintf(h, "lib:%s:", n)
			if hx, err2 := hashFileHex(filepath.Join(libDir, n)); err2 == nil {
				fmt.Fprint(h, hx+"\n")
			}
		}
	}
	if hx, err := hashFileHex(filepath.Join(cwd, fcConfigName)); err == nil {
		fmt.Fprint(h, "fcconfig:"+hx+"\n")
	}
	rels := make([]string, 0, len(hashes))
	for r := range hashes {
		rels = append(rels, r)
	}
	sort.Strings(rels)
	for _, r := range rels {
		fmt.Fprintf(h, "in:%s:%s\n", r, hashes[r])
	}
	return hex.EncodeToString(h.Sum(nil))
}

// egenFingerprint hashes only the editorGen .fcc stream files. The symbol file is excluded:
// the editor-written form differs byte-wise from the compiler-rewritten form, while
// the registration suffix itself is compared separately in regGateOK.
func egenFingerprint(egenAbs string) string {
	entries, err := os.ReadDir(egenAbs)
	if err != nil {
		return ""
	}
	h := sha256.New()
	names := []string{}
	for _, e := range entries {
		low := strings.ToLower(e.Name())
		if strings.HasSuffix(low, ".fcc") {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	for _, n := range names {
		fmt.Fprintf(h, "egen:%s:", n)
		if hx, err2 := hashFileHex(filepath.Join(egenAbs, n)); err2 == nil {
			fmt.Fprint(h, hx+"\n")
		}
	}
	return hex.EncodeToString(h.Sum(nil))
}

// registrationSuffix extracts the EDITOR_GEN_RESOURCE_REGISTERATION_ID
// suffix from an editorGen symbol file. The suffix is re-derived from the
// current registrable-asset set at export/compile time, so graphs compiled
// in an older generation embed a stale suffix and prefab registration
// breaks at runtime when that set changed since the snapshot.
func registrationSuffix(egenAbs string) string {
	data, err := os.ReadFile(filepath.Join(egenAbs, editorGenSymbolName))
	if err != nil {
		return ""
	}
	s := string(data)
	i := strings.Index(s, registrationIDPrefix)
	if i < 0 {
		return ""
	}
	rest := s[i+len(registrationIDPrefix):]
	j := 0
	for j < len(rest) {
		c := rest[j]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_' || c == '-' {
			j++
		} else {
			break
		}
	}
	return rest[:j]
}

// regFingerprint hashes the registrable-asset inputs (.prefab/.ui/.scene/.fab)
// whose change re-derives the registration suffix. Media files are excluded:
// pixel/audio content changes do not affect registration identity.
// symbolSkeletonHash hashes the registration skeleton of EditorGenSymbol.json:
// namespace name, and per file space the sorted entry names with their
// sorted member names. All numeric/editor IDs are dropped: the editor and
// the real compiler assign IDs by their own iteration order for the same
// semantic content, so raw/canonical byte hashes never converge across
// writers, while the name skeleton is identical. Unparseable files fall
// back to the suffix-normalized raw hash.
func symbolSkeletonHash(data []byte) string {
	norm := normalizeSymbolBytes(data)
	var root map[string]interface{}
	if json.Unmarshal(norm, &root) != nil {
		sh := sha256.Sum256(norm)
		return "raw:" + hex.EncodeToString(sh[:])
	}
	cb, err := json.Marshal(projectSymbol(root))
	if err != nil {
		sh := sha256.Sum256(norm)
		return "raw:" + hex.EncodeToString(sh[:])
	}
	sh := sha256.Sum256(cb)
	return "skel:" + hex.EncodeToString(sh[:])
}

func projectSymbol(root map[string]interface{}) map[string]interface{} {
	out := map[string]interface{}{}
	if ns, ok := root["NameSpace"].(map[string]interface{}); ok {
		if n, ok2 := ns["Name"].(string); ok2 {
			out["NameSpace"] = n
		}
	}
	var spaces []interface{}
	if arr, ok := root["FileSpaces"].([]interface{}); ok {
		for _, e := range arr {
			fs, ok := e.(map[string]interface{})
			if !ok {
				continue
			}
			path, _ := fs["Path"].(string)
			sym, _ := fs["Symbol"].(map[string]interface{})
			spaces = append(spaces, map[string]interface{}{"Path": path, "Symbol": projectSymbolSection(sym)})
		}
	}
	sort.Slice(spaces, func(i, j int) bool {
		pi, _ := spaces[i].(map[string]interface{})["Path"].(string)
		pj, _ := spaces[j].(map[string]interface{})["Path"].(string)
		return pi < pj
	})
	out["FileSpaces"] = spaces
	return out
}

func projectSymbolSection(sym map[string]interface{}) map[string]interface{} {
	out := map[string]interface{}{}
	for secName, secVal := range sym {
		arr, ok := secVal.([]interface{})
		if !ok {
			continue
		}
		var parts []string
		for _, e := range arr {
			em, ok := e.(map[string]interface{})
			if !ok {
				continue
			}
			name, _ := em["Name"].(string)
			var mem []string
			for _, mk := range []string{"Props", "Funcs", "Vars", "Items", "Params", "Members"} {
				marr, ok2 := em[mk].([]interface{})
				if !ok2 {
					continue
				}
				for _, m := range marr {
					mm, ok3 := m.(map[string]interface{})
					if !ok3 {
						continue
					}
					if mv, ok4 := mm["Name"].(string); ok4 {
						mem = append(mem, mv)
					} else if vv, ok5 := mm["Value"].(string); ok5 {
						mem = append(mem, vv)
					}
				}
			}
			sort.Strings(mem)
			parts = append(parts, name+"("+strings.Join(mem, ",")+")")
		}
		sort.Strings(parts)
		out[secName] = parts
	}
	return out
}

// normalizeSymbolBytes rewrites every registration ID suffix to a constant,
// so EditorGenSymbol.json content compares equal across editor sessions
// (suffix is minted per session; the rest is the registration content).
func normalizeSymbolBytes(data []byte) []byte {
	out := make([]byte, 0, len(data))
	i := 0
	for i < len(data) {
		if bytes.HasPrefix(data[i:], []byte(registrationIDPrefix)) {
			out = append(out, registrationIDPrefix...)
			out = append(out, 'X')
			i += len(registrationIDPrefix)
			for i < len(data) {
				c := data[i]
				if (c >= '0' && c <= '9') || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') {
					i++
				} else {
					break
				}
			}
			continue
		}
		out = append(out, data[i])
		i++
	}
	return out
}

func regFingerprint(cwd, egenAbs string) string {
	var rels []string
	_ = filepath.WalkDir(filepath.Join(cwd, assetsDirName), func(p string, e os.DirEntry, err error) error {
		if err != nil || e.IsDir() {
			return nil
		}
		if regFingerprintExts[strings.ToLower(filepath.Ext(e.Name()))] {
			if rel, err2 := filepath.Rel(cwd, p); err2 == nil {
				rels = append(rels, filepath.ToSlash(rel))
			}
		}
		return nil
	})
	sort.Strings(rels)
	h := sha256.New()
	for _, r := range rels {
		fmt.Fprintln(h, "reg3:"+r)
	}
	if data, err := os.ReadFile(filepath.Join(egenAbs, editorGenSymbolName)); err == nil {
		fmt.Fprintln(h, "symbol:"+symbolSkeletonHash(data))
	} else {
		fmt.Fprintln(h, "symbol:missing")
	}
	return hex.EncodeToString(h.Sum(nil))
}

// regGateOK reports whether serving prev-generation compiled output is safe
// w.r.t. prefab registration: the registration suffix must match and the
// registrable-asset fingerprint must be unchanged since the snapshot.
// Snapshots predating RegHash are treated as mismatched (one full compile
// re-establishes the fingerprint).
// registrationIDOf returns the full registration ID (prefix+suffix) from an
// editorGen symbol file, or empty when absent.
func registrationIDOf(egenDir string) string {
	s := registrationSuffix(egenDir)
	if s == "" {
		return ""
	}
	return registrationIDPrefix + s
}

// registrationRemapPair compares snapshot vs current registration IDs.
// remap is true when they differ but share length (byte-safe remap);
// blocked is true when they differ with different lengths (must full-compile).
// The suffix is minted per editor session (Math.random in editor JS), so
// cross-session serving must remap it to the current session value.
func registrationRemapPair(oldEgenDir, newEgenDir string) (string, string, bool, bool) {
	oldID := registrationIDOf(oldEgenDir)
	newID := registrationIDOf(newEgenDir)
	if oldID == "" || newID == "" || oldID == newID {
		return oldID, newID, false, false
	}
	if len(oldID) != len(newID) {
		return oldID, newID, false, true
	}
	return oldID, newID, true, false
}

// registrationRemapBlocked reports whether a remap would be required but is length-unsafe.
func registrationRemapBlocked(oldEgenDir, newEgenDir string) bool {
	_, _, _, blocked := registrationRemapPair(oldEgenDir, newEgenDir)
	return blocked
}

// regInputOK checks only the registrable-input fingerprint (RegHash), the
// part of regGateOK that does not depend on the per-session suffix.
func regInputOK(prevDir, cwd, egenAbs string) bool {
	pm, ok := loadMeta(prevDir)
	if !ok || pm.RegHash == "" {
		return false
	}
	return pm.RegHash == regFingerprint(cwd, egenAbs)
}

// remapIDInBytes replaces all occurrences of oldID with newID in b.
func remapIDInBytes(b []byte, oldID, newID string) ([]byte, int) {
	n := bytes.Count(b, []byte(oldID))
	if n == 0 {
		return b, 0
	}
	return bytes.ReplaceAll(b, []byte(oldID), []byte(newID)), n
}

// remapIDInDir byte-replaces oldID with newID in every file under dir that
// contains it; returns the total number of replacements.
func remapIDInDir(dir, oldID, newID string) int {
	total := 0
	_ = filepath.WalkDir(dir, func(p string, e os.DirEntry, err error) error {
		if err != nil || e.IsDir() {
			return nil
		}
		data, err2 := os.ReadFile(p)
		if err2 != nil {
			return nil
		}
		if out, n := remapIDInBytes(data, oldID, newID); n > 0 {
			if os.WriteFile(p, out, 0o644) == nil {
				total += n
			}
		}
		return nil
	})
	return total
}

func regGateOK(prevDir, egenAbs, cwd string) bool {
	oldS := registrationSuffix(filepath.Join(prevDir, editorGenDirName))
	newS := registrationSuffix(egenAbs)
	if oldS != "" && newS != "" && oldS != newS {
		return false
	}
	pm, ok := loadMeta(prevDir)
	if !ok || pm.RegHash == "" {
		return false
	}
	return pm.RegHash == regFingerprint(cwd, egenAbs)
}

// snapSymbolServeOK reports whether a snapshot stored with a bad symbol may
// still serve a HIT: only same-session (no remap restore), current symbol good,
// and the .fcc generation fingerprint matches the snapshot's.
func snapSymbolServeOK(snapBad, metaBad, curBad, sameGen, wouldRemap bool) bool {
	if !snapBad {
		return true
	}
	return metaBad && !curBad && sameGen && !wouldRemap
}

// waitGoodSymbol polls symbolBad until the symbol file is present and well-formed
// (returns true) or the timeout elapses (returns false). The editor rewrites
// EditorGenSymbol.json around spawns (UI save / open); the compiler rewrites it
// during compile. Polling the predicate itself is more robust than watching
// mtimes, which keep moving while the editor finishes regeneration.
func waitGoodSymbol(egenAbs string, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	start := time.Now()
	stable := 0
	prevSig := ""
	for {
		if !symbolBad(egenAbs) {
			return true
		}
		sig := egenSignature(egenAbs)
		if sig != "" && sig == prevSig {
			stable++
		} else {
			stable = 0
		}
		prevSig = sig
		// Bad but completely stable for >=2s: semantic, not transient - stop early.
		if stable >= 8 && time.Since(start) >= 3*time.Second {
			return false
		}
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(waitStableEgenPoll)
	}
}

// egenSignature fingerprints the editorGen file set (names, sizes, mtimes).
func egenSignature(egenAbs string) string {
	entries, err := os.ReadDir(egenAbs)
	if err != nil {
		return ""
	}
	var parts []string
	for _, e := range entries {
		if strings.HasSuffix(strings.ToLower(e.Name()), ".fcc") || strings.EqualFold(e.Name(), editorGenSymbolName) {
			if info, err2 := e.Info(); err2 == nil {
				parts = append(parts, fmt.Sprintf("%s:%d:%d", e.Name(), info.Size(), info.ModTime().UnixNano()))
			}
		}
	}
	return strings.Join(parts, ";")
}

// waitStableEgen waits until the editorGen .fcc set stops changing (or timeout) so prepRoot copies a settled generation.
func waitStableEgen(egenAbs string) {
	deadline := time.Now().Add(waitStableEgenTimeout)
	prev := ""
	for {
		sig := egenSignature(egenAbs)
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

type rootPrep struct {
	path    string
	existed bool
	old     []byte
}

// prepRoot copies editorGen .fcc streams to the project root and records undo info for cleanRoot.
func prepRoot(cwd, egenAbs string) []rootPrep {
	waitStableEgen(egenAbs)
	entries, err := os.ReadDir(egenAbs)
	if err != nil {
		return nil
	}
	var preps []rootPrep
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(strings.ToLower(e.Name()), ".fcc") {
			continue
		}
		dst := filepath.Join(cwd, e.Name())
		data, err2 := os.ReadFile(filepath.Join(egenAbs, e.Name()))
		if err2 != nil {
			continue
		}
		rp := rootPrep{path: dst}
		if old, err3 := os.ReadFile(dst); err3 == nil {
			rp.existed = true
			rp.old = old
		}
		if err2 := os.WriteFile(dst, data, 0o644); err2 != nil {
			continue
		}
		preps = append(preps, rp)
	}
	if len(preps) > 0 {
		logf("prepared %d root .fcc stream(s)", len(preps))
	}
	return preps
}

// cleanRoot undoes prepRoot: restores overwritten root files or removes created ones.
func cleanRoot(preps []rootPrep) {
	for i := len(preps) - 1; i >= 0; i-- {
		p := preps[i]
		if p.existed {
			_ = os.WriteFile(p.path, p.old, 0o644)
		} else {
			_ = os.Remove(p.path)
		}
	}
}

// delegateCapture runs the real compiler, streaming output to our stdio while capturing copies for the snapshot.
func delegateCapture(realExe string, args []string, cwd string) (int, []byte, []byte) {
	cmd := exec.Command(realExe, args...)
	cmd.Dir = cwd
	cmd.Stdin = os.Stdin
	var outBuf, errBuf bytes.Buffer
	cmd.Stdout = io.MultiWriter(os.Stdout, &outBuf)
	cmd.Stderr = io.MultiWriter(os.Stderr, &errBuf)
	code := 0
	if err := cmd.Run(); err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else {
			code = 1
		}
	}
	return code, outBuf.Bytes(), errBuf.Bytes()
}

// delegateDirect runs the real compiler attached directly to our stdio (special modes bypass the cache).
func delegateDirect(realExe string, args []string, cwd string) int {
	cmd := exec.Command(realExe, args...)
	cmd.Dir = cwd
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			return ee.ExitCode()
		}
		return 1
	}
	return 0
}

// wrapperVersion is defined in config.go (var, for -ldflags -X).

func fullCompile(realExe string, args []string, cwd, egenAbs string) (int, []byte, []byte) {
	created := prepRoot(cwd, egenAbs)
	code, outBuf, errBuf := delegateCapture(realExe, args, cwd)
	backoffs := []time.Duration{time.Second, 2500 * time.Millisecond}
	for attempt := 0; code != 0 && attempt < len(backoffs); attempt++ {
		combined := append(append([]byte{}, outBuf...), errBuf...)
		if !bytes.Contains(combined, []byte("new file stream error")) {
			break
		}
		logf("stream error (attempt %d failed); waiting, re-preparing, retrying", attempt+1)
		time.Sleep(backoffs[attempt])
		created = append(created, prepRoot(cwd, egenAbs)...)
		c2, o2, e2 := delegateCapture(realExe, args, cwd)
		outBuf = append(outBuf, o2...)
		errBuf = append(errBuf, e2...)
		code = c2
	}
	cleanRoot(created)
	return code, outBuf, errBuf
}

// restoreEgen replaces the live editorGen directory with the snapshot copy (prev-space consistency).
func restoreEgen(src, dst string) error {
	if err := os.RemoveAll(dst); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	return copyTreeDir(src, dst)
}

// cacheLock is a heartbeat-refreshed file lock. The holder touches the lock
// mtime every lockHeartbeatInterval so waiters can distinguish a live holder
// from an orphaned lock (holder killed without cleanup) within staleLockAge.
type cacheLock struct {
	path string
	stop chan struct{}
	done chan struct{}
}

func (l *cacheLock) Release() {
	close(l.stop)
	<-l.done
	_ = os.Remove(l.path)
}

func lockNameForCwd(cwd string) string {
	sum := sha256.Sum256([]byte(cwd))
	return hex.EncodeToString(sum[:8]) + ".lock"
}

// acquireCacheLock waits for the per-project lock file, reclaiming it when no
// heartbeat has touched it for staleLockAge, giving up after lockWaitTimeout.
func acquireCacheLock(lockPath string) (*cacheLock, time.Duration, bool) {
	_ = os.MkdirAll(filepath.Dir(lockPath), 0o755)
	start := time.Now()
	deadline := start.Add(lockWaitTimeout)
	for {
		f, err := os.OpenFile(lockPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if err == nil {
			fmt.Fprintln(f, time.Now().Format(time.RFC3339))
			f.Close()
			lk := &cacheLock{path: lockPath, stop: make(chan struct{}), done: make(chan struct{})}
			go func() {
				defer close(lk.done)
				ticker := time.NewTicker(lockHeartbeatInterval)
				defer ticker.Stop()
				for {
					select {
					case <-lk.stop:
						return
					case now := <-ticker.C:
						_ = os.Chtimes(lockPath, now, now)
					}
				}
			}()
			return lk, time.Since(start), true
		}
		if info, err2 := os.Stat(lockPath); err2 == nil && time.Since(info.ModTime()) > staleLockAge {
			_ = os.Remove(lockPath)
			continue
		}
		if time.Now().After(deadline) {
			return nil, time.Since(start), false
		}
		time.Sleep(lockPollInterval)
	}
}

// clearCompiledDir removes stale outputs from the editor's compiled dir
// before serving a snapshot, so blobs from older generations cannot leak
// into this run. Guarded to dirs named compiled that look like compiler
// output (contain ScriptManifest.json).
func clearCompiledDir(dir string) {
	if filepath.Base(dir) != compiledDirName {
		return
	}
	if _, err := os.Stat(filepath.Join(dir, scriptManifestName)); err != nil {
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

// normalizedContractHash is the contract gate's hash: SHA-256 hex of the
// contract text after comment stripping and whitespace collapsing
// (strings.Fields join). Empty string means the file could not be read;
// callers must treat that as "changed", never as equal. A comment-only
// or whitespace-only edit to a .fcc/.fcgt contract hashes identically
// to the snapshot copy, which is what lets tryMergeServe keep serving
// the snapshot assembly for such edits.
func normalizedContractHash(cwd, rel string) string {
	data, err := os.ReadFile(filepath.Join(cwd, filepath.FromSlash(rel)))
	if err != nil {
		return ""
	}
	normalized := strings.Join(strings.Fields(stripComments(string(data))), " ")
	sum := sha256.Sum256([]byte(normalized))
	return hex.EncodeToString(sum[:])
}

// normalizedContractHashes maps every .fcc/.fcgt under Assets to its normalized-text hash for the contract gate.
func normalizedContractHashes(cwd string) map[string]string {
	out := map[string]string{}
	_ = filepath.WalkDir(filepath.Join(cwd, assetsDirName), func(p string, e os.DirEntry, err error) error {
		if err != nil || e.IsDir() {
			return nil
		}
		low := strings.ToLower(e.Name())
		if strings.HasSuffix(low, ".fcc") || strings.HasSuffix(low, ".fcgt") {
			rel, _ := filepath.Rel(cwd, p)
			rel = filepath.ToSlash(rel)
			if h := normalizedContractHash(cwd, rel); h != "" {
				out[rel] = h
			}
		}
		return nil
	})
	return out
}

// loadContractNorm loads contracts-normalized.json from a snapshot (empty map when absent).
func loadContractNorm(prevDir string) map[string]string {
	out := map[string]string{}
	b, err := os.ReadFile(filepath.Join(prevDir, contractsNormalizedName))
	if err != nil {
		return out
	}
	_ = json.Unmarshal(b, &out)
	return out
}

// loadMeta loads meta.json from a snapshot directory.
func loadMeta(cacheDir string) (Meta, bool) {
	var m Meta
	b, err := os.ReadFile(filepath.Join(cacheDir, snapshotMetaName))
	if err != nil {
		return m, false
	}
	if json.Unmarshal(b, &m) != nil {
		return m, false
	}
	return m, true
}

// storeSnapshot atomically stores a snapshot (stage, park previous, rename into place, prune) and reports success.
// storeSnapshot stores with one retry: freshly written compiler outputs
// can be momentarily locked by antivirus scanners, which used to fail
// the copy silently and force full compiles on every following run.
func storeSnapshot(cacheDir string, meta Meta, hashes map[string]string, outAbs, egenAbs string, outBuf, errBuf []byte, contractNorm map[string]string) bool {
	if storeSnapshotOnce(cacheDir, meta, hashes, outAbs, egenAbs, outBuf, errBuf, contractNorm) {
		return true
	}
	time.Sleep(500 * time.Millisecond)
	if storeSnapshotOnce(cacheDir, meta, hashes, outAbs, egenAbs, outBuf, errBuf, contractNorm) {
		return true
	}
	logShadow(filepath.Dir(cacheDir), map[string]any{"verdict": verdictStoreFailed, "key": meta.Key[:12]})
	return false
}

func storeSnapshotOnce(cacheDir string, meta Meta, hashes map[string]string, outAbs, egenAbs string, outBuf, errBuf []byte, contractNorm map[string]string) bool {
	if meta.CompilerHash == "" {
		meta.CompilerHash = compilerHashOf(realExePath())
	}
	stageDir := cacheDir + snapshotStageSuffix
	_ = os.RemoveAll(stageDir)
	if err := os.MkdirAll(stageDir, 0o755); err != nil {
		return false
	}
	ok := copyTreeDir(outAbs, filepath.Join(stageDir, compiledDirName)) == nil &&
		copyTreeDir(egenAbs, filepath.Join(stageDir, editorGenDirName)) == nil
	if ok {
		if err := os.WriteFile(filepath.Join(stageDir, snapshotStdoutName), outBuf, 0o644); err != nil {
			ok = false
		}
	}
	if ok {
		if err := os.WriteFile(filepath.Join(stageDir, snapshotStderrName), errBuf, 0o644); err != nil {
			ok = false
		}
	}
	if ok {
		b, err := json.Marshal(hashes)
		if err != nil || os.WriteFile(filepath.Join(stageDir, snapshotHashesName), b, 0o644) != nil {
			ok = false
		}
	}
	if ok {
		b, err := json.MarshalIndent(meta, "", "  ")
		if err != nil || os.WriteFile(filepath.Join(stageDir, snapshotMetaName), b, 0o644) != nil {
			ok = false
		}
		if contractNorm != nil {
			if b, err := json.Marshal(contractNorm); err == nil {
				_ = os.WriteFile(filepath.Join(stageDir, contractsNormalizedName), b, 0o644)
			}
		}
	}
	if !ok {
		_ = os.RemoveAll(stageDir)
		return false
	}
	// Park the previous snapshot instead of deleting it outright, so a
	// crash (or a failed rename) cannot leave the cache empty: if moving
	// the stage dir into place fails, the old snapshot is renamed back.
	oldDir := ""
	hasOld := false
	if _, err := os.Stat(cacheDir); err == nil {
		oldDir = fmt.Sprintf("%s%s%d", cacheDir, snapshotOldPrefix, time.Now().UnixNano())
		_ = os.RemoveAll(oldDir)
		if err := os.Rename(cacheDir, oldDir); err != nil {
			_ = os.RemoveAll(stageDir)
			return false
		}
		hasOld = true
	}
	if err := os.Rename(stageDir, cacheDir); err != nil {
		if hasOld {
			_ = os.Rename(oldDir, cacheDir)
		}
		_ = os.RemoveAll(stageDir)
		return false
	}
	if hasOld {
		_ = os.RemoveAll(oldDir)
	}
	pruneOldSnapshots(cacheDir, meta.Cwd)
	return true
}

// pruneOldSnapshots bounds snapshot growth: keep the newest snapshots per
// project and remove stage/old leftovers from interrupted stores. The
// just-stored dir is always kept (it has the newest Time).
func pruneOldSnapshots(cacheDir, cwd string) {
	root := filepath.Dir(cacheDir)
	entries, err := os.ReadDir(root)
	if err != nil {
		return
	}
	type cand struct {
		dir string
		t   string
	}
	var cands []cand
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		dir := filepath.Join(root, e.Name())
		if strings.HasSuffix(e.Name(), snapshotStageSuffix) || strings.Contains(e.Name(), snapshotOldPrefix) {
			_ = os.RemoveAll(dir)
			continue
		}
		m, ok := loadMeta(dir)
		if !ok || m.Cwd != cwd {
			continue
		}
		cands = append(cands, cand{dir, m.Time})
	}
	sort.Slice(cands, func(i, j int) bool { return cands[i].t > cands[j].t })
	for i, c := range cands {
		if i >= 3 && c.dir != cacheDir {
			_ = os.RemoveAll(c.dir)
		}
	}
}

// latestPrevSnapshot finds the newest snapshot for cwd excluding the given key.
func latestPrevSnapshot(cacheRoot, cwd, excludeKey string) (string, Meta, bool) {
	entries, err := os.ReadDir(cacheRoot)
	if err != nil {
		return "", Meta{}, false
	}
	bestDir := ""
	var best Meta
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		dir := filepath.Join(cacheRoot, e.Name())
		m, ok := loadMeta(dir)
		if !ok || m.Key == excludeKey || m.Cwd != cwd {
			continue
		}
		if bestDir == "" || m.Time > best.Time {
			bestDir, best = dir, m
		}
	}
	return bestDir, best, bestDir != ""
}

// runStartTime is set when run() starts; logShadow records elapsed ms from it.
var runStartTime time.Time

// lockWaitMs is the cache-lock wait of the current run (-1 = not recorded).
var lockWaitMs int64 = -1

// logShadow appends one JSON record to shadow-log.jsonl (the wrapper audit trail).
func logShadow(cacheRoot string, rec map[string]any) {
	_ = os.MkdirAll(cacheRoot, 0o755)
	f, err := os.OpenFile(filepath.Join(cacheRoot, shadowLogName), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	rec["ts"] = time.Now().Format("15:04:05")
	if !runStartTime.IsZero() {
		rec["ms"] = time.Since(runStartTime).Milliseconds()
		if lockWaitMs >= 0 {
			rec["lockMs"] = lockWaitMs
		}
	}
	b, _ := json.Marshal(rec)
	_, _ = f.Write(append(b, '\n'))
}

// loadHashes loads hashes.json from a snapshot directory (empty map when absent).
func loadHashes(dir string) map[string]string {
	out := map[string]string{}
	b, err := os.ReadFile(filepath.Join(dir, snapshotHashesName))
	if err != nil {
		return out
	}
	_ = json.Unmarshal(b, &out)
	return out
}

// diffHashes splits current vs previous input hashes into sorted modified/added/deleted lists.
func diffHashes(cur, prev map[string]string) (modified, added, deleted []string) {
	for k, v := range cur {
		if pv, ok := prev[k]; !ok {
			added = append(added, k)
		} else if pv != v {
			modified = append(modified, k)
		}
	}
	for k := range prev {
		if _, ok := cur[k]; !ok {
			deleted = append(deleted, k)
		}
	}
	sort.Strings(modified)
	sort.Strings(added)
	sort.Strings(deleted)
	return
}

// main is the process entry point; it exits with the code returned by run.
func main() { os.Exit(run()) }

// run is the wrapper entry point. Argument shapes it does not fully
// understand are delegated untouched to the real compiler. For the
// canonical -i/-o/-e/-s invocation it tries, under the cache lock:
// (1) HIT: serve the exact-key snapshot from the same editor session;
// (2) MERGE-SERVE: previous-space incremental merge (tryMergeServe);
// (3) FULL: delegate to the real compiler and store a new snapshot.
// The registration gate (regGateOK) guards both (1) and (2); see there.
func run() int {
	runStartTime = time.Now()
	exePath, _ := os.Executable()
	exeDir := filepath.Dir(exePath)
	realExe := filepath.Join(exeDir, realExePrimaryName)
	if _, err := os.Stat(realExe); err != nil {
		alt := filepath.Join(exeDir, realExeFallbackName)
		if _, err2 := os.Stat(alt); err2 == nil {
			realExe = alt
		} else {
			fmt.Fprintln(os.Stderr, "[fcwrap] real compiler missing: "+realExe)
			return 3
		}
	}
	args := os.Args[1:]
	valueFlags := map[string]bool{"-i": true, "-o": true, "-e": true, "-s": true, "-bnd": true, "-c": true, "-agent": true, "-session": true, "-elog": false}
	vals := map[string]string{}
	hasFlags := map[string]bool{}
	delegateDirectFlag := false
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "-h" || a == "--help" || a == "-help" || a == "-ver" || a == "-agent" || a == "-session" || a == "-elog" {
			delegateDirectFlag = true
			break
		}
		if valueFlags[a] {
			if i+1 >= len(args) {
				delegateDirectFlag = true
				break
			}
			vals[a] = args[i+1]
			hasFlags[a] = true
			i++
			continue
		}
		if strings.HasPrefix(a, "-") {
			switch a {
			case "-d", "-g", "-k", "-m", "-beta":
				hasFlags[a] = true
			default:
				delegateDirectFlag = true
			}
			if delegateDirectFlag {
				break
			}
			continue
		}
		delegateDirectFlag = true
		break
	}
	cwd, _ := os.Getwd()
	if delegateDirectFlag || vals["-i"] == "" || vals["-o"] == "" || vals["-e"] == "" || vals["-s"] == "" {
		return delegateDirect(realExe, args, cwd)
	}
	inDirs := strings.Split(vals["-i"], ";")
	outAbs := filepath.Join(cwd, filepath.FromSlash(vals["-o"]))
	egenAbs := filepath.Join(cwd, filepath.FromSlash(vals["-e"]))
	hashes, hashesComplete := fileHashes(cwd, inDirs)
	// At editor open the editor may still be writing files under Assets;
	// a transient read failure makes hashing incomplete and would force a
	// silent full compile. Retry briefly before giving up.
	for attempt := 0; !hashesComplete && attempt < 3; attempt++ {
		time.Sleep(700 * time.Millisecond)
		hashes, hashesComplete = fileHashes(cwd, inDirs)
	}
	key := computeKey(cwd, args, hashes)
	cacheRoot := filepath.Join(exeDir, cacheFallbackDirName)
	if cd := os.Getenv(envCacheDir); filepath.IsAbs(cd) {
		cacheRoot = cd
	} else if d, err := os.UserCacheDir(); err == nil && d != "" {
		cacheRoot = filepath.Join(d, cacheDirName)
	}
	_ = os.MkdirAll(cacheRoot, 0o755)
	lockPath := filepath.Join(cacheRoot, lockDirName, lockNameForCwd(cwd))
	lk, waited, ok := acquireCacheLock(lockPath)
	if !ok {
		lockWaitMs = waited.Milliseconds()
		logf("lock wait timed out, delegating (no cache)")
		logShadow(cacheRoot, map[string]any{"verdict": verdictLockTimeoutFallback, "key": key[:12], "wrapper": wrapperVersion})
		code, _, _ := fullCompile(realExe, args, cwd, egenAbs)
		return code
	}
	defer lk.Release()
	lockWaitMs = waited.Milliseconds()
	if !hashesComplete {
		logf("input hashing incomplete; compiling without cache")
		logShadow(cacheRoot, map[string]any{"verdict": verdictHashIncomplete, "key": key[:12], "wrapper": wrapperVersion})
		code, _, _ := fullCompile(realExe, args, cwd, egenAbs)
		return code
	}
	cacheDir := filepath.Join(cacheRoot, key)
	ppid := os.Getppid()
	bad := symbolBad(egenAbs)
	if bad {
		// Editor may still be rewriting editorGen when it spawns us (open/UI-save);
		// a transiently bad symbol must not silently force an unstored full compile.
		if waitGoodSymbol(egenAbs, 20*time.Second) {
			bad = false
		}
	}
	// HIT path: identical inputs (cache key), same project, same editorGen generation, valid snapshot. Cross-session safe: the key covers all inputs and the compiler/registration gates re-derive safety on every run.
	gateReasons := []string{}
	hitMeta, hitMetaOK := loadMeta(cacheDir)
	hitGateOK := false
	switch {
	case !hitMetaOK:
		gateReasons = append(gateReasons, "hit:no-snapshot-for-key")
	case hitMeta.Cwd != cwd:
		gateReasons = append(gateReasons, "hit:cwd")
	case bad:
		gateReasons = append(gateReasons, "hit:symbol-bad")
	case !compilerHashGateOK(hitMeta, realExe):
		gateReasons = append(gateReasons, "hit:compiler-hash")
	case !regInputOK(cacheDir, cwd, egenAbs):
		gateReasons = append(gateReasons, "hit:reggate")
	case registrationRemapBlocked(filepath.Join(cacheDir, editorGenDirName), egenAbs):
		gateReasons = append(gateReasons, "hit:regid-length")
	default:
		hitGateOK = true
	}
	if hitGateOK {
		snapCompiled := filepath.Join(cacheDir, compiledDirName)
		snapEgen := filepath.Join(cacheDir, editorGenDirName)
		oldID, newID, doRemap, _ := registrationRemapPair(snapEgen, egenAbs)
		snapBad := symbolBad(snapEgen)
		sameGen := egenFingerprint(snapEgen) == egenFingerprint(egenAbs)
		switch {
		case snapBad && !snapSymbolServeOK(snapBad, hitMeta.SymbolBad, bad, sameGen, doRemap):
			gateReasons = append(gateReasons, "hit:symbol-bad-snapshot")
		case !sameGen:
			gateReasons = append(gateReasons, "hit:egen-fingerprint")
		default:
			if _, err := loadManifest(filepath.Join(snapCompiled, scriptManifestName)); err != nil {
				gateReasons = append(gateReasons, "hit:manifest-load")
			} else {
				remapOK := true
				remapFiles := 0
				if doRemap {
					if err := restoreEgen(snapEgen, egenAbs); err != nil {
						gateReasons = append(gateReasons, "hit:egen-restore")
						remapOK = false
					} else {
						remapFiles += remapIDInDir(egenAbs, oldID, newID)
					}
				}
				if remapOK {
					clearCompiledDir(outAbs)
					if err := copyTreeDir(snapCompiled, outAbs); err != nil {
						gateReasons = append(gateReasons, "hit:copy-failed")
					} else {
						if doRemap {
							remapFiles += remapIDInDir(outAbs, oldID, newID)
						}
						if _, err2 := loadManifest(filepath.Join(outAbs, scriptManifestName)); err2 != nil {
							gateReasons = append(gateReasons, "hit:copy-manifest-load")
						} else {
							if b, err3 := os.ReadFile(filepath.Join(cacheDir, snapshotStdoutName)); err3 == nil {
								_, _ = os.Stdout.Write(b)
							}
							if b, err3 := os.ReadFile(filepath.Join(cacheDir, snapshotStderrName)); err3 == nil {
								_, _ = os.Stderr.Write(b)
							}
							logShadow(cacheRoot, map[string]any{"verdict": verdictHit, "key": key[:12], "wrapper": wrapperVersion, "regRemapped": doRemap, "regRemapFiles": remapFiles})
							return hitMeta.Exit
						}
					}
				}
			}
		}
	}

	prevDir, _, hasPrev := latestPrevSnapshot(cacheRoot, cwd, key)
	// MERGE-SERVE attempt (previous-space; only with a previous snapshot of
	// this project whose editorGen is good, and a good current generation).
	mergeEgenOK := false
	switch {
	case !hasPrev:
		gateReasons = append(gateReasons, "merge:no-prev")
	case bad:
		gateReasons = append(gateReasons, "merge:symbol-bad-current")
	case symbolBad(filepath.Join(prevDir, editorGenDirName)):
		gateReasons = append(gateReasons, "merge:symbol-bad-prev")
	default:
		fp := egenFingerprint(filepath.Join(prevDir, editorGenDirName))
		if fp == "" || fp != egenFingerprint(egenAbs) {
			gateReasons = append(gateReasons, "merge:egen-fingerprint")
		} else if !regInputOK(prevDir, cwd, egenAbs) {
			gateReasons = append(gateReasons, "merge:reggate")
		} else {
			mergeEgenOK = true
		}
	}

	if mergeEgenOK {
		prevHashes := loadHashes(prevDir)
		mergedDir, isoOut, isoErr, verdict, detail := tryMergeServe(cwd, vals, hasFlags, outAbs, egenAbs, prevDir, prevHashes, hashes)
		if mergedDir != "" {
			// Prev-space output is consistent only with the snapshot's own
			// editorGen: restore it over the freshly generated one.
			if err := restoreEgen(filepath.Join(prevDir, editorGenDirName), egenAbs); err != nil {
				detail["verdict"] = verdictFallbackEgenRestore
				detail["key"] = key[:12]
				detail["wrapper"] = wrapperVersion
				logShadow(cacheRoot, detail)
				_ = os.RemoveAll(mergedDir)
				clearCompiledDir(outAbs)
			} else if err := copyTreeDir(mergedDir, outAbs); err != nil {
				detail["verdict"] = verdictFallbackMergeCopyOut
				detail["key"] = key[:12]
				detail["wrapper"] = wrapperVersion
				logShadow(cacheRoot, detail)
				_ = os.RemoveAll(mergedDir)
			} else {
				_, _ = os.Stdout.Write(isoOut)
				_, _ = os.Stderr.Write(isoErr)
				if ro, ok1 := detail["regIDOld"].(string); ok1 {
					if rn, ok2 := detail["regIDNew"].(string); ok2 && ro != "" && rn != "" {
						remapIDInDir(egenAbs, ro, rn)
					}
				}
				meta := Meta{Key: key, Cwd: cwd, ParentPID: ppid, Time: time.Now().Format(time.RFC3339), Exit: 0, RegHash: regFingerprint(cwd, egenAbs), CompilerHash: compilerHashOf(realExe)}
				storeSnapshot(cacheDir, meta, hashes, outAbs, egenAbs, isoOut, isoErr, normalizedContractHashes(cwd))
				detail["verdict"] = verdict
				detail["key"] = key[:12]
				detail["wrapper"] = wrapperVersion
				logShadow(cacheRoot, detail)
				_ = os.RemoveAll(mergedDir)
				return 0
			}
		} else if verdict != "" {
			detail["verdict"] = verdict
			detail["key"] = key[:12]
			detail["wrapper"] = wrapperVersion
			logShadow(cacheRoot, detail)
		}
	}
	// FULL delegate path (also the fallback for every merge failure).
	t0 := time.Now()
	wasBad := bad
	code, outBuf, errBuf := fullCompile(realExe, args, cwd, egenAbs)
	if code == 0 && bad {
		// Short recheck only: the editor rewrites EditorGenSymbol.json after
		// our exit (its thread is blocked on us), so long waits cannot succeed.
		// If still bad, store anyway flagged SymbolBad; the next spawn can
		// HIT-serve this snapshot once its symbol is good and the .fcc
		// generation matches (see snapSymbolServeOK).
		if waitGoodSymbol(egenAbs, 2*time.Second) {
			bad = false
		}
	}
	if code == 0 {
		meta := Meta{Key: key, Cwd: cwd, ParentPID: ppid, Time: time.Now().Format(time.RFC3339), Exit: code, RegHash: regFingerprint(cwd, egenAbs), CompilerHash: compilerHashOf(realExe), SymbolBad: bad}
		storeSnapshot(cacheDir, meta, hashes, outAbs, egenAbs, outBuf, errBuf, normalizedContractHashes(cwd))
		if bad {
			logShadow(cacheRoot, map[string]any{"verdict": verdictFullStored, "key": key[:12], "wrapper": wrapperVersion, "fullSec": round1(time.Since(t0).Seconds()), "symbolWasBad": wasBad, "symbolBadAtStore": true})
		} else if !hasPrev {
			logShadow(cacheRoot, map[string]any{"verdict": verdictBaselineStored, "key": key[:12], "wrapper": wrapperVersion, "fullSec": round1(time.Since(t0).Seconds()), "symbolWasBad": wasBad})
		} else if len(gateReasons) > 0 {
			logShadow(cacheRoot, map[string]any{"verdict": verdictGateBlocked, "key": key[:12], "wrapper": wrapperVersion, "reasons": strings.Join(gateReasons, ","), "symbolWasBad": wasBad})
		} else {
			logShadow(cacheRoot, map[string]any{"verdict": verdictFullStored, "key": key[:12], "wrapper": wrapperVersion, "fullSec": round1(time.Since(t0).Seconds()), "symbolWasBad": wasBad})
		}
	} else {
		reason := "exit-code"
		if bad {
			reason = "bad-symbol"
		}
		logShadow(cacheRoot, map[string]any{"verdict": verdictFullNoStore, "key": key[:12], "wrapper": wrapperVersion, "reason": reason, "fullSec": round1(time.Since(t0).Seconds())})
	}
	return code
}

// round1 rounds f to one decimal for log/detail fields.
func round1(f float64) float64 {
	return float64(int(f*10+0.5)) / 10
}
