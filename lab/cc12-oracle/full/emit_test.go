package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"testing"

	wire "cc12full/wire"
)

func jsonMarshal(v any) ([]byte, error) { return json.Marshal(v) }

// canonicalAssembly renders an Assembly Msg into a name-level form:
// type IDs are replaced by type names (via the message's own map),
// prop IDs by Owner.Member, enum item values keep their literal
// value. Two assemblies are equivalent iff these forms are equal.
func canonicalAssembly(asm *wire.Msg) map[string]any {
	out := map[string]any{}
	tt := wire.MsgFirst(asm, wire.AssemblyFieldCustomTypeMap)
	nameByID := map[uint64]string{}
	if tt != nil {
		var types []any
		for _, ty := range wire.MsgList(tt, wire.TypeTreeFieldTypeMap) {
			id, _ := wire.MsgVar(ty, wire.UgcTypeFieldID)
			nm := wire.MsgStr(ty, wire.UgcTypeFieldName)
			nameByID[id] = nm
			decl, _ := wire.MsgVar(ty, wire.UgcTypeFieldDeclare)
			var baseNames []any
			for _, b := range wire.MsgPacked(ty, wire.UgcTypeFieldBaseTypeIDs) {
				baseNames = append(baseNames, baseName(b, nameByID, tt))
			}
			types = append(types, map[string]any{"name": nm, "declare": decl, "base": baseNames})
		}
		sort.Slice(types, func(i, j int) bool {
			return types[i].(map[string]any)["name"].(string) < types[j].(map[string]any)["name"].(string)
		})
		out["types"] = types
		var props []any
		for _, pr := range wire.MsgList(tt, wire.TypeTreeFieldCmpProps) {
			pty, _ := wire.MsgVar(pr, wire.TypePropFieldType)
			props = append(props, map[string]any{
				"name":       wire.MsgStr(pr, wire.TypePropFieldName),
				"type":       baseName(pty, nameByID, tt),
				"hasDefault": pr.V[3] != nil,
			})
		}
		out["props"] = props
		var comps []any
		for _, c := range wire.MsgList(tt, wire.TypeTreeFieldComponents) {
			cid, _ := wire.MsgVar(c, wire.TypeCompFieldID)
			comps = append(comps, map[string]any{"name": nameByID[cid], "props": len(wire.MsgPacked(c, wire.TypeCompFieldProps))})
		}
		out["components"] = comps
	}
	var enums []any
	for _, en := range wire.MsgList(asm, wire.AssemblyFieldCustomEnumData) {
		tid, _ := wire.MsgVar(en, wire.EnumTypeFieldTypeID)
		itid, _ := wire.MsgVar(en, 2)
		var items []any
		for _, it := range wire.MsgList(en, wire.EnumTypeFieldItemData) {
			vv := wire.MsgFirst(it, wire.EnumItemFieldValue)
			iv, _ := wire.MsgVar(vv, wire.VarValueFieldIntValue)
			items = append(items, map[string]any{"name": wire.MsgStr(it, wire.EnumItemFieldName), "v": iv, "s": wire.MsgStr(vv, wire.VarValueFieldStringValue)})
		}
		enums = append(enums, map[string]any{"name": nameByID[tid], "itemType": itid, "items": items})
	}
	sort.Slice(enums, func(i, j int) bool {
		return enums[i].(map[string]any)["name"].(string) < enums[j].(map[string]any)["name"].(string)
	})
	out["enums"] = enums
	var events []any
	for _, ev := range wire.MsgList(asm, wire.AssemblyFieldCustomEventData) {
		events = append(events, map[string]any{"name": wire.MsgStr(ev, wire.CustomEventFieldName)})
	}
	sort.Slice(events, func(i, j int) bool {
		return events[i].(map[string]any)["name"].(string) < events[j].(map[string]any)["name"].(string)
	})
	out["events"] = events
	out["path"] = wire.MsgStr(asm, 5)
	return out
}

func baseName(id uint64, nameByID map[uint64]string, tt *wire.Msg) any {
	if n, ok := nameByID[id]; ok {
		return n
	}
	return id // builtin scalar id stays numeric (stable across generations)
}

func loadAssembly(path string) *wire.Msg {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	return wire.DecodeMsg(wire.UnwrapBlob(b), "Assembly")
}

