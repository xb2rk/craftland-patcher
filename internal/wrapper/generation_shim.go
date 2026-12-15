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
// generationParent read Meta/loadMeta. (seedBuiltinCalls adapted
// the remap plan for the merge engine; it now lives in
// internal/merge with the remap plan itself.) Everything else
// generation-shaped lives in internal/generation (see genalias.go).

// sealContext pins the sealed generation record into m and writes
// registry.json into the staged snapshot. It was the
// generation.Context.seal method before the core moved to
// internal/generation; it stays here because its *Meta parameter is
// wrapper store policy, which the generation package must not import.
func sealContext(c *generation.Context, stage string, m *Meta) error {
	eg := filepath.Join(stage, editorGenDirName)
	s, err := generation.ReadIdentity(eg)
	if err != nil || s.Stable != c.Symbol.Stable || s.Seed != c.Symbol.Seed || s.Volatile != m.GenerationToken || m.CompilerHash != c.Profile.Toolchain.Compiler || !c.Unchanged() {
		return fmt.Errorf("generation changed during build")
	}
	manifest, err := generation.HashFileHex(filepath.Join(stage, compiledDirName, scriptManifestName))
	if err != nil {
		return err
	}
	var nonce [16]byte
	if _, err = rand.Read(nonce[:]); err != nil {
		return err
	}
	m.Generation = &generation.Record{ID: fmt.Sprintf("%x", nonce), Parent: m.parent, Input: m.Key, Profile: c.ProfileHash, Registry: c.RegistryHash, Seed: s.Seed, EffectiveSeed: max(s.Seed, c.Profile.Floor), Stable: s.Stable, Volatile: s.Volatile, Manifest: manifest}
	m.Version = currentMetaVersion
	return os.WriteFile(filepath.Join(stage, generation.RegistryFile), c.Encoded, 0600)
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
