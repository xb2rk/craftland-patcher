package wrapper

import (
	"bytes"

	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

// A proof covers the exact assemblies, graph bytes and manifest dependencies.
// Never trust mtime or size. Missing or damaged proof requires a fresh scan.
type replicationProof struct {
	Assemblies string
	Graphs     map[string]string
}
type replicationStats struct {
	Reused, Checked int
	Ms              int64
}

const proofFile = "replication-v2.json"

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
func verifyReplication(dir string, prior *replicationProof) (result *replicationProof, stats replicationStats, err error) {
	ctx := processGeneration.Load()
	start := time.Now()
	defer func() { stats.Ms = time.Since(start).Milliseconds() }()
	manifest, err := loadManifest(filepath.Join(dir, scriptManifestName))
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
	proof := &replicationProof{fmt.Sprintf("%x", h.Sum(nil)), map[string]string{}}
	var props, types map[uint64]string
	for gid, rel := range graphID2Path(manifest) {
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
		if !hasPropertyCall(ctx, b) {
			continue
		}
		entry, _ := deps[gid].(map[string]any)
		dep, err := json.Marshal([]any{rel, entry})
		if err != nil {
			return nil, stats, err
		}
		key := fmt.Sprintf("%x:%x", sha256.Sum256(b), sha256.Sum256(dep))
		proof.Graphs[gid] = key
		if prior != nil && prior.Assemblies == proof.Assemblies && prior.Graphs[gid] == key {
			stats.Reused++
			continue
		}
		stats.Checked++
		if props == nil {
			props = propNameIndex(dir)
			types = genMaps(dir).TypeByID
		}
		if err := validateGraphProps(ctx, rel, b, entry, props, types); err != nil {
			return nil, stats, err
		}
	}
	return proof, stats, nil
}
func validateGraphProps(ctx *generationContext, rel string, b []byte, entry map[string]any, props, types map[uint64]string) error {
	return validateBindings(ctx, rel, b, entry, props, types, false)
}

func validateBindings(ctx *generationContext, rel string, b []byte, entry map[string]any, props, types map[uint64]string, numericOnly bool) error {
	partial, valid := entry["PartialPropItems"].(map[string]any)
	if !valid && entry["PartialPropItems"] != nil {
		return fmt.Errorf("%s: invalid partial property table", rel)
	}
	allowed := map[uint64]bool{}
	for owner, raw := range partial {
		cid, err := strconv.ParseInt(owner, 10, 64)
		if err != nil {
			return err
		}
		ids, valid := raw.([]any)
		if !valid {
			return fmt.Errorf("%s: invalid partial property list", rel)
		}
		for _, v := range ids {
			if id, ok := v.(float64); ok && id >= 0 && id <= 1<<53-1 && float64(uint64(id)) == id {
				if allowed[uint64(id)] && !ctx.reservedID(uint64(id)) {
					return fmt.Errorf("%s: duplicate partial property %.0f", rel, id)
				}
				if !numericOnly && !ctx.reservedID(uint64(cid)) && (types[uint64(cid)] == "" || !strings.HasPrefix(props[uint64(id)], types[uint64(cid)]+".")) {
					return fmt.Errorf("%s: undefined custom property %.0f", rel, id)
				}
				allowed[uint64(id)] = true
			} else {
				return fmt.Errorf("%s: invalid partial property ID", rel)
			}
		}
	}
	g := decodeMsg(unwrapBlob(b), "Graph")
	if g == nil {
		return fmt.Errorf("%s: unreadable graph", rel)
	}
	if err := checkReplicationGraph(ctx, g, props, allowed); err != nil {
		return fmt.Errorf("%s: %w", rel, err)
	}
	return nil
}

// Compare ordered symbolic operands, including cases where a wrong ID
// happens to be another valid property of the same graph.
func sameReplication(ctx *generationContext, a, b *Msg, from, to map[uint64]string) bool {
	refs := func(g *Msg, names map[uint64]string) []string {
		var result []string
		scanGraphIDs(ctx, g, nil, nil, nil, func(f *Msg) {
			if ctx.roleOf(f).Space != "prop" {
				return
			}
			args := msgList(f, funcCallerFieldParams)
			pos := ctx.roleOf(f).Position
			if len(args) <= pos {
				return
			}
			id, ok := msgVar(args[pos], varValueFieldInt64Value)
			if !ok {
				return
			}
			name := names[id]
			if name == "" {
				name = "#" + u64s(id)
			}
			result = append(result, msgStr(f, funcCallerFieldName)+":"+name)
		})
		return result
	}
	return slices.Equal(refs(a, from), refs(b, to))
}

func checkReplicationGraph(ctx *generationContext, g *Msg, props map[uint64]string, allowed map[uint64]bool) error {
	var failure error
	scanGraphIDs(ctx, g, nil, nil, nil, func(f *Msg) {
		if failure != nil || ctx.roleOf(f).Space != "prop" {
			return
		}
		args := msgList(f, funcCallerFieldParams)
		pos := ctx.roleOf(f).Position
		if len(args) <= pos {
			failure = fmt.Errorf("missing replication operand")
			return
		}
		id, ok := msgVar(args[pos], varValueFieldInt64Value)
		if !ok {
			failure = fmt.Errorf("unknown replication operand %s", msgStr(f, funcCallerFieldName))
			return
		}
		if int64(id) > 0 && !ctx.reservedID(id) && !allowed[id] {
			failure = fmt.Errorf("unbound property %d (%s)", id, props[id])
		}
	})
	return failure
}

func hasPropertyCall(ctx *generationContext, data []byte) bool {
	for name, role := range ctx.roles() {
		if role.Space == "prop" && bytes.Contains(data, []byte(name)) {
			return true
		}
	}
	return false
}