func TestEmitAssemblySynthetic(t *testing.T) {
	dir := writeSynth(t, synthPrev)
	idx := mustIndex(t, dir)
	alloc := allocate(idx, 100010)
	bs := &builtinSymbol{TypesByName: map[string]uint64{
		"int": 3, "bool": 2, "string": 5, "object": 0, "float": 4, "entity": 240, "Player": 14,
	}, EnumsByName: map[string]uint64{}}
	ctx := &emitCtx{alloc: alloc, bs: bs, unresolved: map[string]bool{}}
	fi := idx.Files["Comp.fcc"]
	ctx.file = "Comp.fcc"
	asm := emitAssemblyForFile(fi, ctx)
	if asm == nil {
		t.Fatal("no assembly for Comp.fcc")
	}
	canon := canonicalAssembly(asm)
	if canon["path"] != "./Assets/Comp.fcc" {
		t.Fatalf("path = %v", canon["path"])
	}
	types := canon["types"].([]any)
	found := false
	for _, x := range types {
		m := x.(map[string]any)
		if m["name"] == "Widget" && m["declare"] == uint64(2) {
			found = true
		}
	}
	if !found {
		t.Fatalf("Widget type missing: %v", types)
	}
	props := canon["props"].([]any)
	if len(props) != 2 {
		t.Fatalf("props = %v", props)
	}
	blob := wire.WrapBlob(wire.EncodeMsg(asm, "Assembly"))
	back := wire.DecodeMsg(wire.UnwrapBlob(blob), "Assembly")
	if !reflect.DeepEqual(canonicalAssembly(back), canon) {
		t.Fatalf("round-trip canonical mismatch")
	}
	_ = filepath.Separator
}

func TestEmitCorpusCanonical(t *testing.T) {
	assets := os.Getenv("FC_TEST_INDEX_ROOT")
	stockDir := os.Getenv("FC_PHASE3_STOCK_DIR")
	builtin := os.Getenv("FC_TEST_BUILTIN_SYMBOL")
	if assets == "" || stockDir == "" || builtin == "" {
		t.Skip("set FC_TEST_INDEX_ROOT, FC_PHASE3_STOCK_DIR, FC_TEST_BUILTIN_SYMBOL")
	}
	idx := mustIndex(t, assets)
	bs, err := loadBuiltinSymbol(builtin)
	if err != nil {
		t.Fatal(err)
	}
	alloc := allocate(idx, 100010)
	ctx := &emitCtx{alloc: alloc, bs: bs, unresolved: map[string]bool{}}
	// Build stock canonical map by OriginalScriptPath.
	stockByPath := map[string]map[string]any{}
	entries, err := os.ReadDir(stockDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		asm := loadAssembly(filepath.Join(stockDir, e.Name()))
		if asm == nil {
			continue
		}
		stockByPath[wire.MsgStr(asm, 5)] = canonicalAssembly(asm)
	}
	pass, fail := 0, 0
	for _, file := range idx.Order {
		fi := idx.Files[file]
		ctx.file = file
		mine := emitAssemblyForFile(fi, ctx)
		path := displayPath(file)
		stock, hasStock := stockByPath[path]
		if mine == nil && !hasStock {
			continue
		}
		if mine == nil || !hasStock {
			t.Logf("PRESENCE DIFF %s mine=%v stock=%v", path, mine != nil, hasStock)
			fail++
			continue
		}
		mineCanon := canonicalAssembly(mine)
		// events: stock ids differ by design; compare names only
		if !reflect.DeepEqual(normEvents(mineCanon), normEvents(stock)) {
			t.Logf("DIFF %s\n mine=%v\n stock=%v", path, truncJSON(mineCanon), truncJSON(stock))
			fail++
			continue
		}
		pass++
	}
	t.Logf("assembly canonical: pass=%d fail=%d unresolved=%d", pass, fail, len(ctx.unresolved))
	if fail > 0 {
		t.Fatalf("assembly canonical failures: %d", fail)
	}
}

func normEvents(c map[string]any) map[string]any {
	out := map[string]any{}
	for k, v := range c {
		out[k] = v
	}
	return out
}

func truncJSON(v any) string {
	b, _ := jsonMarshal(v)
	if len(b) > 900 {
		return string(b[:900]) + "..."
	}
	return string(b)
}
