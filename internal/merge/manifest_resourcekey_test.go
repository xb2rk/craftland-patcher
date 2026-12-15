package merge

import (
	"fmt"
	"path/filepath"
	"testing"

	"craftland/internal/generation"
)

// Volatile resource-key enums (EResKey*) get a fresh random ID on every
// editor symbol regeneration, so the same manifest binding carries
// different numbers in two generations (observed PVZ 2026-12-15:
// EResKeyPrefab 369742 -> 694094 between the baseline and edit spawns).
// Manifest remap must match them by unique enum name, never by number.
func TestRemapResourceKeyByNameAcrossRegeneration(t *testing.T) {
	writeSymbol := func(dir, name string, id uint64) {
		writeTestFile(t, filepath.Join(dir, generation.EditorGenSymbolName),
			fmt.Sprintf(`{"FileSpaces":[{"Path":"EditorGenLib.fcc","Symbol":{"Enums":[{"Name":%q,"ID":%d,"Items":[]}]}}]}`,
				name, id))
	}
	setup := func(isoName string, isoID uint64, prevName string, prevID uint64) *manifestRemapper {
		root := t.TempDir()
		isoEgen := filepath.Join(root, "iso", "Temp", "UGCLanguage", generation.EditorGenDirName)
		prevEgen := filepath.Join(root, "prev", generation.EditorGenDirName)
		writeSymbol(isoEgen, isoName, isoID)
		writeSymbol(prevEgen, prevName, prevID)
		ctx := &manifestPhaseCtx{
			isoCompiled:  filepath.Join(root, "iso", "compiled"),
			prevCompiled: filepath.Join(root, "prev", "compiled"),
		}
		return &manifestRemapper{c: ctx, genCtx: generation.ProcessGeneration.Load()}
	}

	t.Run("regenerated id maps by name", func(t *testing.T) {
		r := setup("EResKeyPrefab", 694094, "EResKeyPrefab", 369742)
		entryP := map[string]any{"ComponentItems": []any{float64(369742)}}
		entryI := map[string]any{"ComponentItems": []any{float64(694094)}}
		if !r.remapItems("ComponentItems", entryP, entryI, 0) {
			t.Fatal("resource-key binding rejected after symbol regeneration")
		}
		if got := entryP["ComponentItems"].([]any)[0]; got != float64(369742) {
			t.Fatalf("mapped = %v, want prev id 369742", got)
		}
	})

	t.Run("same id both sides still maps", func(t *testing.T) {
		r := setup("EResKeyPrefab", 369742, "EResKeyPrefab", 369742)
		if pid, ok := r.remapTypeID(369742); !ok || pid != 369742 {
			t.Fatalf("identity remap = %d,%v", pid, ok)
		}
	})

	t.Run("unknown name fails closed", func(t *testing.T) {
		r := setup("EResKeyPrefab", 694094, "EResKeyOther", 369742)
		entryP := map[string]any{"EnumItems": []any{float64(369742)}}
		entryI := map[string]any{"EnumItems": []any{float64(694094)}}
		if r.remapItems("EnumItems", entryP, entryI, 0) {
			t.Fatal("unmatched resource-key name accepted")
		}
	})

	t.Run("declared type ids are not resource keys", func(t *testing.T) {
		r := setup("EResKeyPrefab", 694094, "EResKeyPrefab", 369742)
		r.c.mapsI.TypeByID = map[uint64]string{694094: "SomeType"}
		if _, ok := r.remapResourceKeyID(694094); ok {
			t.Fatal("declared type ID resolved as resource key")
		}
	})
}
