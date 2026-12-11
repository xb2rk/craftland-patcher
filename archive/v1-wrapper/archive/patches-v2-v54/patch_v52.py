import pathlib
p = pathlib.Path(r'C:\Users\hoangtuan.ngo_ctv\AppData\Local\Temp\opencode\craftland-perf\wrapper-src\main.go')
s = p.read_text()
old = """		time.Sleep(250 * time.Millisecond)
	}
	return nil
}

func cleanupRootStreams"""
new = """		time.Sleep(250 * time.Millisecond)
	}
	// Compiler's builtin-preprocessing path resolves bare package names
	// against the project root first; mirror the editor-gen files there for
	// the duration of the real compile, then clean up what we created.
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

func cleanupRootStreams"""
assert old in s, 'anchor prep tail not found'
s = s.replace(old, new, 1)
p.write_text(s)
print('patched v5.2 restore root prep')