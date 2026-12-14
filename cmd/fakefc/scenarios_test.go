package main

// Fake-compiler scenario tests, ported from
// fake-compiler/run_scenarios.py (12 scenarios). They build the fake
// binary once and drive it against generated mini projects, pinning
// its CLI contract, output layout, determinism, and env knobs.

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"
)

var canonArgs = []string{
	"-i", "Assets",
	"-o", "Temp/UGCLanguage/compiled",
	"-e", "Temp/UGCLanguage/editorGen",
	"-s", "Temp/UGCLanguage/editorGen/EditorGenSymbol.json",
	"-g",
	"-bnd", "-----------boundary-----------",
	"-d",
}

const fixedSuffix = "fake00001"
const regPrefix = "EDITOR_GEN_RESOURCE_REGISTERATION_ID"

func repoRoot(t *testing.T) string {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(wd, "..", "..")
	if data, err := os.ReadFile(filepath.Join(root, "go.mod")); err != nil || !strings.HasPrefix(string(data), "module craftland") {
		t.Fatalf("repo root not found from %s", wd)
	}
	return root
}

func buildFakeExe(t *testing.T) string {
	t.Helper()
	if exe := os.Getenv("FAKE_SCENARIO_EXE"); exe != "" {
		if _, err := os.Stat(exe); err == nil {
			return exe
		}
	}
	exe := filepath.Join(t.TempDir(), "fccompile_external.real.exe")
	cmd := exec.Command("go", "build", "-o", exe, "./cmd/fakefc")
	cmd.Dir = repoRoot(t)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build fake compiler: %v\n%s", err, out)
	}
	return exe
}

func cleanEnv(extra map[string]string) []string {
	var env []string
	for _, kv := range os.Environ() {
		if strings.HasPrefix(kv, "FAKE_") || strings.HasPrefix(kv, "FCC_FAKE_") {
			continue
		}
		env = append(env, kv)
	}
	keys := make([]string, 0, len(extra))
	for k := range extra {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		env = append(env, k+"="+extra[k])
	}
	return env
}

