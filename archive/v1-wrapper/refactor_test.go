package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCompilerHashOf(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "fake-fccompile.exe")
	content := "fake compiler bytes v1"
	writeTestFile(t, path, content)

	sum := sha256.Sum256([]byte(content))
	want := hex.EncodeToString(sum[:])
	if got := compilerHashOf(path); got != want {
		t.Errorf("compilerHashOf = %q, want %q", got, want)
	}
	if got := compilerHashOf(path); got != want {
		t.Errorf("cached compilerHashOf = %q, want %q", got, want)
	}

	// Rewriting with different content/size must not return the stale hash.
	writeTestFile(t, path, content+"-v2-with-different-length")
	if got := compilerHashOf(path); got == want || got == "" {
		t.Errorf("compilerHashOf after rewrite = %q, want a fresh non-empty hash != %q", got, want)
	}

	if got := compilerHashOf(filepath.Join(dir, "missing.exe")); got != "" {
		t.Errorf("compilerHashOf(missing) = %q, want empty", got)
	}
	if got := compilerHashOf(""); got != "" {
		t.Errorf("compilerHashOf(empty path) = %q, want empty", got)
	}
}

func TestCompilerHashGate(t *testing.T) {
	if verdictFallbackCompilerChanged != "fallback-compiler-changed" {
		t.Errorf("verdictFallbackCompilerChanged = %q, want %q", verdictFallbackCompilerChanged, "fallback-compiler-changed")
	}

	dir := t.TempDir()
	fakeExe := filepath.Join(dir, "fccompile_external.real.exe")
	writeTestFile(t, fakeExe, "compiler-v1-bytes")
	h := compilerHashOf(fakeExe)
	if h == "" {
		t.Fatal("compilerHashOf(fakeExe) returned empty")
	}

	otherExe := filepath.Join(dir, "other.exe")
	writeTestFile(t, otherExe, "compiler-v2-different-bytes")
	otherHash := compilerHashOf(otherExe)

	cases := []struct {
		name string
		meta Meta
		exe  string
		want bool
	}{
		{"matching hash passes", Meta{CompilerHash: h}, fakeExe, true},
		{"meta without CompilerHash never passes", Meta{}, fakeExe, false},
		{"mismatched hash fails", Meta{CompilerHash: otherHash}, fakeExe, false},
		{"garbage hash fails", Meta{CompilerHash: "deadbeef"}, fakeExe, false},
		{"missing compiler fails even with a hash", Meta{CompilerHash: h}, filepath.Join(dir, "nope.exe"), false},
		{"missing compiler and empty meta fails", Meta{}, filepath.Join(dir, "nope.exe"), false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := compilerHashGateOK(tc.meta, tc.exe); got != tc.want {
				t.Errorf("compilerHashGateOK(%+v, %q) = %v, want %v", tc.meta, tc.exe, got, tc.want)
			}
		})
	}

	// Directory form: a snapshot meta without CompilerHash (pre-gate
	// snapshot) must not pass, with the hash it must.
	prevDir := t.TempDir()
	writeMeta := func(m Meta) {
		b, err := json.Marshal(m)
		if err != nil {
			t.Fatal(err)
		}
		writeTestFile(t, filepath.Join(prevDir, "meta.json"), string(b))
	}

	os.Remove(filepath.Join(prevDir, "meta.json"))
	if compilerHashOKForDir(prevDir, fakeExe) {
		t.Errorf("compilerHashOKForDir with no meta = true, want false")
	}

	writeMeta(Meta{Key: "k", RegHash: "r"})
	if compilerHashOKForDir(prevDir, fakeExe) {
		t.Errorf("compilerHashOKForDir with meta lacking CompilerHash = true, want false")
	}

	writeMeta(Meta{Key: "k", RegHash: "r", CompilerHash: h})
	if !compilerHashOKForDir(prevDir, fakeExe) {
		t.Errorf("compilerHashOKForDir with matching CompilerHash = false, want true")
	}

	writeMeta(Meta{Key: "k", RegHash: "r", CompilerHash: otherHash})
	if compilerHashOKForDir(prevDir, fakeExe) {
		t.Errorf("compilerHashOKForDir with stale CompilerHash = true, want false")
	}
}

