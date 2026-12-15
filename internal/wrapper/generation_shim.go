package wrapper

import (
	"crypto/rand"
	"fmt"
	"os"
	"path/filepath"

	"craftland/internal/generation"
)

// Meta-coupled generation helpers that stay wrapper-side: seal
// needs *Meta (the wrapper store type), compatibleSnapshot and
// generationParent read Meta/loadMeta, and seedBuiltinCalls adapts
// the wrapper remap plan to generation.BuiltinPlan. Everything else
// generation-shaped lives in internal/generation (see genalias.go).

// sealContext pins the sealed generation record into m and writes
// registry.json into the staged snapshot. It was the
// generationContext.seal method before the core moved to
// internal/generation; it stays here because its *Meta parameter is
// wrapper store policy, which the generation package must not import.
func sealContext(c *generation.Context, stage string, m *Meta) error {
	eg := filepath.Join(stage, editorGenDirName)
	s, err := readIdentity(eg)
	if err != nil || s.Stable != c.Symbol.Stable || s.Seed != c.Symbol.Seed || s.Volatile != m.GenerationToken || m.CompilerHash != c.Profile.Toolchain.Compiler || !c.Unchanged() {
		return fmt.Errorf("generation changed during build")
	}
	manifest, err := hashFileHex(filepath.Join(stage, compiledDirName, scriptManifestName))
	if err != nil {
		return err
	}
	var nonce [16]byte
	if _, err = rand.Read(nonce[:]); err != nil {
		return err
	}
	m.Generation = &generationRecord{ID: fmt.Sprintf("%x", nonce), Parent: m.parent, Input: m.Key, Profile: c.ProfileHash, Registry: c.RegistryHash, Seed: s.Seed, EffectiveSeed: max(s.Seed, c.Profile.Floor), Stable: s.Stable, Volatile: s.Volatile, Manifest: manifest}
	m.Version = currentMetaVersion
	return os.WriteFile(filepath.Join(stage, registryFile), c.Encoded, 0600)
}

// Earlier full generations remain valid. Merge snapshots written before
// the output and symbol were paired can have internally valid checksums.
func staleMergeBinding(m Meta) bool {
	return m.Version < pairedMergeMetaVersion && m.Generation != nil && m.Generation.Parent != ""
}

func compatibleSnapshot(dir string, m Meta) bool {
	if staleMergeBinding(m) {
		return false
	}
	return generation.CompatibleSnapshot(dir, m.Generation, m.Key, m.CompilerHash, m.GenerationToken)
}

func generationParent(dir string) string {
	if m, ok := loadMeta(dir); ok && m.Generation != nil {
		return m.Generation.ID
	}
	return ""
}

// builtinPlanAdapter exposes the wrapper remap plan through
// generation.BuiltinPlan for SeedBuiltinCalls.
type builtinPlanAdapter struct{ plan *remapPlan }

func (a builtinPlanAdapter) Add(space string, from, to uint64, origin string) error {
	return a.plan.add(space, from, to, origin)
}

func (a builtinPlanAdapter) IDs() map[string]map[uint64]uint64 { return a.plan.ids }

func seedBuiltinCalls(ctx *generationContext, ch changedInfo, dir string, plan *remapPlan) error {
	return generation.SeedBuiltinCalls(ctx, ch.bodyPairs, ch.isoG, ch.rel, dir, builtinPlanAdapter{plan})
}
