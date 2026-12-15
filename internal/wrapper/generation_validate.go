package wrapper

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Verify the complete staged tree against the planned writes and the pinned
// destination. Unmodified graphs, assemblies and resource tables keep their
// original provenance. Registration rebinding is replayed from the same pair.
func validateCandidate(dir, baseline, editorGen string, planned map[string][]byte, oldRegID, newRegID string, ctx *generationContext) error {
	names, ok := dirFileNames(baseline)
	if !ok {
		return fmt.Errorf("read destination inventory")
	}
	expected := make(map[string]bool, len(names)+len(planned))
	for _, name := range names {
		expected[name] = true
	}
	for name := range planned {
		expected[name] = true
	}
	actual, ok := dirFileNames(dir)
	if !ok || len(actual) != len(expected) {
		return fmt.Errorf("output file set changed")
	}
	for _, name := range actual {
		if !expected[name] {
			return fmt.Errorf("unexpected output file %q", name)
		}
		want, changed := planned[name]
		if !changed {
			var err error
			want, err = os.ReadFile(filepath.Join(baseline, name))
			if err != nil {
				return err
			}
		}
		if oldRegID != "" && newRegID != "" && oldRegID != newRegID {
			want, _ = remapIDInBytes(want, oldRegID, newRegID)
		}
		got, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil || !bytes.Equal(got, want) {
			return fmt.Errorf("output differs from plan at %s", name)
		}
	}
	return validateGenerationBindings(dir, editorGen, ctx)
}

var manifestIDRoles = []struct{ field, space string }{
	{"ComponentItems", "component"}, {"EnumItems", "enum"}, {"EventItems", "event"},
}

func manifestID(v any) (uint64, bool) {
	n, ok := v.(float64)
	return uint64(n), ok && n >= 0 && n <= 1<<53-1 && n == float64(uint64(n))
}

// Validate every graph row including those inherited from the destination.
// Anonymous compiler types have no assembly declaration. Their numbered
// fields are covered by the remap plan and byte provenance.
func validateGenerationBindings(dir, editorGen string, ctx *generationContext) error {
	manifest, err := LoadManifestTyped(filepath.Join(dir, scriptManifestName))
	if err != nil {
		return err
	}
	paths, deps := manifest.GraphID2Path, manifest.ScriptDepend
	if len(paths) == 0 || deps == nil {
		return fmt.Errorf("missing graph inventory")
	}
	types := genMaps(dir)
	events, props := eventIndexByID(dir), propNameIndex(dir)
	keys, partial := resourceKeyIDs(editorGen), readPartialFields(editorGen)
	types = withResourceEnums(types, keys)
	seen := make(map[string]bool, len(paths))
	for gid, rel := range paths {
		if !filepath.IsLocal(gid) || filepath.Base(gid) != gid || !strings.HasSuffix(rel, ".fcg") || seen[rel] {
			return fmt.Errorf("invalid graph binding %q", rel)
		}
		seen[rel] = true
		if path := blobSourcePath(gid); strings.TrimPrefix(path, "./") != strings.TrimPrefix(rel, "./") {
			return fmt.Errorf("%s: graph ID does not bind to source path", rel)
		}
		data, err := os.ReadFile(filepath.Join(dir, gid))
		if err != nil || len(data) == 0 {
			return fmt.Errorf("%s: missing graph", rel)
		}
		entry := deps[gid]
		if entry == nil {
			// LoadManifestTyped converts a non-object row to a nil entry
			// (key preserved); consult Raw to keep the legacy fail-closed
			// invalid-row verdict for such rows (absent/JSON-null rows stay
			// a nil entry, exactly as before).
			if raw := manifestSD(manifest.Raw)[gid]; raw != nil {
				if _, isMap := raw.(map[string]any); !isMap {
					return fmt.Errorf("%s: invalid dependency row", rel)
				}
			}
		}
		if err := validateDependencyRow(entry, paths, dir, types, events, keys, props, partial, ctx); err != nil {
			return fmt.Errorf("%s: %w", rel, err)
		}
		if err := validateGraphEvents(data, events, ctx); err != nil {
			return fmt.Errorf("%s: %w", rel, err)
		}
		if err := validateGraphSignatures(data, types, ctx); err != nil {
			return fmt.Errorf("%s: %w", rel, err)
		}
		if hasPropertyCall(ctx, data) {
			if err := validateGraphProps(ctx, rel, data, entry, props, types.TypeByID); err != nil {
				return err
			}
		}
	}
	for gid, entry := range deps {
		if paths[gid] != "" {
			continue
		}
		if entry == nil || !fileForScript(dir, gid) {
			return fmt.Errorf("orphan dependency row %q", gid)
		}
		if err := validateDependencyRow(entry, paths, dir, types, events, keys, props, partial, ctx); err != nil {
			return err
		}
	}
	return nil
}