func TestStoreSnapshotRoundtrip(t *testing.T) {
	root := t.TempDir()
	outAbs := filepath.Join(root, "src-out")
	egenAbs := filepath.Join(root, "src-egen")
	writeTestFile(t, filepath.Join(outAbs, "blob.fccb"), "v1-blob")
	writeTestFile(t, filepath.Join(outAbs, "sub", "nested.txt"), "nested1")
	writeTestFile(t, filepath.Join(egenAbs, "EditorGenSymbol.json"), "{}")

	fakeExe := filepath.Join(root, "fake-real.exe")
	writeTestFile(t, fakeExe, "fake-real-compiler")
	compilerHash := compilerHashOf(fakeExe)
	if compilerHash == "" {
		t.Fatal("compilerHashOf(fakeExe) empty")
	}

	cacheDir := filepath.Join(root, "cache", "snapkey")
	meta1 := Meta{Key: "k1", Cwd: root, ParentPID: 4242, Time: "2026-12-11T00:00:00Z", Exit: 0, RegHash: "r1", CompilerHash: compilerHash}
	hashes1 := map[string]string{"Assets/a.fcg": "h1"}
	if !storeSnapshot(cacheDir, meta1, hashes1, outAbs, egenAbs, []byte("out1"), []byte("err1"), map[string]string{"Assets/C.fcc": "ch1"}) {
		t.Fatal("first storeSnapshot returned false")
	}

	gotMeta, ok := loadMeta(cacheDir)
	if !ok {
		t.Fatal("loadMeta after first store failed")
	}
	if gotMeta != meta1 {
		t.Errorf("meta roundtrip = %+v, want %+v", gotMeta, meta1)
	}
	if b, err := os.ReadFile(filepath.Join(cacheDir, "compiled", "blob.fccb")); err != nil || string(b) != "v1-blob" {
		t.Errorf("compiled/blob.fccb = %q err=%v, want v1-blob", b, err)
	}
	if b, err := os.ReadFile(filepath.Join(cacheDir, "stdout.bin")); err != nil || string(b) != "out1" {
		t.Errorf("stdout.bin = %q err=%v, want out1", b, err)
	}
	if b, err := os.ReadFile(filepath.Join(cacheDir, "stderr.bin")); err != nil || string(b) != "err1" {
		t.Errorf("stderr.bin = %q err=%v, want err1", b, err)
	}
	if got := loadHashes(cacheDir); len(got) != 1 || got["Assets/a.fcg"] != "h1" {
		t.Errorf("loadHashes = %v, want Assets/a.fcg=h1", got)
	}
	if got := loadContractNorm(cacheDir); len(got) != 1 || got["Assets/C.fcc"] != "ch1" {
		t.Errorf("loadContractNorm = %v, want Assets/C.fcc=ch1", got)
	}

	// Second store over the same cache dir must replace the snapshot
	// intact and leave no .old- parking dir or .stage dir behind.
	writeTestFile(t, filepath.Join(outAbs, "blob.fccb"), "v2-blob-changed")
	writeTestFile(t, filepath.Join(outAbs, "extra.txt"), "extra")
	meta2 := Meta{Key: "k2", Cwd: root, ParentPID: 4242, Time: "2026-12-11T01:00:00Z", Exit: 0, RegHash: "r2", CompilerHash: compilerHash}
	hashes2 := map[string]string{"Assets/a.fcg": "h2", "Assets/b.fcg": "h3"}
	if !storeSnapshot(cacheDir, meta2, hashes2, outAbs, egenAbs, []byte("out2"), []byte("err2"), map[string]string{"Assets/C.fcc": "ch2"}) {
		t.Fatal("second storeSnapshot returned false")
	}

	gotMeta, ok = loadMeta(cacheDir)
	if !ok {
		t.Fatal("loadMeta after second store failed")
	}
	if gotMeta != meta2 {
		t.Errorf("meta after overwrite = %+v, want %+v", gotMeta, meta2)
	}
	if b, err := os.ReadFile(filepath.Join(cacheDir, "compiled", "blob.fccb")); err != nil || string(b) != "v2-blob-changed" {
		t.Errorf("compiled/blob.fccb after overwrite = %q err=%v, want v2-blob-changed", b, err)
	}
	if b, err := os.ReadFile(filepath.Join(cacheDir, "compiled", "extra.txt")); err != nil || string(b) != "extra" {
		t.Errorf("compiled/extra.txt = %q err=%v, want extra", b, err)
	}
	if b, err := os.ReadFile(filepath.Join(cacheDir, "stdout.bin")); err != nil || string(b) != "out2" {
		t.Errorf("stdout.bin after overwrite = %q err=%v, want out2", b, err)
	}
	if got := loadHashes(cacheDir); len(got) != 2 || got["Assets/a.fcg"] != "h2" {
		t.Errorf("loadHashes after overwrite = %v, want h2/h3", got)
	}

	parent := filepath.Dir(cacheDir)
	entries, err := os.ReadDir(parent)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.Contains(e.Name(), ".old-") {
			t.Errorf("leftover old snapshot dir %q in %s", e.Name(), parent)
		}
		if strings.HasSuffix(e.Name(), ".stage") {
			t.Errorf("leftover stage dir %q in %s", e.Name(), parent)
		}
	}
	if _, err := os.Stat(cacheDir + ".stage"); !os.IsNotExist(err) {
		t.Errorf("stage dir still exists, stat err = %v", err)
	}
}

