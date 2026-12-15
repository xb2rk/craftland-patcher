package wrapper

import "os"

// regRemapIDs carries the registration-suffix remap computed by the
// merge engines to the symbol staging step, as typed data (not via
// the observability detail map).
type regRemapIDs struct{ Old, New string }

// Prepare one immutable copy of the previous symbol for both Studio and
// the new snapshot. Graphs and manifest dependencies use that generation's
// numeric IDs. Only the session registration suffix is rebound. ids is
// the merge engines' registration remap pair: a remap copy is made only
// when both IDs are non-empty and differ.
func stageMergeSymbol(ctx *generationContext, cacheRoot, previous, compiled string, ids regRemapIDs) (string, error) {
	dir, err := os.MkdirTemp(cacheRoot, ".e-")
	if err != nil {
		return "", err
	}
	var remap *copyRemap
	if ids.Old != "" && ids.New != "" && ids.Old != ids.New {
		remap = &copyRemap{OldID: ids.Old, NewID: ids.New}
	}
	if err = copyTreeWithRemap(previous, dir, remap); err == nil && remap != nil {
		err = validateGenerationBindings(compiled, dir, ctx)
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
