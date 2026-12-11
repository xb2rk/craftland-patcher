import pathlib
p = pathlib.Path(r'C:\Users\hoangtuan.ngo_ctv\AppData\Local\Temp\opencode\craftland-perf\wrapper-src\main.go')
s = p.read_text()
def rep(old, new, label):
    global s
    assert old in s, 'anchor missing: ' + label
    s = s.replace(old, new, 1)
    print('ok:', label)
rep("""	Exit    int      `json:"exit"`
	StdoutB int      `json:"stdout_bytes"`""",
"""	Exit    int      `json:"exit"`
	StdoutB int      `json:"stdout_bytes"`
	ParentPID int    `json:"parent_pid"`""", 'meta ParentPID field')
rep("""m := meta{Key: key, Args: args, Time: time.Now().Format(time.RFC3339), Exit: code, StdoutB: len(stdout)}""",
"""m := meta{Key: key, Args: args, Time: time.Now().Format(time.RFC3339), Exit: code, StdoutB: len(stdout), ParentPID: os.Getppid()}""", 'store ppid')
rep("""	if _, err := os.Stat(filepath.Join(cacheDir, "meta.json")); err == nil && !symbolBad(egenAbs) {""",
"""	if cacheHitOK(cacheDir) && !symbolBad(egenAbs) {""", 'hit gate ppid')
helper = '''
// cacheHitOK reports whether a stored cache entry may be served: it must
// belong to the same editor session (same parent process). Compiled outputs
// embed session-scoped IDs; serving a previous session's snapshot breaks
// runtime registrations (observed: prefab registration failures after restart).
func cacheHitOK(cacheDir string) bool {
	b, err := os.ReadFile(filepath.Join(cacheDir, "meta.json"))
	if err != nil {
		return false
	}
	var m meta
	if json.Unmarshal(b, &m) != nil {
		return false
	}
	return m.ParentPID != 0 && m.ParentPID == os.Getppid()
}

'''
rep("""func symbolBad(egenAbs string) bool {""", helper + """func symbolBad(egenAbs string) bool {""", 'cacheHitOK helper')
p.write_text(s)
print('patched v5.4')