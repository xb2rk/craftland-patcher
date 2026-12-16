package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	wire "cc12full/wire"
)

func truncStr(s string, n int) string {
	if len(s) > n {
		return s[:n] + "..."
	}
	return s
}

// canonicalGraphKey renders a Graph Msg to a name-level string for
// comparison: numeric IDs that are generation-local are dropped,
// stable builtin IDs (scalars, opcodes the dumps verified) are kept
// as-is because both sides use the same tables.
func canonicalGraphKey(g *wire.Msg) string {
	var b strings.Builder
	fmt.Fprintf(&b, "G|%s|decl=%v\n", wire.MsgStr(g, wire.GraphFieldName), firstVar(g, 6))
	var varLines []string
	for _, v := range wire.MsgList(g, wire.GraphFieldVariables) {
		varLines = append(varLines, fmt.Sprintf("V %s|%s|t=%v|d=%s\n",
			wire.MsgStr(v, wire.VarDefFieldID), wire.MsgStr(v, wire.VarDefFieldName),
			firstVar(v, wire.VarDefFieldTypeID), canonVarValue(wire.MsgFirst(v, wire.VarDefFieldValue))))
	}
	sort.Strings(varLines)
	for _, l := range varLines {
		b.WriteString(l)
	}
	var funcLines []string
	for _, f := range wire.MsgList(g, wire.GraphFieldFunctions) {
		funcLines = append(funcLines, "F "+canonCaller(f)+"\n")
	}
	sort.Strings(funcLines)
	for _, l := range funcLines {
		b.WriteString(l)
	}
	for _, r := range wire.MsgList(g, wire.GraphFieldRules) {
		et, _ := wire.MsgVar(r, 1)
		fmt.Fprintf(&b, "R et=%d|%s\n", et, canonCaller(wire.MsgFirst(r, 2)))
	}
	return b.String()
}

func firstVar(m *wire.Msg, f int) any {
	if v, ok := wire.MsgVar(m, f); ok {
		return v
	}
	return nil
}

func canonCaller(c *wire.Msg) string {
	if c == nil {
		return "<nil>"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "C(%s|%s|t=%v|r=%v|p=[",
		wire.MsgStr(c, wire.FuncCallerFieldID), wire.MsgStr(c, wire.FuncCallerFieldName),
		firstVar(c, wire.FuncCallerFieldType), firstVar(c, wire.FuncCallerFieldReturnType))
	for i, p := range wire.MsgList(c, wire.FuncCallerFieldParams) {
		if i > 0 {
			b.WriteByte(';')
		}
		b.WriteString(canonVarValue(p))
	}
	b.WriteString("]|s=[")
	for i, s := range wire.MsgList(c, wire.FuncCallerFieldSubCallerData) {
		if i > 0 {
			b.WriteByte(';')
		}
		b.WriteString(canonCaller(s))
	}
	b.WriteString("])")
	return b.String()
}

func canonVarValue(v *wire.Msg) string {
	if v == nil {
		return "-"
	}
	var parts []string
	for f := 1; f <= 20; f++ {
		for _, x := range v.V[f] {
			switch t := x.(type) {
			case *wire.Msg:
				if f == wire.VarValueFieldFuncValue || f == 3 {
					parts = append(parts, "F:"+canonCaller(t))
				} else {
					parts = append(parts, "M")
				}
			case uint64:
				parts = append(parts, "u"+itoa(int(f))+"="+itoa64(t))
			case string:
				parts = append(parts, "s"+itoa(int(f))+"="+t)
			case []uint64:
				parts = append(parts, "p"+itoa(int(f)))
			default:
				parts = append(parts, "x"+itoa(int(f)))
			}
		}
		// list values nested
		if f == wire.VarValueFieldListValue {
			var inner []string
			for _, item := range wire.MsgList(v, f) {
				inner = append(inner, canonVarValue(item))
			}
			parts = append(parts, "L["+strings.Join(inner, ";")+"]")
		}
	}
	if len(parts) == 0 {
		return "<empty>"
	}
	return strings.Join(parts, ",")
}

func itoa(i int) string {
	if i == 0 {
		return "0"
	}
	neg := i < 0
	if neg {
		i = -i
	}
	var d []byte
	for i > 0 {
		d = append([]byte{byte('0' + i%10)}, d...)
		i /= 10
	}
	if neg {
		d = append([]byte{'-'}, d...)
	}
	return string(d)
}
func itoa64(u uint64) string { return formatUint(u) }
func formatUint(u uint64) string {
	if u == 0 {
		return "0"
	}
	var d []byte
	for u > 0 {
		d = append([]byte{byte('0' + u%10)}, d...)
		u /= 10
	}
	return string(d)
}

