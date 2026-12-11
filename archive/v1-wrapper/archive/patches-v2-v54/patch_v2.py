import pathlib
p = pathlib.Path(r'C:\Users\hoangtuan.ngo_ctv\AppData\Local\Temp\opencode\craftland-perf\wrapper-src\main.go')
s = p.read_text()
old = """	// Miss: delegate streaming, capture, then store cache on success.
	logf("MISS %s -> real compile", key[:12])
	var outBuf, errBuf bytes.Buffer"""
new = """	// Miss: delegate streaming, capture, then store cache on success.
	logf("MISS %s -> real compile", key[:12])
	// The editor is supposed to place editorGen/*.fcc streams at the project
	// root before spawning; when it does not (observed after cache-hit runs),
	// the real compiler fails instantly with "new file stream error".
	// Replicate that prep here and clean up only files we created.
	copiedStreams := prepRootStreams(cwd, egenAbs)
	defer cleanupRootStreams(cwd, copiedStreams)
	var outBuf, errBuf bytes.Buffer"""
assert old in s, 'anchor1 not found'
s = s.replace(old, new)
helpers = '''
// prepRootStreams copies *.fcc files from the editorGen dir to the project
// root (the compiler opens them there by bare filename). Returns the list of
// files it created (did not pre-exist) so cleanup can remove only those.
func prepRootStreams(cwd, egenAbs string) []string {
	entries, err := os.ReadDir(egenAbs)
	if err != nil {
		return nil
	}
	var created []string
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(strings.ToLower(e.Name()), ".fcc") {
			continue
		}
		dst := filepath.Join(cwd, e.Name())
		_, statErr := os.Stat(dst)
		preExisting := statErr == nil
		data, err := os.ReadFile(filepath.Join(egenAbs, e.Name()))
		if err != nil {
			continue
		}
		if err := os.WriteFile(dst, data, 0o644); err != nil {
			continue
		}
		if !preExisting {
			created = append(created, dst)
		}
	}
	if len(created) > 0 {
		logf("prepared %d root .fcc stream(s)", len(created))
	}
	return created
}

func cleanupRootStreams(cwd string, created []string) {
	for _, f := range created {
		_ = os.Remove(f)
	}
}
'''
anchor = 'func mustExe() string { p, _ := os.Executable(); return p }'
assert anchor in s, 'anchor2 not found'
s = s.replace(anchor, helpers.strip() + '\n\n' + anchor, 1)
p.write_text(s)
print('patched v2')