func TestSchemaFieldConstants(t *testing.T) {
	cases := []struct {
		schema string
		field  int
		name   string
	}{
		{"Graph", graphFieldID, "ID"},
		{"Graph", graphFieldRules, "Rules"},
		{"Graph", graphFieldVariables, "Variables"},
		{"Graph", graphFieldFunctions, "Functions"},
		{"Graph", graphFieldName, "Name"},
		{"Graph", graphFieldDeclare, "declare"},
		{"Rule", ruleFieldEventType, "EventType"},
		{"Rule", ruleFieldCallerData, "CallerData"},
		{"VarDef", varDefFieldID, "ID"},
		{"VarDef", varDefFieldName, "Name"},
		{"VarDef", varDefFieldTypeID, "TypeID"},
		{"VarDef", varDefFieldValue, "Value"},
		{"FuncCaller", funcCallerFieldID, "ID"},
		{"FuncCaller", funcCallerFieldName, "Name"},
		{"FuncCaller", funcCallerFieldType, "Type"},
		{"FuncCaller", funcCallerFieldParams, "Params"},
		{"FuncCaller", funcCallerFieldSubCallerData, "SubCallerData"},
		{"FuncCaller", funcCallerFieldUseUpvalue, "UseUpvalue"},
		{"FuncCaller", funcCallerFieldParamTypes, "ParamTypes"},
		{"FuncCaller", funcCallerFieldDefParamInfos, "DefParamInfos"},
		{"FuncCaller", funcCallerFieldReturnType, "ReturnType"},
		{"FuncDefParam", funcDefParamFieldIsUpvalue, "IsUpvalue"},
		{"FuncDefParam", funcDefParamFieldType, "Type"},
		{"FuncDefParam", funcDefParamFieldOutType, "OutType"},
		{"VarValue", varValueFieldIsList, "IsList"},
		{"VarValue", varValueFieldListValue, "ListValue"},
		{"VarValue", varValueFieldFuncValue, "FuncValue"},
		{"VarValue", varValueFieldBoolValue, "BoolValue"},
		{"VarValue", varValueFieldIntValue, "IntValue"},
		{"VarValue", varValueFieldFloatValue, "FloatValue"},
		{"VarValue", varValueFieldStringValue, "StringValue"},
		{"VarValue", varValueFieldVector3Value, "Vector3Value"},
		{"VarValue", varValueFieldEntityRefValue, "EntityRefValue"},
		{"VarValue", varValueFieldQuaternionValue, "QuaternionValue"},
		{"VarValue", varValueFieldVector2Value, "Vector2Value"},
		{"VarValue", varValueFieldLocStringValue, "LocStringValue"},
		{"VarValue", varValueFieldIsMap, "IsMap"},
		{"VarValue", varValueFieldMapValue, "MapValue"},
		{"VarValue", varValueFieldIsFuncPoint, "IsFuncPoint"},
		{"VarValue", varValueFieldIsInt64, "IsInt64"},
		{"VarValue", varValueFieldInt64Value, "Int64Value"},
		{"MapValue", mapValueFieldKeys, "Keys"},
		{"MapValue", mapValueFieldValues, "Values"},
		{"Assembly", assemblyFieldCustomTypeMap, "CustomTypeMap"},
		{"Assembly", assemblyFieldCustomEnumData, "CustomEnumData"},
		{"Assembly", assemblyFieldCustomEventData, "CustomEventData"},
		{"Assembly", assemblyFieldCustomAPIData, "CustomAPIData"},
		{"Assembly", assemblyFieldOriginalScriptPath, "OriginalScriptPath"},
		{"TypeTree", typeTreeFieldTypeMap, "TypeMap"},
		{"TypeTree", typeTreeFieldCmpProps, "CmpProps"},
		{"TypeTree", typeTreeFieldComponents, "Components"},
		{"UgcType", ugcTypeFieldDeclare, "Declare"},
		{"UgcType", ugcTypeFieldBaseTypeIDs, "BaseTypeIDs"},
		{"UgcType", ugcTypeFieldAcceptTypeIDs, "AcceptTypeIDs"},
		{"UgcType", ugcTypeFieldID, "ID"},
		{"UgcType", ugcTypeFieldName, "Name"},
		{"UgcType", ugcTypeFieldGenericsID, "GenericsID"},
		{"UgcType", ugcTypeFieldT0ID, "T0ID"},
		{"UgcType", ugcTypeFieldAttributes, "Attributes"},
		{"UgcType", ugcTypeFieldT1ID, "T1ID"},
		{"TypeProp", typePropFieldID, "ID"},
		{"TypeProp", typePropFieldType, "Type"},
		{"TypeProp", typePropFieldDefaultValue, "DefaultValue"},
		{"TypeProp", typePropFieldAttributes, "Attributes"},
		{"TypeProp", typePropFieldName, "Name"},
		{"TypeComp", typeCompFieldID, "ID"},
		{"TypeComp", typeCompFieldProps, "Props"},
		{"TypeComp", typeCompFieldAddables, "Addables"},
		{"TypeComp", typeCompFieldMutuallyExclusives, "MutuallyExclusives"},
		{"EnumType", enumTypeFieldTypeID, "TypeID"},
		{"EnumType", enumTypeFieldItemTypeID, "ItemTypeID"},
		{"EnumType", enumTypeFieldItemData, "ItemData"},
		{"EnumType", enumTypeFieldName, "Name"},
		{"EnumItem", enumItemFieldName, "Name"},
		{"EnumItem", enumItemFieldValue, "Value"},
		{"CustomEvent", customEventFieldID, "ID"},
		{"CustomEvent", customEventFieldName, "Name"},
		{"CustomEvent", customEventFieldArgsType, "ArgsType"},
		{"CustomEvent", customEventFieldAttribute, "Attribute"},
		{"CustomEvent", customEventFieldArgsName, "ArgsName"},
		{"CustomAPI", customAPIFieldAttribute, "Attribute"},
		{"CustomAPI", customAPIFieldID, "ID"},
		{"CustomAPI", customAPIFieldName, "Name"},
		{"CustomAPI", customAPIFieldArgs, "Args"},
		{"CustomAPI", customAPIFieldReturnType, "ReturnType"},
		{"CustomParam", customParamFieldIsOut, "IsOut"},
		{"CustomParam", customParamFieldType, "Type"},
		{"CustomParam", customParamFieldName, "Name"},
	}
	for _, tc := range cases {
		spec, ok := Schemas[tc.schema][tc.field]
		if !ok {
			t.Errorf("Schemas[%q] has no field %d (constant for %q)", tc.schema, tc.field, tc.name)
			continue
		}
		if spec.Name != tc.name {
			t.Errorf("Schemas[%q][%d].Name = %q, want %q", tc.schema, tc.field, spec.Name, tc.name)
		}
	}
}