func TestEmitGraphSynthetic(t *testing.T) {
	dir := writeSynth(t, synthPrev)
	idx := mustIndex(t, dir)
	bs := &builtinSymbol{TypesByName: map[string]uint64{
		"int": 3, "bool": 2, "string": 5, "object": 0, "float": 4, "entity": 240, "Player": 14,
	}, EnumsByName: map[string]uint64{}}
	alloc := allocate(idx, 100010)
	data, err := os.ReadFile(filepath.Join(dir, "Lib.fcg"))
	if err != nil {
		t.Fatal(err)
	}
	root, _, perr := parsePositioned(string(data))
	if perr != 0 {
		t.Fatalf("parse errors: %d", perr)
	}
	unres := map[string]bool{}
	g := emitGraphFile(idx.Files["Lib.fcg"], root, alloc, bs, idx, unres)
	if g == nil {
		t.Fatal("no graph emitted")
	}
	key := canonicalGraphKey(g)
	t.Log("\n" + key)
	if unres["Lib.fcg:call-type:GetCount"] {
		t.Log("note: call-type unresolved for GetCount (expected until API table lands)")
	}
	if !strings.Contains(key, "G|Lib|") {
		t.Fatalf("graph header missing: %s", key)
	}
	if !strings.Contains(key, "V ./Assets/Lib.fcg:4:3|Count|t=3") && !strings.Contains(key, "|Count|t=3") {
		t.Fatalf("Count variable missing: %s", key)
	}
	if !strings.Contains(key, "SetSelfGraphProperty") {
		t.Fatalf("setter caller missing: %s", key)
	}
	// round-trip through wire encode/decode
	blob := wire.WrapBlob(wire.EncodeMsg(g, "Graph"))
	back := wire.DecodeMsg(wire.UnwrapBlob(blob), "Graph")
	if canonicalGraphKey(back) != key {
		t.Fatalf("round trip mismatch:\n mine=%s\n back=%s", key, canonicalGraphKey(back))
	}
}

func TestEmitGraphCorpus(t *testing.T) {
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
	unres := map[string]bool{}
	// stock canonical by display path: need GraphID2Path from manifest;
	// here we match by Graph Name (unique in corpus) via filename scan.
	stockByName := map[string]*wire.Msg{}
	entries, err := os.ReadDir(stockDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.IsDir() || filepath.Ext(e.Name()) == ".fccb" || e.Name() == "ScriptManifest.json" {
			continue
		}
		g := wire.DecodeMsg(wire.UnwrapBlob(mustRead(filepath.Join(stockDir, e.Name()))), "Graph")
		if g == nil {
			continue
		}
		stockByName[wire.MsgStr(g, wire.GraphFieldName)] = g
	}
	pass, fail := 0, 0
	for _, file := range idx.Order {
		if filepath.Ext(file) != ".fcg" {
			continue
		}
		data, err := os.ReadFile(filepath.Join(assets, filepath.FromSlash(file)))
		if err != nil {
			t.Fatal(err)
		}
		root, _, _ := parsePositioned(string(data))
		fi := idx.Files[file]
		mine := emitGraphFile(fi, root, alloc, bs, idx, unres)
		if mine == nil {
			continue
		}
		stock := stockByName[wire.MsgStr(mine, wire.GraphFieldName)]
		if stock == nil {
			t.Logf("NO STOCK for %s", file)
			fail++
			continue
		}
		mk, sk := canonicalGraphKey(mine), canonicalGraphKey(stock)
		if mk == sk {
			pass++
		} else {
			fail++
			if fail <= 3 {
				i := 0
				for i < len(mk) && i < len(sk) && mk[i] == sk[i] {
					i++
				}
				lo := i - 120
				if lo < 0 {
					lo = 0
				}
				t.Logf("DIFF %s at %d (len mine=%d stock=%d)\n mine...%s\n stock..%s", file, i, len(mk), len(sk),
					truncStr(mk[lo:min(len(mk), i+260)], 500), truncStr(sk[lo:min(len(sk), i+260)], 500))
			}
		}
	}
	t.Logf("graph canonical: pass=%d fail=%d unresolved=%d", pass, fail, len(unres))
}

func mustRead(p string) []byte {
	b, err := os.ReadFile(p)
	if err != nil {
		panic(err)
	}
	return b
}
