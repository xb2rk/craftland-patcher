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

var debugLog = os.Getenv("FCC_WRAPPER_DEBUG") != ""

func logf(format string, a ...interface{}) {
	if debugLog {
		fmt.Fprintf(os.Stderr, "[fcwrap] "+format+"\n", a...)
	}
}

type Meta struct {
	Key       string
	Cwd       string
	ParentPID int
	Time      string
	Exit      int
	RegHash   string
}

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
	data, err := os.ReadFile(filepath.Join(egenAbs, "EditorGenSymbol.json"))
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

func fileHashes(cwd string, inDirs []string) (map[string]string, bool) {
	hashes := map[string]string{}
	complete := true
	exts := map[string]bool{".fcg": true, ".fcc": true, ".fcgt": true}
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
			if exts[filepath.Ext(lowName)] || (strings.HasSuffix(lowName, ".meta") && exts[filepath.Ext(strings.TrimSuffix(lowName, ".meta"))]) {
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

func computeKey(cwd string, args []string, hashes map[string]string) string {
	h := sha256.New()
	fmt.Fprintf(h, "cwd:%s\n", cwd)
	fmt.Fprintf(h, "args:%s\n", strings.Join(args, string([]byte{0})))
	libDir := filepath.Join(cwd, "Libraries")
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
	if hx, err := hashFileHex(filepath.Join(cwd, "fcconfig.json")); err == nil {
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

func egenFingerprint(egenAbs string) string {
	entries, err := os.ReadDir(egenAbs)
	if err != nil {
		return ""
	}
	h := sha256.New()
	names := []string{}
	for _, e := range entries {
		low := strings.ToLower(e.Name())
		if strings.HasSuffix(low, ".fcc") || low == "editorGensymbol.json" {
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
	data, err := os.ReadFile(filepath.Join(egenAbs, "EditorGenSymbol.json"))
	if err != nil {
		return ""
	}
	const pfx = "EDITOR_GEN_RESOURCE_REGISTERATION_ID"
	s := string(data)
	i := strings.Index(s, pfx)
	if i < 0 {
		return ""
	}
	rest := s[i+len(pfx):]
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
func regFingerprint(cwd string) string {
	exts := map[string]bool{".prefab": true, ".ui": true, ".scene": true, ".fab": true}
	var rels []string
	_ = filepath.WalkDir(filepath.Join(cwd, "Assets"), func(p string, e os.DirEntry, err error) error {
		if err != nil || e.IsDir() {
			return nil
		}
		if exts[strings.ToLower(filepath.Ext(e.Name()))] {
			if rel, err2 := filepath.Rel(cwd, p); err2 == nil {
				rels = append(rels, filepath.ToSlash(rel))
			}
		}
		return nil
	})
	sort.Strings(rels)
	h := sha256.New()
	for _, r := range rels {
		fmt.Fprintf(h, "reg:%s:", r)
		if hx, err := hashFileHex(filepath.Join(cwd, filepath.FromSlash(r))); err == nil {
			fmt.Fprint(h, hx+"\n")
		}
	}
	return hex.EncodeToString(h.Sum(nil))
}

// regGateOK reports whether serving prev-generation compiled output is safe
// w.r.t. prefab registration: the registration suffix must match and the
// registrable-asset fingerprint must be unchanged since the snapshot.
// Snapshots predating RegHash are treated as mismatched (one full compile
// re-establishes the fingerprint).
func regGateOK(prevDir, egenAbs, cwd string) bool {
	oldS := registrationSuffix(filepath.Join(prevDir, "editorGen"))
	newS := registrationSuffix(egenAbs)
	if oldS != "" && newS != "" && oldS != newS {
		return false
	}
	pm, ok := loadMeta(prevDir)
	if !ok || pm.RegHash == "" {
		return false
	}
	return pm.RegHash == regFingerprint(cwd)
}

func waitStableEgen(egenAbs string) {
	deadline := time.Now().Add(3 * time.Second)
	prev := ""
	for {
		sig := ""
		entries, err := os.ReadDir(egenAbs)
		if err == nil {
			var parts []string
			for _, e := range entries {
				if strings.HasSuffix(strings.ToLower(e.Name()), ".fcc") {
					if info, err2 := e.Info(); err2 == nil {
						parts = append(parts, fmt.Sprintf("%s:%d:%d", e.Name(), info.Size(), info.ModTime().UnixNano()))
					}
				}
			}
			sig = strings.Join(parts, ";")
		}
		if sig != "" && sig == prev {
			return
		}
		prev = sig
		if time.Now().After(deadline) {
			return
		}
		time.Sleep(250 * time.Millisecond)
	}
}

type rootPrep struct {
	path    string
	existed bool
	old     []byte
}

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

const wrapperVersion = "v9.10-reggate"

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

func restoreEgen(src, dst string) error {
	if err := os.RemoveAll(dst); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	return copyTreeDir(src, dst)
}

func acquireLock(lockPath string) bool {
	deadline := time.Now().Add(240 * time.Second)
	for {
		f, err := os.OpenFile(lockPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if err == nil {
			fmt.Fprint(f, time.Now().Format(time.RFC3339))
			f.Close()
			return true
		}
		if info, err2 := os.Stat(lockPath); err2 == nil && time.Since(info.ModTime()) > 10*time.Minute {
			_ = os.Remove(lockPath)
			continue
		}
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(250 * time.Millisecond)
	}
}

// clearCompiledDir removes stale outputs from the editor's compiled dir
// before serving a snapshot, so blobs from older generations cannot leak
// into this run. Guarded to dirs named compiled that look like compiler
// output (contain ScriptManifest.json).
func clearCompiledDir(dir string) {
	if filepath.Base(dir) != "compiled" {
		return
	}
	if _, err := os.Stat(filepath.Join(dir, "ScriptManifest.json")); err != nil {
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

func normalizedContractHashes(cwd string) map[string]string {
	out := map[string]string{}
	_ = filepath.WalkDir(filepath.Join(cwd, "Assets"), func(p string, e os.DirEntry, err error) error {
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

func loadContractNorm(prevDir string) map[string]string {
	out := map[string]string{}
	b, err := os.ReadFile(filepath.Join(prevDir, "contracts-normalized.json"))
	if err != nil {
		return out
	}
	_ = json.Unmarshal(b, &out)
	return out
}

func loadMeta(cacheDir string) (Meta, bool) {
	var m Meta
	b, err := os.ReadFile(filepath.Join(cacheDir, "meta.json"))
	if err != nil {
		return m, false
	}
	if json.Unmarshal(b, &m) != nil {
		return m, false
	}
	return m, true
}

func storeSnapshot(cacheDir string, meta Meta, hashes map[string]string, outAbs, egenAbs string, outBuf, errBuf []byte, contractNorm map[string]string) bool {
	stageDir := cacheDir + ".stage"
	_ = os.RemoveAll(stageDir)
	if err := os.MkdirAll(stageDir, 0o755); err != nil {
		return false
	}
	ok := copyTreeDir(outAbs, filepath.Join(stageDir, "compiled")) == nil &&
		copyTreeDir(egenAbs, filepath.Join(stageDir, "editorGen")) == nil
	if ok {
		if err := os.WriteFile(filepath.Join(stageDir, "stdout.bin"), outBuf, 0o644); err != nil {
			ok = false
		}
	}
	if ok {
		if err := os.WriteFile(filepath.Join(stageDir, "stderr.bin"), errBuf, 0o644); err != nil {
			ok = false
		}
	}
	if ok {
		b, err := json.Marshal(hashes)
		if err != nil || os.WriteFile(filepath.Join(stageDir, "hashes.json"), b, 0o644) != nil {
			ok = false
		}
	}
	if ok {
		b, err := json.MarshalIndent(meta, "", "  ")
		if err != nil || os.WriteFile(filepath.Join(stageDir, "meta.json"), b, 0o644) != nil {
			ok = false
		}
		if contractNorm != nil {
			if b, err := json.Marshal(contractNorm); err == nil {
				_ = os.WriteFile(filepath.Join(stageDir, "contracts-normalized.json"), b, 0o644)
			}
		}
	}
	if !ok {
		_ = os.RemoveAll(stageDir)
		return false
	}
	_ = os.RemoveAll(cacheDir)
	if err := os.Rename(stageDir, cacheDir); err != nil {
		_ = os.RemoveAll(stageDir)
		return false
	}
	return true
}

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

func logShadow(cacheRoot string, rec map[string]any) {
	_ = os.MkdirAll(cacheRoot, 0o755)
	f, err := os.OpenFile(filepath.Join(cacheRoot, "shadow-log.jsonl"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	rec["ts"] = time.Now().Format("15:04:05")
	b, _ := json.Marshal(rec)
	_, _ = f.Write(append(b, '\n'))
}

func loadHashes(dir string) map[string]string {
	out := map[string]string{}
	b, err := os.ReadFile(filepath.Join(dir, "hashes.json"))
	if err != nil {
		return out
	}
	_ = json.Unmarshal(b, &out)
	return out
}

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

func main() { os.Exit(run()) }

// run is the wrapper entry point. Argument shapes it does not fully
// understand are delegated untouched to the real compiler. For the
// canonical -i/-o/-e/-s invocation it tries, under the cache lock:
// (1) HIT: serve the exact-key snapshot from the same editor session;
// (2) MERGE-SERVE: previous-space incremental merge (tryMergeServe);
// (3) FULL: delegate to the real compiler and store a new snapshot.
// The registration gate (regGateOK) guards both (1) and (2); see there.
func run() int {
	exePath, _ := os.Executable()
	exeDir := filepath.Dir(exePath)
	realExe := filepath.Join(exeDir, "fccompile_external.real.exe")
	if _, err := os.Stat(realExe); err != nil {
		alt := filepath.Join(exeDir, "fccompile.exe")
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
	key := computeKey(cwd, args, hashes)
	cacheRoot := filepath.Join(exeDir, ".fc-cache")
	if d, err := os.UserCacheDir(); err == nil && d != "" {
		cacheRoot = filepath.Join(d, "craftland-fccompile-cache")
	}
	_ = os.MkdirAll(cacheRoot, 0o755)
	lockPath := filepath.Join(cacheRoot, ".lock")
	if !acquireLock(lockPath) {
		logf("lock wait timed out, delegating (no cache)")
		code, _, _ := fullCompile(realExe, args, cwd, egenAbs)
		return code
	}
	defer os.Remove(lockPath)
	if !hashesComplete {
		logf("input hashing incomplete; compiling without cache")
		code, _, _ := fullCompile(realExe, args, cwd, egenAbs)
		return code
	}
	cacheDir := filepath.Join(cacheRoot, key)
	ppid := os.Getppid()
	bad := symbolBad(egenAbs)
	// HIT path: same session, same project, same editorGen generation, valid snapshot.
	if meta, ok := loadMeta(cacheDir); ok && meta.ParentPID == ppid && meta.ParentPID != 0 && meta.Cwd == cwd && !bad && regGateOK(cacheDir, egenAbs, cwd) {
		snapCompiled := filepath.Join(cacheDir, "compiled")
		snapEgen := filepath.Join(cacheDir, "editorGen")
		if !symbolBad(snapEgen) && egenFingerprint(snapEgen) == egenFingerprint(egenAbs) {
			if _, err := loadManifest(filepath.Join(snapCompiled, "ScriptManifest.json")); err == nil {
				clearCompiledDir(outAbs)
				if err := copyTreeDir(snapCompiled, outAbs); err == nil {
					if _, err2 := loadManifest(filepath.Join(outAbs, "ScriptManifest.json")); err2 == nil {
						if b, err3 := os.ReadFile(filepath.Join(cacheDir, "stdout.bin")); err3 == nil {
							_, _ = os.Stdout.Write(b)
						}
						if b, err3 := os.ReadFile(filepath.Join(cacheDir, "stderr.bin")); err3 == nil {
							_, _ = os.Stderr.Write(b)
						}
						logShadow(cacheRoot, map[string]any{"verdict": verdictHit, "key": key[:12], "wrapper": wrapperVersion})
						return meta.Exit
					}
				}
				logf("HIT snapshot invalid or copy failed; falling through")
			}
		}
	}
	prevDir, _, hasPrev := latestPrevSnapshot(cacheRoot, cwd, key)
	// MERGE-SERVE attempt (previous-space; only with a previous snapshot of
	// this project whose editorGen is good, and a good current generation).
	mergeEgenOK := hasPrev && !bad && !symbolBad(filepath.Join(prevDir, "editorGen"))
	if mergeEgenOK {
		fp := egenFingerprint(filepath.Join(prevDir, "editorGen"))
		mergeEgenOK = fp != "" && fp == egenFingerprint(egenAbs)
		mergeEgenOK = mergeEgenOK && regGateOK(prevDir, egenAbs, cwd)
	}
	if mergeEgenOK {
		prevHashes := loadHashes(prevDir)
		mergedDir, isoOut, isoErr, verdict, detail := tryMergeServe(cwd, vals, hasFlags, outAbs, egenAbs, prevDir, prevHashes, hashes)
		if mergedDir != "" {
			// Prev-space output is consistent only with the snapshot's own
			// editorGen: restore it over the freshly generated one.
			if err := restoreEgen(filepath.Join(prevDir, "editorGen"), egenAbs); err != nil {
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
				meta := Meta{Key: key, Cwd: cwd, ParentPID: ppid, Time: time.Now().Format(time.RFC3339), Exit: 0, RegHash: regFingerprint(cwd)}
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
	code, outBuf, errBuf := fullCompile(realExe, args, cwd, egenAbs)
	if code == 0 && !bad {
		meta := Meta{Key: key, Cwd: cwd, ParentPID: ppid, Time: time.Now().Format(time.RFC3339), Exit: code, RegHash: regFingerprint(cwd)}
		storeSnapshot(cacheDir, meta, hashes, outAbs, egenAbs, outBuf, errBuf, normalizedContractHashes(cwd))
		if !hasPrev {
			logShadow(cacheRoot, map[string]any{"verdict": verdictBaselineStored, "key": key[:12], "wrapper": wrapperVersion, "fullSec": round1(time.Since(t0).Seconds())})
		}
	}
	return code
}

func round1(f float64) float64 {
	return float64(int(f*10+0.5)) / 10
}
