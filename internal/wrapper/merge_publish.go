package wrapper

import (
	"os"

	"craftland/internal/generation"
	"craftland/internal/store"
)

// regRemapIDs carries the registration-suffix remap computed by the
// merge engines to the symbol staging step, as typed data (not via
// the observability detail map).
type regRemapIDs struct{ Old, New string }

// Prepare one immutable copy of the previous symbol for both Studio and
// the new snapshot. Graphs and manifest dependencies use that generation's
// numeric IDs. Only the session registration suffix is rebound. ids is
// the merge engines' registration remap pair: a remap copy is made only
// when both IDs are non-empty and differ.
func stageMergeSymbol(ctx *generation.Context, cacheRoot, previous, compiled string, ids regRemapIDs) (string, error) {
	dir, err := os.MkdirTemp(cacheRoot, ".e-")
	if err != nil {
		return "", err
	}
	var remap *store.CopyRemap
	if ids.Old != "" && ids.New != "" && ids.Old != ids.New {
		remap = &store.CopyRemap{OldID: ids.Old, NewID: ids.New}
	}
	if err = store.CopyTreeWithRemap(previous, dir, remap); err == nil && remap != nil {
		err = validateGenerationBindings(compiled, dir, ctx)
	}
	if err != nil {
		_ = os.RemoveAll(dir)
		return "", err
	}
	return dir, nil
}

func copyMergedOutput(src, dest string) error {
	store.ClearCompiledDir(dest, scriptManifestName)
	return store.CopyTreeDir(src, dest)
}
