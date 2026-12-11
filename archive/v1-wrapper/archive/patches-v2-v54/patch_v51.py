import pathlib
p = pathlib.Path(r'C:\Users\hoangtuan.ngo_ctv\AppData\Local\Temp\opencode\craftland-perf\wrapper-src\main.go')
s = p.read_text()
old = 'low == "editorGensymbol.json"'
assert old in s, 'anchor not found'
s = s.replace(old, 'strings.EqualFold(e.Name(), "EditorGenSymbol.json")')
p.write_text(s)
print('patched v5.1 equalfold')