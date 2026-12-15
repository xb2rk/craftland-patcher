package merge

import (
	"os"

	"craftland/internal/generation"
	"craftland/internal/store"
)

// RegRemapIDs is the registration-suffix remap pair carrier. The
// type itself lives in internal/generation (shared with isocompile
// without a cycle); this alias keeps merge call sites unchanged.
type RegRemapIDs = generation.RegRemapIDs

// Prepare one immutable copy of the previous symbol for both Studio and
// the new snapshot. Graphs and manifest dependencies use that generation's
// numeric IDs. Only the session registration suffix is rebound. ids is
// the merge engines' registration remap pair: a remap copy is made only
// when both IDs are non-empty and differ.
func StageMergeSymbol(ctx *generation.Context, cacheRoot, previous, compiled string, ids RegRemapIDs) (string, error) {
	dir, err := os.MkdirTemp(cacheRoot, ".e-")
	if err != nil {
		return "", err
	}
	var remap *store.CopyRemap
	if ids.Old != "" && ids.New != "" && ids.Old != ids.New {
		remap = &store.CopyRemap{OldID: ids.Old, NewID: ids.New}
	}
	if err = store.CopyTreeWithRemap(previous, dir, remap); err == nil && remap != nil {
		err = generation.ValidateGenerationBindings(compiled, dir, ctx)
	}
	if err != nil {
		_ = os.RemoveAll(dir)
		return "", err
	}
	return dir, nil
}
