package wrapper

import "os"

// Prepare one immutable copy of the previous symbol for both Studio and
// the new snapshot. Graphs and manifest dependencies use that generation's
// numeric IDs. Only the session registration suffix is rebound.
func stageMergeSymbol(cacheRoot, previous, compiled string, detail map[string]any) (string, error) {
	dir, err := os.MkdirTemp(cacheRoot, ".e-")
	if err != nil {
		return "", err
	}
	var remap *copyRemap
	oldID, _ := detail["regIDOld"].(string)
	newID, _ := detail["regIDNew"].(string)
	if oldID != "" && newID != "" && oldID != newID {
		remap = &copyRemap{OldID: oldID, NewID: newID}
	}
	if err = copyTreeWithRemap(previous, dir, remap); err == nil && remap != nil {
		err = validateGenerationBindings(compiled, dir)
	}
	if err != nil {
		_ = os.RemoveAll(dir)
		return "", err
	}
	return dir, nil
}

func copyMergedOutput(src, dest string) error {
	clearCompiledDir(dest)
	return copyTreeDir(src, dest)
}