// withResourceEnums marks resource-key enum IDs (EResKey*) from the
// paired symbol as resolvable enum types for signature validation.
// Their IDs are volatile across symbol generations and can land
// below the builtin floor, where resolved-by-name checks would
// otherwise reject them as unknown reserved-range types (live case:
// EResKeySprite=26484 in a 2026-12-15 symbol generation).
func withResourceEnums(types GenMaps, keys map[uint64]string) GenMaps {
	if len(keys) == 0 {
		return types
	}
	if types.EnumByTID == nil {
		types.EnumByTID = map[uint64]EnumInfo{}
	}
	for id := range keys {
		if _, ok := types.EnumByTID[id]; !ok {
			types.EnumByTID[id] = EnumInfo{}
		}
	}
	return types
}

func fileForScript(dir, id string) bool {
	if !filepath.IsLocal(id) || filepath.Base(id) != id {
		return false
	}
	info, err := os.Stat(filepath.Join(dir, id+extFCCB))
	return err == nil && info.Mode().IsRegular()
}

// callerKindTag reports the fixed FuncCaller.Type values the compiler
// stamps on project calls (REA GetIFuncCallerFuncTypeID @0x83fce0):
// 55/56 = func-point variable call, 1012/1013 = global/entity,
// 1014/1015 = local, selected by IsStartCor. They are binary constants
// of the pinned profile, never generation-allocated.
func callerKindTag(id uint64) bool {
	switch id {
	case 55, 56, 1012, 1013, 1014, 1015:
		return true
	}
	return false
}

// validateGraphSignatures resolves every signature-space reference in a
// graph. Call-site Type fields must be a registry API ID, a caller-kind
// tag, or a named func-point type; return/parameter types must resolve
// by name (sentinels ^uint64(1)/^uint64(0) are the compiler's void/none
// encodings). Declared functions skip the Type check: anonymous
// func-point types have no name to resolve and are covered by the remap
// plan. Unpinned contexts (unit tests without a generation) skip the
// check entirely, matching the legacy validator behavior.
func validateGraphSignatures(data []byte, types GenMaps, ctx *generationContext) error {
	if ctx == nil {
		return nil
	}
	// Return/parameter types: a name is required only inside the
	// reserved stable range. Custom-range IDs without names are the
	// compiler's anonymous logic types and are legitimate; their
	// correctness is established by the remap plan, not by name lookup.
	resolveType := func(id uint64) bool {
		if id == ^uint64(1) || id == ^uint64(0) {
			return true
		}
		if types.TypeByID[id] != "" || ctx.scalarNames()[id] != "" {
			return true
		}
		// Aliased builtin types are deleted from the single-name table
		// at harvest but remain legitimate references via TypeAliases.
		if len(ctx.registry.TypeAliases[id]) > 0 {
			return true
		}
		// Enum types resolve through the candidate assemblies or the
		// registry enum table. Harvest blanks the name on alias
		// conflicts (e.g. SoundEffectType/SoundEffects share ID 31),
		// so map presence — not a non-empty name — is the resolution.
		if _, ok := types.EnumByTID[id]; ok {
			return true
		}
		if _, ok := ctx.registry.Enums[id]; ok {
			return true
		}
		return !ctx.reservedID(id)
	}
	// check runs pre-order per caller via the shared walker
	// (graphwalk.go); declared roots skip only the Type check.
	check := func(f *Msg, declared bool) error {
		if !declared {
			if id, ok := msgVar(f, funcCallerFieldType); ok && !ctx.registry.APIIDs[id] && !callerKindTag(id) && types.TypeByID[id] == "" {
				return fmt.Errorf("unresolved caller type %d (%s)", id, msgStr(f, funcCallerFieldName))
			}
		}
		if id, ok := msgVar(f, funcCallerFieldReturnType); ok && !resolveType(id) {
			return fmt.Errorf("unresolved return type %d (%s)", id, msgStr(f, funcCallerFieldName))
		}
		for _, id := range msgPacked(f, funcCallerFieldParamTypes) {
			if !resolveType(id) {
				return fmt.Errorf("unresolved param type %d (%s)", id, msgStr(f, funcCallerFieldName))
			}
		}
		for _, d := range msgList(f, funcCallerFieldDefParamInfos) {
			if id, ok := msgVar(d, funcDefParamFieldType); ok && !resolveType(id) {
				return fmt.Errorf("unresolved defparam type %d (%s)", id, msgStr(f, funcCallerFieldName))
			}
			if id, ok := msgVar(d, funcDefParamFieldOutType); ok && !resolveType(id) {
				return fmt.Errorf("unresolved defparam out type %d (%s)", id, msgStr(f, funcCallerFieldName))
			}
		}
		return nil
	}
	g := decodeMsg(unwrapBlob(data), "Graph")
	if g == nil {
		return fmt.Errorf("unreadable graph")
	}
	for _, fn := range msgList(g, graphFieldFunctions) {
		if err := walkFuncTree(fn, true, check); err != nil {
			return err
		}
	}
	for _, r := range msgList(g, graphFieldRules) {
		if err := walkFuncTree(msgFirst(r, ruleFieldCallerData), false, check); err != nil {
			return err
		}
	}
	return nil
}
func validateGraphEvents(data []byte, events map[uint64]string, ctx *generationContext) error {
	g := decodeMsg(unwrapBlob(data), "Graph")
	check := func(id uint64) error {
		if events[id] == "" && !ctx.stableOperand("event", id) {
			return fmt.Errorf("unresolved event %d", id)
		}
		return nil
	}
	for _, r := range msgList(g, graphFieldRules) {
		if id, ok := msgVar(r, ruleFieldEventType); ok {
			if err := check(id); err != nil {
				return err
			}
		}
	}
	var err error
	scanGraphIDs(ctx, g, nil, nil, nil, func(f *Msg) {
		role := ctx.roleOf(f)
		args := msgList(f, funcCallerFieldParams)
		if err == nil && role.Space == "event" && role.Position < len(args) {
			if id, ok := msgVar(args[role.Position], varValueFieldInt64Value); ok {
				err = check(id)
			}
		}
	})
	return err
}

