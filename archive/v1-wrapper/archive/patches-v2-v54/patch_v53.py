import pathlib, re
p = pathlib.Path(r'C:\Users\hoangtuan.ngo_ctv\AppData\Local\Temp\opencode\craftland-perf\wrapper-src\main.go')
s = p.read_text()
# 1) remove editorGen hashing block from computeKey (keep egenAbs param unused)
start = s.find('\t// editorGen generation identity:')
end = s.find('\treturn hex.EncodeToString(h.Sum(nil)), nil')
assert start >= 0 and end > start, 'egen block bounds not found'
s = s[:start] + s[end:]
print('removed egen from key')
# 2) restore snap-editorGen copy in restore branch
old = """		// v5: never overwrite editor's fresh editorGen on hit-restore.
"""
assert old in s, 'restore comment anchor missing'
s = s.replace(old, """		_ = copyTree(filepath.Join(cacheDir, "snap-editorGen"), egenAbs)
""", 1)
print('restored editorGen copy on restore branch')
p.write_text(s)
print('patched v5.3')