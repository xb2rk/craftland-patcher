package wrapper

import (
	"crypto/rand"
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
)

// Reviewed toolchains are data. A matching executable alone is insufficient:
// the compiler loads the sibling .fcc tree before compiling the project.
//
//go:embed profiles.json
var profilesJSON []byte

type toolchain struct{ Compiler, Libraries, Mirror string }
type compatibility struct {
	Toolchain                toolchain
	Version, Schema, Adapter string
	Floor                    uint64
	Roles                    map[string]operandRole
}
type operandRole struct {
	Space    string
	Position int
}
type generationRecord struct {
	ID, Parent, Input, Profile, Registry, Stable, Volatile, Manifest string
	Seed, EffectiveSeed                                              uint64
}
type generationContext struct {
	exe          string
	profile      compatibility
	profileHash  string
	registry     semanticRegistry
	encoded      []byte
	registryHash string
	symbol       symbolIdentity
}
type symbolIdentity struct {
	Seed             uint64
	Stable, Volatile string
}

// One wrapper process serves one compiler invocation. Pin one immutable
// context before starting any shard. Never overwrite a running generation.
var processGeneration atomic.Pointer[generationContext]

const registryFile = "registry.json"

func digestBytes(b []byte) string { return fmt.Sprintf("%x", sha256.Sum256(b)) }
func jsonDigest(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return ""
	}
	return digestBytes(b)
}
func readIdentity(eg string) (symbolIdentity, error) {
	b, err := os.ReadFile(filepath.Join(eg, editorGenSymbolName))
	if err != nil {
		return symbolIdentity{}, err
	}
	var doc struct{ NameSpace struct{ UIDSeed *uint64 } }
	if json.Unmarshal(b, &doc) != nil || doc.NameSpace.UIDSeed == nil || *doc.NameSpace.UIDSeed > 1<<53-1 {
		return symbolIdentity{}, fmt.Errorf("invalid_uid_seed")
	}
	s, v := symbolFingerprintParts(b)
	if !symbolPartsParseable(s, v) {
		return symbolIdentity{}, fmt.Errorf("invalid_symbol")
	}
	return symbolIdentity{*doc.NameSpace.UIDSeed, s, v}, nil
}
func readToolchain(exe string) (toolchain, map[string][]byte, []byte, error) {
	var tc toolchain
	hash, err := hashFileHex(exe)
	if err != nil {
		return tc, nil, nil, err
	}
	tc.Compiler = hash
	root := filepath.Dir(exe)
	raw := map[string][]byte{}
	hashes := map[string]string{}
	err = filepath.WalkDir(root, func(path string, e os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if e.IsDir() || !strings.EqualFold(filepath.Ext(path), ".fcc") {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		name := filepath.ToSlash(rel)
		raw[name] = b
		hashes[name] = digestBytes(b)
		return nil
	})
	if err != nil {
		return tc, nil, nil, err
	}
	tc.Libraries = jsonDigest(hashes)
	data, err := os.ReadFile(filepath.Join(root, "BuiltinSymbol.json"))
	if err != nil {
		return tc, nil, nil, err
	}
	tc.Mirror = digestBytes(data)
	return tc, raw, data, nil
}
func reviewedProfiles() []compatibility {
	var list []compatibility
	if json.Unmarshal(profilesJSON, &list) != nil || len(list) == 0 {
		panic("invalid embedded compiler profiles")
	}
	return list
}

var profiles = reviewedProfiles()

func newGeneration(exe, eg string) (*generationContext, error) {
	tc, files, b, err := readToolchain(exe)
	if err != nil {
		return nil, fmt.Errorf("toolchain_unreadable: %w", err)
	}
	var matched *compatibility
	for i := range profiles {
		if profiles[i].Toolchain == tc {
			if matched != nil {
				return nil, fmt.Errorf("ambiguous_profile")
			}
			matched = &profiles[i]
		}
	}
	if matched == nil || matched.Adapter != "fcc-v1" || matched.Schema == "" || matched.Floor == 0 {
		return nil, fmt.Errorf("unreviewed_toolchain")
	}
	s, err := readIdentity(eg)
	if err != nil {
		return nil, err
	}
	r, err := harvestRegistry(files, b, *matched)
	if err != nil {
		return nil, err
	}
	encoded, err := json.Marshal(struct {
		Profile  compatibility
		Registry semanticRegistry
	}{*matched, r})
	if err != nil {
		return nil, err
	}
	return &generationContext{exe: exe, profile: *matched, profileHash: jsonDigest(matched), registry: r, encoded: encoded, registryHash: digestBytes(encoded), symbol: s}, nil
}
func (c *generationContext) compatible(eg string) bool {
	s, err := readIdentity(eg)
	return err == nil && s.Seed == c.symbol.Seed && s.Stable == c.symbol.Stable
}
func (c *generationContext) unchanged() bool {
	tc, _, _, err := readToolchain(c.exe)
	return err == nil && c.profile.Toolchain == tc
}
func (c *generationContext) input(key string) string {
	return jsonDigest([]any{key, c.profileHash, c.registryHash, c.symbol.Seed, c.symbol.Stable})
}
func (c *generationContext) seal(stage string, m *Meta) error {
	eg := filepath.Join(stage, editorGenDirName)
	s, err := readIdentity(eg)
	if err != nil || s.Stable != c.symbol.Stable || s.Seed != c.symbol.Seed || s.Volatile != m.GenerationToken || m.CompilerHash != c.profile.Toolchain.Compiler || !c.unchanged() {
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
	m.Generation = &generationRecord{ID: fmt.Sprintf("%x", nonce), Parent: m.parent, Input: m.Key, Profile: c.profileHash, Registry: c.registryHash, Seed: s.Seed, EffectiveSeed: max(s.Seed, c.profile.Floor), Stable: s.Stable, Volatile: s.Volatile, Manifest: manifest}
	m.Version = currentMetaVersion
	return os.WriteFile(filepath.Join(stage, registryFile), c.encoded, 0600)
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
	c := processGeneration.Load()
	if c == nil {
		return m.Generation == nil
	}
	g := m.Generation
	if g == nil || g.ID == "" || g.Input != m.Key || g.Profile != c.profileHash || g.Registry != c.registryHash || m.CompilerHash != c.profile.Toolchain.Compiler || g.Seed != c.symbol.Seed || g.EffectiveSeed != max(g.Seed, c.profile.Floor) || g.Stable != c.symbol.Stable || g.Volatile != m.GenerationToken {
		return false
	}
	s, err := readIdentity(filepath.Join(dir, editorGenDirName))
	if err != nil || s != (symbolIdentity{g.Seed, g.Stable, g.Volatile}) {
		return false
	}
	for path, want := range map[string]string{registryFile: g.Registry, filepath.Join(compiledDirName, scriptManifestName): g.Manifest} {
		if h, err := hashFileHex(filepath.Join(dir, path)); err != nil || h != want {
			return false
		}
	}
	return true
}
func generationParent(dir string) string {
	if m, ok := loadMeta(dir); ok && m.Generation != nil {
		return m.Generation.ID
	}
	return ""
}
