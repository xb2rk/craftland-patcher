package pathutil

import "os"

// CopyPreserve copies the file at src to dst, preserving its bytes,
// permission bits, and modification time.
//
// It does not create parent directories for dst; the caller owns
// destination policy (scope checks, parent creation, backup, and
// rollback) and must ensure the destination directory exists.
func CopyPreserve(src, dst string) error {
	data, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	info, err := os.Stat(src)
	if err != nil {
		return err
	}
	if err := os.WriteFile(dst, data, info.Mode().Perm()); err != nil {
		return err
	}
	// WriteFile applies perm only when creating dst; chmod so an
	// existing destination also ends up with the source's bits.
	if err := os.Chmod(dst, info.Mode().Perm()); err != nil {
		return err
	}
	return os.Chtimes(dst, info.ModTime(), info.ModTime())
}
