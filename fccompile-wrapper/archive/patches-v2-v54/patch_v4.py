import pathlib
p = pathlib.Path(r'C:\Users\hoangtuan.ngo_ctv\AppData\Local\Temp\opencode\craftland-perf\wrapper-src\main.go')
s = p.read_text()
old = """	code := runReal()
	if code != 0 && bytes.Contains(errBuf.Bytes(), []byte("new file stream error")) {
		// EditorGen may have been flushed late (project still loading).
		// Re-prepare root streams and retry the real compile once.
		logf("stream error on first attempt; re-preparing and retrying")
		prepRootStreams(cwd, egenAbs)
		code = runReal()
	}"""
new = """	code := runReal()
	// EditorGen may have been flushed late (project still loading), so the
	// first attempt can fail on a missing root .fcc stream. Re-prepare and
	// retry with backoff (stream errors go to stdout or stderr depending on
	// compiler path; check both buffers).
	backoffs := []time.Duration{1 * time.Second, 2500 * time.Millisecond}
	for attempt := 0; code != 0 && attempt < len(backoffs); attempt++ {
		combined := append(outBuf.Bytes(), errBuf.Bytes()...)
		if !bytes.Contains(combined, []byte("new file stream error")) {
			break
		}
		logf("stream error (attempt %d failed); waiting %s, re-preparing, retrying", attempt+1, backoffs[attempt])
		time.Sleep(backoffs[attempt])
		copiedStreams = append(copiedStreams, prepRootStreams(cwd, egenAbs)...)
		code = runReal()
	}"""
assert old in s, 'anchor retry not found'
s = s.replace(old, new)
p.write_text(s)
print('patched v4')