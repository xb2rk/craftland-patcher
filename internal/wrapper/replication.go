package wrapper

import (
	"bytes"

	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"craftland/internal/generation"
)

// A proof covers the compiler contract, paired EditorGen symbol, assemblies,
// graph bytes and manifest dependencies.
// Never trust mtime or size. Missing or damaged proof requires a fresh scan.
type replicationProof struct {
	Assemblies string
	Bindings   string
	Graphs     map[string]string
}
type replicationStats struct {
	Reused, Checked int
	Ms              int64
}

const proofFile = "replication-v3.json"

func readProof(dir string) *replicationProof {
	b, err := os.ReadFile(filepath.Join(dir, proofFile))
	if err != nil || len(b) < 32 {
		return nil
	}
	digest := sha256.Sum256(b[32:])
	var p replicationProof
	if !bytes.Equal(digest[:], b[:32]) || json.Unmarshal(b[32:], &p) != nil {
		return nil
	}
	return &p
}
func saveProof(dir string, p *replicationProof) {
	if p == nil {
		return
	}
	b, err := json.Marshal(p)
	if err != nil {
		return
	}
	digest := sha256.Sum256(b)
	f, err := os.CreateTemp(dir, ".replication-*")
	if err != nil {
		return
	}
	defer os.Remove(f.Name())
	_, err = f.Write(append(digest[:], b...))
	if closeErr := f.Close(); err == nil && closeErr == nil {
		_ = os.Rename(f.Name(), filepath.Join(dir, proofFile))
	}
}
func verifyReplication(ctx *generation.Context, dir, editorGen string, prior *replicationProof) (result *replicationProof, stats replicationStats, err error) {
	start := time.Now()
	defer func() { stats.Ms = time.Since(start).Milliseconds() }()
	var symbol []byte
	if editorGen != "" {
		symbol, err = os.ReadFile(filepath.Join(editorGen, generation.EditorGenSymbolName))
		if err != nil && !os.IsNotExist(err) {
			return nil, stats, fmt.Errorf("read paired EditorGen symbol: %w", err)
		}
	}
	symbolDigest := sha256.Sum256(symbol)
	profile, registry := "", ""
	if ctx != nil {
		profile, registry = ctx.ProfileHash, ctx.RegistryHash
	}
	manifest, err := generation.LoadManifest(filepath.Join(dir, scriptManifestName))
	if err != nil {
		return nil, stats, err
	}
	deps, _ := manifest["ScriptDepend"].(map[string]any)
	files, err := os.ReadDir(dir)
	if err != nil {
		return nil, stats, err
	}
	h := sha256.New()
	for _, e := range files {
		if e.IsDir() || !strings.HasSuffix(e.Name(), extFCCB) {
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			return nil, stats, err
		}
		fmt.Fprintf(h, "%q:%x;", e.Name(), sha256.Sum256(b))
	}
	proof := &replicationProof{
		Assemblies: fmt.Sprintf("%x", h.Sum(nil)),
		Bindings:   generation.JsonDigest([]any{profile, registry, symbolDigest}),
		Graphs:     map[string]string{},
	}
	var props, types map[uint64]string
	var editor generation.PartialFields
	for gid, rel := range generation.GraphID2Path(manifest) {
		if !strings.HasSuffix(rel, ".fcg") {
			continue
		}
		if !filepath.IsLocal(gid) || filepath.Base(gid) != gid {
			return nil, stats, fmt.Errorf("invalid graph path")
		}
		b, err := os.ReadFile(filepath.Join(dir, gid))
		if err != nil {
			return nil, stats, err
		}
		if !generation.HasPropertyCall(ctx, b) {
			continue
		}
		entry, _ := deps[gid].(map[string]any)
		dep, err := json.Marshal([]any{rel, entry})
		if err != nil {
			return nil, stats, err
		}
		key := fmt.Sprintf("%x:%x", sha256.Sum256(b), sha256.Sum256(dep))
		proof.Graphs[gid] = key
		if prior != nil && prior.Bindings == proof.Bindings && prior.Assemblies == proof.Assemblies && prior.Graphs[gid] == key {
			stats.Reused++
			continue
		}
		stats.Checked++
		if props == nil {
			props = generation.PropNameIndex(dir)
			types = generation.BuildGenMaps(dir).TypeByID
			editor = generation.ParsePartialFields(symbol)
		}
		if err := generation.ValidateGraphProps(ctx, rel, b, entry, props, types, editor); err != nil {
			return nil, stats, err
		}
	}
	return proof, stats, nil
}

// sameReplication single-sources to generation.SameReplication.
var sameReplication = generation.SameReplication