// TestEgenFingerprintIgnoresSymbolFile pins the fingerprint excluding the symbol file:
// editor-written and compiler-written symbol forms differ byte-wise, while the .fcc
// streams are the stable registration inputs (suffix equality is gated separately).
func TestEgenFingerprintIgnoresSymbolFile(t *testing.T) {
	dir := t.TempDir()
	lib := filepath.Join(dir, "EditorGenLib.fcc")
	sym := filepath.Join(dir, "EditorGenSymbol.json")
	if err := os.WriteFile(lib, []byte("graph Res {}"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(sym, []byte("symbol-v1"), 0o644); err != nil {
		t.Fatal(err)
	}
	fp1 := egenFingerprint(dir)
	if err := os.WriteFile(sym, []byte("symbol-v2-changed"), 0o644); err != nil {
		t.Fatal(err)
	}
	if fp2 := egenFingerprint(dir); fp2 != fp1 {
		t.Fatalf("symbol-only change altered fingerprint: %s -> %s", fp1, fp2)
	}
	if err := os.WriteFile(lib, []byte("graph Res { int x }"), 0o644); err != nil {
		t.Fatal(err)
	}
	if fp3 := egenFingerprint(dir); fp3 == fp1 {
		t.Fatal("lib change did not alter fingerprint")
	}
}

// TestRemapIDInBytes pins byte replacement for registration ID remapping.
func TestRemapIDInBytes(t *testing.T) {
	out, n := remapIDInBytes([]byte("xEDITOR_GEN_RESOURCE_REGISTERATION_IDaaaaay"), "EDITOR_GEN_RESOURCE_REGISTERATION_IDaaaaa", "EDITOR_GEN_RESOURCE_REGISTERATION_IDbbbbb")
	if n != 1 || string(out) != "xEDITOR_GEN_RESOURCE_REGISTERATION_IDbbbbby" {
		t.Fatalf("remap = %q n=%d", out, n)
	}
	if _, n2 := remapIDInBytes([]byte("nothing here"), "EDITOR_GEN_RESOURCE_REGISTERATION_IDaaaaa", "EDITOR_GEN_RESOURCE_REGISTERATION_IDbbbbb"); n2 != 0 {
		t.Fatalf("unexpected replacements: %d", n2)
	}
}

// TestRegistrationRemapPair covers equal, remappable and length-blocked pairs.
func TestRegistrationRemapPair(t *testing.T) {
	mk := func(id string) string {
		dir := t.TempDir()
		body := "{\"Graphs\":[{\"ID\":\"" + id + "\"}]}"
		if err := os.WriteFile(filepath.Join(dir, "EditorGenSymbol.json"), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		return dir
	}
	const pfx = "EDITOR_GEN_RESOURCE_REGISTERATION_ID"
	oldDir := mk(pfx + "aaaaa")
	sameDir := mk(pfx + "aaaaa")
	newDir := mk(pfx + "bbbbb")
	shortDir := mk(pfx + "bbb")
	if _, _, remap, blocked := registrationRemapPair(oldDir, sameDir); remap || blocked {
		t.Fatal("equal IDs must neither remap nor block")
	}
	if _, _, remap, blocked := registrationRemapPair(oldDir, newDir); !remampSafe(remap, blocked) {
		t.Fatal("equal-length differing IDs must be remappable")
	}
	if _, _, remap, blocked := registrationRemapPair(oldDir, shortDir); remap || !blocked {
		t.Fatal("different-length IDs must be blocked")
	}
}

func remampSafe(remap, blocked bool) bool { return remap && !blocked }
