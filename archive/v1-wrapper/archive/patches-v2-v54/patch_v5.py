import pathlib, re
p = pathlib.Path(r'C:\Users\hoangtuan.ngo_ctv\AppData\Local\Temp\opencode\craftland-perf\wrapper-src\main.go')
s = p.read_text()
def rep(old, new, label):
    global s
    assert old in s, f'anchor missing: {label}'
    s = s.replace(old, new, 1)
    print('ok:', label)

# 1) egenAbs before computeKey + new signature arg
rep("""	cwd, _ := os.Getwd()
	key, err := computeKey(cwd, exeDir, realExe, args, inArg)""",
"""	cwd, _ := os.Getwd()
	egenAbs := filepath.Join(cwd, egenRel)
	key, err := computeKey(cwd, exeDir, realExe, args, inArg, egenAbs)""", 'call site')
# remove later duplicate egenAbs definition (keep outAbs line)
rep("""	outAbs := filepath.Join(cwd, outRel)
	egenAbs := filepath.Join(cwd, egenRel)""",
"""	outAbs := filepath.Join(cwd, outRel)""", 'dedupe egenAbs')

# 2) hit gate: never serve BAD-generation snapshots
rep("""	if _, err := os.Stat(filepath.Join(cacheDir, "meta.json")); err == nil {""",
"""	if _, err := os.Stat(filepath.Join(cacheDir, "meta.json")); err == nil && !symbolBad(egenAbs) {""", 'hit gate')

# 3) restore branch: do not overwrite fresh editorGen
rep("""		_ = copyTree(filepath.Join(cacheDir, "snap-editorGen"), egenAbs)
""", """		// v5: never overwrite editor's fresh editorGen on hit-restore.
""", 'restore no editorGen overwrite')

# 4) miss store gate: don't cache BAD generations
rep("""	if code == 0 {
		storeCache(cacheDir, key, args, outBuf.Bytes(), errBuf.Bytes(), code, outAbs, egenAbs)
	}""",
"""	if code == 0 && !symbolBad(egenAbs) {
		storeCache(cacheDir, key, args, outBuf.Bytes(), errBuf.Bytes(), code, outAbs, egenAbs)
	} else if code == 0 {
		logf("not caching: EResUI symbol values empty (unprepared generation)")
	}""", 'store gate')

# 5) computeKey signature + editorGen hashing before return
rep("""func computeKey(cwd, exeDir, realExe string, args []string, inArg string) (string, error) {""",
"""func computeKey(cwd, exeDir, realExe string, args []string, inArg string, egenAbs string) (string, error) {""", 'key signature')
rep("""	return hex.EncodeToString(h.Sum(nil)), nil
}""",
"""	// editorGen generation identity: symbol/catalog contents are baked into
	// compiled outputs (EResUI Values etc.), so they must be part of the key.
	if entries, err := os.ReadDir(egenAbs); err == nil {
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
			_ = hashFile(h, filepath.Join(egenAbs, n))
		}
	} else {
		fmt.Fprint(h, "egen:missing\\n")
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}""", 'key egen hash')

# 6) symbolBad helper before computeKey
helper = '''// symbolBad reports whether EditorGenSymbol.json contains an EResUI enum
// whose items are ALL empty ("") - an unprepared generation. Compiled outputs
// from such a generation bake empty HudIds and break every CustomUI at runtime.
func symbolBad(egenAbs string) bool {
	data, err := os.ReadFile(filepath.Join(egenAbs, "EditorGenSymbol.json"))
	if err != nil {
		return false
	}
	var root interface{}
	if json.Unmarshal(data, &root) != nil {
		return false
	}
	bad := false
	var walk func(v interface{})
	walk = func(v interface{}) {
		switch t := v.(type) {
		case map[string]interface{}:
			if t["Name"] == "EResUI" {
				if items, ok := t["Items"].([]interface{}); ok && len(items) > 0 {
					allEmpty := true
					for _, it := range items {
						if m, ok := it.(map[string]interface{}); ok {
							if sv, ok := m["Value"].(string); ok && sv != "" {
								allEmpty = false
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

'''
rep("""func computeKey(cwd, exeDir, realExe string, args []string, inArg string, egenAbs string) (string, error) {""",
helper + """func computeKey(cwd, exeDir, realExe string, args []string, inArg string, egenAbs string) (string, error) {""", 'symbolBad helper')

# 7) prepRootStreams -> wait-only (no root copies in v5)
start = s.find('func prepRootStreams')
end = s.find('func cleanupRootStreams')
assert start >= 0 and end > start, 'prep bounds not found'
newprep = '''func prepRootStreams(cwd, egenAbs string) []string {
	// v5: the compiler resolves editorGen streams itself (cwd -> exe dir -> -e dir).
	// Copying editorGen/*.fcc to the project root is NOT part of the editor flow
	// and root copies shadow fresh editorGen (tier 1 wins). Only wait for
	// editorGen writes to flush/stabilize before delegating.
	deadline := time.Now().Add(3 * time.Second)
	prevSig := ""
	for {
		entries, err := os.ReadDir(egenAbs)
		if err == nil {
			sig := ""
			for _, e := range entries {
				if strings.HasSuffix(strings.ToLower(e.Name()), ".fcc") {
					if info, err := e.Info(); err == nil {
						sig += fmt.Sprintf("%s:%d:%d;", e.Name(), info.Size(), info.ModTime().UnixNano())
					}
				}
			}
			if sig != "" && sig == prevSig {
				break
			}
			prevSig = sig
		}
		if time.Now().After(deadline) {
			break
		}
		time.Sleep(250 * time.Millisecond)
	}
	return nil
}

'''
s = s[:start] + newprep + s[end:]
print('ok: prep wait-only')
p.write_text(s)
print('patched v5')