func validateDependencyRow(entry map[string]any, paths map[string]string, dir string, types GenMaps, events, keys, props map[uint64]string, partial partialFields, ctx *generationContext) error {
	scripts, ok := entry["Scripts"].([]any)
	if !ok && entry["Scripts"] != nil {
		return fmt.Errorf("invalid Scripts")
	}
	for _, v := range scripts {
		id, ok := v.(string)
		if !ok || !filepath.IsLocal(id) || filepath.Base(id) != id {
			return fmt.Errorf("invalid script dependency")
		}
		if paths[id] == "" && !fileForScript(dir, id) {
			return fmt.Errorf("missing dependency %s", id)
		}
	}
	for _, role := range manifestIDRoles {
		values, ok := entry[role.field].([]any)
		if !ok && entry[role.field] != nil {
			return fmt.Errorf("invalid %s", role.field)
		}
		for _, v := range values {
			id, ok := manifestID(v)
			if !ok {
				return fmt.Errorf("invalid %s ID", role.field)
			}
			resolved := ctx.stableOperand(role.space, id)
			_, isEnum := types.EnumByTID[id]
			switch role.space {
			case "event":
				resolved = resolved || events[id] != ""
			case "enum":
				resolved = resolved || isEnum || keys[id] != ""
			case "component":
				// Resource-key enums can also appear in ComponentItems.
				resolved = resolved || isEnum || types.TypeByID[id] != "" || keys[id] != ""
			}
			if !resolved {
				return fmt.Errorf("%s has no declaration for %d", role.field, id)
			}
		}
	}
	rows, ok := entry["PartialPropItems"].(map[string]any)
	if !ok && entry["PartialPropItems"] != nil {
		return fmt.Errorf("invalid PartialPropItems")
	}
	for k, v := range rows {
		cid, err := strconv.ParseUint(k, 10, 64)
		ids, ok := v.([]any)
		if err != nil || u64s(cid) != k || !ok {
			return fmt.Errorf("invalid partial owner %q", k)
		}
		for _, raw := range ids {
			pid, valid := manifestID(raw)
			if !valid || !propertyOwnedBy(cid, pid, types.TypeByID, props, partial, ctx) {
				return fmt.Errorf("partial property %v does not belong to %d", raw, cid)
			}
		}
	}
	return nil
}

func propertyOwnedBy(owner, id uint64, types, props map[uint64]string, partial partialFields, ctx *generationContext) bool {
	if p, ok := partial[id]; ok {
		return p.owner == owner && (p.component == types[owner] || ctx.ownerMatches(owner, p.component))
	}
	if p := props[id]; p != "" && types[owner] != "" {
		dot := strings.LastIndexByte(p, '.')
		return dot > 0 && p[:dot] == types[owner]
	}
	if ctx != nil {
		for _, p := range ctx.registry.Properties[int64(id)] {
			dot := strings.LastIndexByte(p, '.')
			if dot > 0 && ctx.ownerMatches(owner, p[:dot]) {
				return true
			}
		}
	}
	return false
}
