import pathlib
p = pathlib.Path(r'C:\Users\hoangtuan.ngo_ctv\AppData\Local\Temp\\opencode\craftland-perf\wrapper-src\main.go')
s = p.read_text()
old = """	copiedStreams := prepRootStreams(cwd, egenAbs)
	defer cleanupRootStreams(cwd, copiedStreams)
	var outBuf, errBuf bytes.Buffer
	cmd := exec.Command(realExe, args...)
	cmd.Dir = cwd
	cmd.Stdout = io.MultiWriter(os.Stdout, &outBuf)
	cmd.Stderr = io.MultiWriter(os.Stderr, &errBuf)
	cmd.Stdin = os.Stdin
	runErr := cmd.Run()
	code := 0
	if runErr != nil {
		if ee, ok := runErr.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else {
			code = 1
		}
	}"""
new = """	copiedStreams := prepRootStreams(cwd, egenAbs)
	defer cleanupRootStreams(cwd, copiedStreams)
	var outBuf, errBuf bytes.Buffer
	runReal := func() int {
		cmd := exec.Command(realExe, args...)
		cmd.Dir = cwd
		cmd.Stdout = io.MultiWriter(os.Stdout, &outBuf)
		cmd.Stderr = io.MultiWriter(os.Stderr, &errBuf)
		cmd.Stdin = os.Stdin
		if err := cmd.Run(); err != nil {
			if ee, ok := err.(*exec.ExitError); ok {
				return ee.ExitCode()
			}
			return 1
		}
		return 0
	}
	code := runReal()
	if code != 0 && bytes.Contains(errBuf.Bytes(), []byte("new file stream error")) {
		// EditorGen may have been flushed late (project still loading).
		// Re-prepare root streams and retry the real compile once.
		logf("stream error on first attempt; re-preparing and retrying")
		prepRootStreams(cwd, egenAbs)
		code = runReal()
	}"""
assert old in s, 'anchor miss-path not found'
s = s.replace(old, new)
old2 = """func prepRootStreams(cwd, egenAbs string) []string {
	entries, err := os.ReadDir(egenAbs)
	if err != nil {
		return nil
	}"""
new2 = """func prepRootStreams(cwd, egenAbs string) []string {
	// Wait briefly for editorGen to stabilize: the editor deletes and
	// regenerates this dir right before spawning, and writes may still be
	// flushing while the project is loading.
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
	entries, err := os.ReadDir(egenAbs)
	if err != nil {
		return nil
	}"""
assert old2 in s, 'anchor prep not found'
s = s.replace(old2, new2)
p.write_text(s)
print('patched v3')