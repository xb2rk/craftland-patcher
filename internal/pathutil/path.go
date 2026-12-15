// Package pathutil normalizes filesystem paths shared by the staging tools.
package pathutil

import "path/filepath"

// Resolve canonicalizes the existing prefix of a proposed output path.
// EvalSymlinks alone leaves missing outputs under Windows short names while
// expanding their existing parents, breaking comparisons with filepath.Rel.
func Resolve(path string) string {
	abs, err := filepath.Abs(path)
	if err != nil {
		return filepath.Clean(path)
	}
	for dir := abs; ; dir = filepath.Dir(dir) {
		if resolved, err := filepath.EvalSymlinks(dir); err == nil {
			if dir == abs {
				return resolved
			}
			suffix, err := filepath.Rel(dir, abs)
			if err == nil {
				return filepath.Join(resolved, suffix)
			}
			return abs
		}
		if filepath.Dir(dir) == dir {
			return abs
		}
	}
}