func writeProject(t *testing.T, root string) string {
	t.Helper()
	proj := filepath.Join(root, "proj")
	files := map[string]string{
		"Assets/Scripts/Client_A.fcg":     "import \"Client_B.fcg\"\ngraph ClientA {\n  text = \"hello-a\"\n}\n",
		"Assets/Scripts/Client_B.fcg":     "graph ClientB {\n  text = \"hello-b\"\n}\n",
		"Assets/Contracts/Contract_K.fcc": "contract FakeContract {\n  int x = 1\n}\n",
		"Assets/Prefabs/P.prefab":         "fake prefab placeholder\n",
		"fcconfig.json":                   "{}\n",
	}
	for rel, content := range files {
		p := filepath.Join(proj, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, d := range []string{"Temp/UGCLanguage/editorGen", "Temp/UGCLanguage/compiled"} {
		if err := os.MkdirAll(filepath.Join(proj, filepath.FromSlash(d)), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return proj
}

type runResult struct {
	stdout, stderr string
	code           int
	elapsed        time.Duration
}

func runFake(t *testing.T, exe, proj string, envExtra map[string]string, args ...string) runResult {
	t.Helper()
	if len(args) == 0 {
		args = canonArgs
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, args...)
	cmd.Dir = proj
	cmd.Env = cleanEnv(envExtra)
	var so, se bytes.Buffer
	cmd.Stdout = &so
	cmd.Stderr = &se
	start := time.Now()
	err := cmd.Run()
	elapsed := time.Since(start)
	code := 0
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else {
			t.Fatalf("run fake: %v", err)
		}
	}
	return runResult{stdout: so.String(), stderr: se.String(), code: code, elapsed: elapsed}
}

func baseEnv(work string, extra map[string]string) map[string]string {
	env := map[string]string{
		"FAKE_LOG":            filepath.Join(work, "invocations.jsonl"),
		"FAKE_STATE":          filepath.Join(work, "fake-state.json"),
		"FAKE_SESSION_SUFFIX": fixedSuffix,
	}
	for k, v := range extra {
		env[k] = v
	}
	return env
}

func snapshotTree(t *testing.T, proj string) map[string]string {
	t.Helper()
	out := map[string]string{}
	for _, sub := range []string{"Temp/UGCLanguage/compiled", "Temp/UGCLanguage/editorGen"} {
		base := filepath.Join(proj, filepath.FromSlash(sub))
		if _, err := os.Stat(base); err != nil {
			continue
		}
		_ = filepath.WalkDir(base, func(path string, d os.DirEntry, err error) error {
			if err == nil && !d.IsDir() {
				data, rerr := os.ReadFile(path)
				if rerr != nil {
					return rerr
				}
				rel, _ := filepath.Rel(base, path)
				sum := sha256.Sum256(data)
				out[filepath.ToSlash(rel)] = hex.EncodeToString(sum[:])
			}
			return nil
		})
	}
	return out
}

func readLog(t *testing.T, path string) []map[string]any {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var out []map[string]any
	for dec.More() {
		var rec map[string]any
		if err := dec.Decode(&rec); err != nil {
			// JSONL: fall back to line decode to mirror Python tolerance.
			break
		}
		out = append(out, rec)
	}
	if out == nil {
		for _, line := range strings.Split(string(data), "\n") {
			if strings.TrimSpace(line) == "" {
				continue
			}
			var rec map[string]any
			d2 := json.NewDecoder(strings.NewReader(line))
			d2.UseNumber()
			if err := d2.Decode(&rec); err == nil {
				out = append(out, rec)
			}
		}
	}
	return out
}

func walkJSON(v any, fn func(map[string]any)) {
	switch t := v.(type) {
	case map[string]any:
		fn(t)
		for _, val := range t {
			walkJSON(val, fn)
		}
	case []any:
		for _, item := range t {
			walkJSON(item, fn)
		}
	}
}

func memberNames(entry map[string]any) []string {
	var names []string
	var collect func(v any)
	collect = func(v any) {
		if obj, ok := v.(map[string]any); ok {
			if name, ok := obj["Name"].(string); ok {
				names = append(names, name)
			}
			for kk, vv := range obj {
				if kk != "Name" {
					collect(vv)
				}
			}
		} else if arr, ok := v.([]any); ok {
			for _, item := range arr {
				collect(item)
			}
		}
	}
	for kk, vv := range entry {
		if kk != "ID" && kk != "Name" {
			collect(vv)
		}
	}
	sort.Strings(names)
	return names
}

// symbolSkeleton is the name-only projection of EditorGenSymbol.json:
// namespace name plus per-section sorted [entry name, sorted member
// names] pairs. IDs are dropped, so drift-permuted symbols project equal.
func symbolSkeleton(sym any) any {
	obj, _ := sym.(map[string]any)
	var namespace any
	if ns, ok := obj["NameSpace"].(map[string]any); ok {
		namespace = ns["Name"]
	}
	sections := map[string]any{}
	if obj != nil {
		if spaces, ok := obj["FileSpaces"].([]any); ok {
			for _, fs := range spaces {
				fsObj, ok := fs.(map[string]any)
				if !ok {
					continue
				}
				symsec, _ := fsObj["Symbol"].(map[string]any)
				for section, entries := range symsec {
					bucket, _ := sections[section].([]any)
					if arr, ok := entries.([]any); ok {
						for _, e := range arr {
							if entry, ok := e.(map[string]any); ok {
								bucket = append(bucket, []any{entry["Name"], memberNames(entry)})
							}
						}
					}
					sections[section] = bucket
				}
			}
		}
	}
	for sec, v := range sections {
		bucket := v.([]any)
		sort.Slice(bucket, func(i, j int) bool {
			ni := fmt.Sprintf("%v", bucket[i].([]any)[0])
			nj := fmt.Sprintf("%v", bucket[j].([]any)[0])
			if ni != nj {
				return ni < nj
			}
			return strings.Join(bucket[i].([]any)[1].([]string), "\x00") < strings.Join(bucket[j].([]any)[1].([]string), "\x00")
		})
		if bucket == nil {
			bucket = []any{}
		}
		sections[sec] = bucket
	}
	return map[string]any{"namespace": namespace, "sections": sections}
}

func decodeBlobName(name string) string {
	s := strings.TrimSuffix(name, ".fccb")
	for len(s)%4 != 0 {
		s += "="
	}
	decoded, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		return ""
	}
	return string(decoded)
}

func readJSONFile(t *testing.T, path string) any {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var v any
	if err := json.Unmarshal(data, &v); err != nil {
		t.Fatal(err)
	}
	return v
}

func TestFakeScenarios(t *testing.T) {
	scenarioExe = buildFakeExe(t)
	scenarios := []struct {
		name string
		fn   func(t *testing.T, ctx string)
	}{
		{"plain_compile", scenPlainCompile},
		{"compile_twice_byte_identical", scenCompileTwice},
		{"preserve_incoming_suffix", scenPreserveSuffix},
		{"stream_error_retry", scenStreamError},
		{"missing_symbol", scenMissingSymbol},
		{"fail_mode", scenFailMode},
		{"preview_warning", scenPreviewWarning},
		{"symbol_modes", scenSymbolModes},
		{"delegate_modes", scenDelegateModes},
		{"slow_mode", scenSlowMode},
		{"id_drift", scenIDDrift},
		{"sc_poison", scenSCPoison},
	}
	for _, sc := range scenarios {
		t.Run(sc.name, func(t *testing.T) {
			sc.fn(t, filepath.Join(t.TempDir(), "ctx"))
		})
	}
}

// scenarioExe is built once by TestFakeScenarios and shared by the
// scenario functions (subtests run sequentially).
var scenarioExe string
