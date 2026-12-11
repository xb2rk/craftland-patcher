package main

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

func writeTestFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestDiffHashes(t *testing.T) {
	cur := map[string]string{
		"same.fcg":  "1",
		"mod-b.fcg": "2",
		"mod-a.fcg": "3",
		"add-b.fcg": "4",
		"add-a.fcg": "5",
	}
	prev := map[string]string{
		"same.fcg":  "1",
		"mod-b.fcg": "old",
		"mod-a.fcg": "old",
		"del-b.fcg": "6",
		"del-a.fcg": "7",
	}
	modified, added, deleted := diffHashes(cur, prev)
	if want := []string{"mod-a.fcg", "mod-b.fcg"}; !reflect.DeepEqual(modified, want) {
		t.Errorf("modified = %v, want %v", modified, want)
	}
	if want := []string{"add-a.fcg", "add-b.fcg"}; !reflect.DeepEqual(added, want) {
		t.Errorf("added = %v, want %v", added, want)
	}
	if want := []string{"del-a.fcg", "del-b.fcg"}; !reflect.DeepEqual(deleted, want) {
		t.Errorf("deleted = %v, want %v", deleted, want)
	}

	m2, a2, d2 := diffHashes(nil, nil)
	if len(m2) != 0 || len(a2) != 0 || len(d2) != 0 {
		t.Errorf("empty diff = %v %v %v, want all empty", m2, a2, d2)
	}
}

func TestRegistrationSuffix(t *testing.T) {
	cases := []struct {
		name    string
		content string
		hasFile bool
		want    string
	}{
		{"underscore suffix", "{\"EDITOR_GEN_RESOURCE_REGISTERATION_ID_ABC123\":1}", true, "_ABC123"},
		{"alphanum dash underscore suffix", "{\"EDITOR_GEN_RESOURCE_REGISTERATION_IDabc-9_X\":1}", true, "abc-9_X"},
		{"exact key no suffix", "{\"EDITOR_GEN_RESOURCE_REGISTERATION_ID\":1}", true, ""},
		{"suffix stops at dot", "{\"EDITOR_GEN_RESOURCE_REGISTERATION_ID_1.5\":1}", true, "_1"},
		{"prefix absent", "{\"SOME_OTHER_ID\":1}", true, ""},
		{"missing file", "", false, ""},
		// Documents current behaviour: first textual occurrence wins,
		// wherever it appears in the file.
		{"first occurrence wins", "{\"k\":\"EDITOR_GEN_RESOURCE_REGISTERATION_IDzz\",\"EDITOR_GEN_RESOURCE_REGISTERATION_ID_real\":1}", true, "zz"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			if tc.hasFile {
				writeTestFile(t, filepath.Join(dir, "EditorGenSymbol.json"), tc.content)
			}
			if got := registrationSuffix(dir); got != tc.want {
				t.Errorf("registrationSuffix = %q, want %q", got, tc.want)
			}
		})
	}
}

func makeProj(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for rel, content := range files {
		writeTestFile(t, filepath.Join(dir, filepath.FromSlash(rel)), content)
	}
	return dir
}

func TestRegFingerprintExtFiltering(t *testing.T) {
	base := map[string]string{
		"Assets/a.prefab": "v1",
		"Assets/sub/b.ui": "u1",
		"Assets/c.png":    "png1",
		"Assets/d.scene":  "s1",
		"Assets/e.fab":    "f1",
		"Assets/f.txt":    "t1",
		"Assets/g.mp3":    "mp1",
		"Assets/h.fcg":    "script1",
	}
	fpOf := func(files map[string]string) string {
		dir := makeProj(t, files)
		return regFingerprint(dir, filepath.Join(dir, "Temp", "UGCLanguage", "editorGen"))
	}
	fpBase := fpOf(base)
	if fpBase == "" {
		t.Fatal("regFingerprint returned empty")
	}
	mediaChanged := make(map[string]string, len(base))
	for k, v := range base {
		mediaChanged[k] = v
	}
	mediaChanged["Assets/c.png"] = "png2"
	mediaChanged["Assets/f.txt"] = "t2"
	mediaChanged["Assets/g.mp3"] = "mp2"
	mediaChanged["Assets/h.fcg"] = "script2"
	if got := fpOf(mediaChanged); got != fpBase {
		t.Errorf("png/txt/mp3/fcg changes changed fingerprint; media must be excluded")
	}
	// reg3 semantics: registrable content-only edits keep the fingerprint
	// (registration identity = path set + symbol content).
	contentChanged := make(map[string]string, len(base))
	for k, v := range base {
		contentChanged[k] = v
	}
	contentChanged["Assets/a.prefab"] = "v2-different-content"
	if got := fpOf(contentChanged); got != fpBase {
		t.Errorf("registrable content-only change changed reg3 fingerprint")
	}
	upperAdded := make(map[string]string, len(base))
	for k, v := range base {
		upperAdded[k] = v
	}
	upperAdded["Assets/i.PREFAB"] = "x"
	if got := fpOf(upperAdded); got == fpBase {
		t.Errorf("adding .PREFAB did not change fingerprint")
	}
	emp1 := fpOf(nil)
	emp2 := fpOf(nil)
	if emp1 != emp2 {
		t.Errorf("empty fingerprint unstable")
	}
	if emp1 == fpBase {
		t.Errorf("empty fingerprint equals non-empty fingerprint")
	}
}

func TestNormalizedContractHashStable(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "Assets", "C.fcc")
	writeTestFile(t, path, "// header\ncontract  Foo {\n  int   x = 1 // trailing\n}\n")
	h1 := normalizedContractHash(dir, "Assets/C.fcc")
	if h1 == "" || len(h1) != 64 {
		t.Fatalf("hash = %q, want 64-char sha256 hex", h1)
	}

	writeTestFile(t, path, "/* header\n multi-line */ contract Foo { int x = 1 }\n")
	if h2 := normalizedContractHash(dir, "Assets/C.fcc"); h2 != h1 {
		t.Errorf("comment/whitespace-only change changed hash: %q vs %q", h2, h1)
	}

	writeTestFile(t, path, "contract Foo { int x = 2 }\n")
	if h3 := normalizedContractHash(dir, "Assets/C.fcc"); h3 == h1 {
		t.Errorf("semantic change (x=1 -> x=2) did not change hash")
	}

	if got := normalizedContractHash(dir, "Assets/Nope.fcc"); got != "" {
		t.Errorf("missing file hash = %q, want empty", got)
	}
}

// TestSymbolBad pins symbolBad criteria: missing/truncated symbol file is bad;
// an ERes enum whose items are all empty is bad; valued items are good.
func TestSymbolBad(t *testing.T) {
	mk := func(body string) string {
		dir := t.TempDir()
		if body != "@MISSING@" {
			if err := os.WriteFile(filepath.Join(dir, editorGenSymbolName), []byte(body), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		return dir
	}
	cases := []struct {
		name string
		body string
		want bool
	}{
		{"missing file", "@MISSING@", true},
		{"truncated json", `{"Graphs":[`, true},
		{"empty file", "", true},
		{"eres all empty values", `{"G":{"Name":"EResKey","Items":[{"Value":""},{"Value":""}]}}`, true},
		{"eres with values", `{"G":{"Name":"EResKey","Items":[{"Value":"a"}]}}`, false},
		{"non-eres empty items", `{"G":{"Name":"Other","Items":[{"Value":""}]}}`, false},
		{"no graphs", "{}", false},
	}
	for _, c := range cases {
		if got := symbolBad(mk(c.body)); got != c.want {
			t.Fatalf("%s: symbolBad=%v want %v", c.name, got, c.want)
		}
	}
}

// TestWaitGoodSymbol: a symbol file completed shortly after spawn becomes good
// within the timeout; a permanently bad symbol times out false.
func TestWaitGoodSymbol(t *testing.T) {
	dir := t.TempDir()
	good := "{\"G\":{\"Name\":\"EResKey\",\"Items\":[{\"Value\":\"a\"}]}}"
	go func() {
		time.Sleep(300 * time.Millisecond)
		_ = os.WriteFile(filepath.Join(dir, editorGenSymbolName), []byte(good), 0o644)
	}()
	if !waitGoodSymbol(dir, 5*time.Second) {
		t.Fatal("expected good within timeout after writer completes")
	}
	badDir := t.TempDir()
	if waitGoodSymbol(badDir, 400*time.Millisecond) {
		t.Fatal("missing symbol must stay bad until timeout")
	}
}

// TestRegFingerprintV3: fingerprint = registrable path set + normalized
// symbol content. UI content edits and suffix-only symbol changes keep it;
// symbol content changes and added files change it.
func TestRegFingerprintV3(t *testing.T) {
	mkProj := func(ui string, sym string) string {
		dir := t.TempDir()
		assets := filepath.Join(dir, "Assets")
		egen := filepath.Join(dir, "Temp", "UGCLanguage", "editorGen")
		if err := os.MkdirAll(assets, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(egen, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(assets, "A.ui"), []byte(ui), 0o644); err != nil {
			t.Fatal(err)
		}
		if sym != "@MISSING@" {
			if err := os.WriteFile(filepath.Join(egen, editorGenSymbolName), []byte(sym), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		return dir
	}
	egenOf := func(dir string) string { return filepath.Join(dir, "Temp", "UGCLanguage", "editorGen") }
	fp := func(dir string) string { return regFingerprint(dir, egenOf(dir)) }
	ui1 := `{"root":{"_tag":{"type":"UIRootEntity","resourceId":""},"_entityId":"e1","pos":[10,20],"labelText":"hello","luaScripts":[{"fileId":"f1","fileType":"ugcscript"}]}}`
	ui2 := `{"root":{"_tag":{"type":"UIRootEntity","resourceId":""},"_entityId":"e1","pos":[99,1],"labelText":"changed","luaScripts":[{"fileId":"f2","fileType":"ugcscript"}]}}`
	s1 := `{"NameSpace":{"Name":"ns","ID":0,"UIDSeed":100010},"FileSpaces":[{"Path":"EditorGenLib.fcc","Symbol":{"Enums":[{"Name":"EResKey","Items":[{"Value":"a"}]}],"Graphs":[{"ID":"EDITOR_GEN_RESOURCE_REGISTERATION_IDabc123def","Name":"Res","Props":[{"ID":"EDITOR_GEN_Resourceui","Name":"UI"}]}}}]}`
	s2 := `{"NameSpace":{"Name":"ns","ID":0,"UIDSeed":100010},"FileSpaces":[{"Path":"EditorGenLib.fcc","Symbol":{"Enums":[{"Name":"EResKey","Items":[{"Value":"b"}]}],"Graphs":[{"ID":"EDITOR_GEN_RESOURCE_REGISTERATION_IDabc123def","Name":"Res","Props":[{"ID":"EDITOR_GEN_Resourceui","Name":"UI"}]}}}]}`
	f0 := fp(mkProj(ui1, s1))
	if fp(mkProj(ui2, s1)) != f0 {
		t.Fatal("UI content edit with same symbol must keep reg fingerprint")
	}
	if fp(mkProj(ui1, s2)) == f0 {
		t.Fatal("symbol content change must change reg fingerprint")
	}
	s1b := `{"NameSpace":{"Name":"ns","ID":0,"UIDSeed":100010},"FileSpaces":[{"Path":"EditorGenLib.fcc","Symbol":{"Enums":[{"Name":"EResKey","Items":[{"Value":"a"}]}],"Graphs":[{"ID":"EDITOR_GEN_RESOURCE_REGISTERATION_IDqq111wwww","Name":"Res","Props":[{"ID":"EDITOR_GEN_Resourceui","Name":"UI"}]}}}]}`
	if fp(mkProj(ui1, s1b)) != fp(mkProj(ui1, s1)) {
		t.Fatal("suffix-only symbol change must keep reg fingerprint")
	}
	proj := mkProj(ui1, s1)
	if err := os.WriteFile(filepath.Join(proj, "Assets", "B.ui"), []byte(ui1), 0o644); err != nil {
		t.Fatal(err)
	}
	if fp(proj) == f0 {
		t.Fatal("added registrable file must change reg fingerprint")
	}
	if fp(mkProj(ui1, "@MISSING@")) == f0 {
		t.Fatal("missing symbol must differ from present symbol")
	}
}

// TestSnapSymbolServeOK pins when a bad-symbol snapshot may still HIT-serve:
// only same-session, current symbol good, same .fcc generation, meta flagged.
func TestSnapSymbolServeOK(t *testing.T) {
	cases := []struct{ snapBad, metaBad, curBad, sameGen, wouldRemap, want bool }{
		{false, false, false, false, false, true},
		{true, true, false, true, false, true},
		{true, false, false, true, false, false},
		{true, true, true, true, false, false},
		{true, true, false, false, false, false},
		{true, true, false, true, true, false},
	}
	for i, c := range cases {
		if got := snapSymbolServeOK(c.snapBad, c.metaBad, c.curBad, c.sameGen, c.wouldRemap); got != c.want {
			t.Errorf("case %d: got %v want %v", i, got, c.want)
		}
	}
}

// TestLockNameForCwd: per-project lock names are stable per cwd and differ across projects.
func TestLockNameForCwd(t *testing.T) {
	a1 := lockNameForCwd("C:\"proj")
	a2 := lockNameForCwd("C:\"proj")
	b := lockNameForCwd("C:\"other")
	if a1 != a2 {
		t.Fatalf("same cwd unstable: %q vs %q", a1, a2)
	}
	if a1 == b {
		t.Fatal("different cwd must differ")
	}
	if len(a1) != 21 {
		t.Fatalf("lock name len = %d want 21", len(a1))
	}
}

// TestAcquireCacheLockStaleAndHeartbeat: orphaned lock (old mtime) is reclaimed;
// a held lock keeps its mtime fresh via heartbeat and Release removes the file.
func TestAcquireCacheLockStaleAndHeartbeat(t *testing.T) {
	dir := t.TempDir()
	orphan := filepath.Join(dir, lockNameForCwd("C:\"proj"))
	if err := os.WriteFile(orphan, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-2 * time.Minute)
	if err := os.Chtimes(orphan, old, old); err != nil {
		t.Fatal(err)
	}
	lk, _, ok := acquireCacheLock(orphan)
	if !ok {
		t.Fatal("stale orphan lock must be reclaimed")
	}
	lk.Release()
	if _, err := os.Stat(orphan); !os.IsNotExist(err) {
		t.Fatal("release must remove lock file")
	}
	prev := lockHeartbeatInterval
	lockHeartbeatInterval = 50 * time.Millisecond
	defer func() { lockHeartbeatInterval = prev }()
	livePath := filepath.Join(dir, "live.lock")
	lk2, _, ok2 := acquireCacheLock(livePath)
	if !ok2 {
		t.Fatal("fresh lock acquire failed")
	}
	info1, _ := os.Stat(livePath)
	time.Sleep(220 * time.Millisecond)
	info2, _ := os.Stat(livePath)
	lk2.Release()
	if !info2.ModTime().After(info1.ModTime()) {
		t.Fatal("heartbeat must refresh lock mtime")
	}
}

// TestRegFingerprintSkeleton: editor-format vs compiler-format symbol
// serializations (key order, array order, numeric IDs, UIDSeed) hash equal;
// member renames differ.
func TestRegFingerprintSkeleton(t *testing.T) {
	mk := func(sym string) string {
		dir := t.TempDir()
		egen := filepath.Join(dir, "Temp", "UGCLanguage", "editorGen")
		if err := os.MkdirAll(egen, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(egen, editorGenSymbolName), []byte(sym), 0o644); err != nil {
			t.Fatal(err)
		}
		return dir
	}
	fp := func(sym string) string {
		d := mk(sym)
		return regFingerprint(d, filepath.Join(d, "Temp", "UGCLanguage", "editorGen"))
	}
	base := fp(`{"NameSpace":{"Name":"ns","ID":0,"UIDSeed":100010},"FileSpaces":[{"Path":"EditorGenLib.fcc","Symbol":{"Components":[{"Name":"Player","ID":14,"Props":[{"ID":100008,"Name":"Arg0"}]},{"Name":"Collider","ID":165,"Props":[]}],"Events":[{"ID":100007,"Name":"OnTappedButton"}],"Enums":[{"ID":-5,"Name":"EResFCG","Items":[]}]}}]}`)
	if fp(`{"FileSpaces":[{"Symbol":{"Enums":[{"Items":[],"Name":"EResFCG","ID":777}],"Events":[{"Name":"OnTappedButton","ID":42}],"Components":[{"Props":[],"ID":900,"Name":"Collider"},{"Props":[{"Name":"Arg0","ID":555}],"ID":901,"Name":"Player"}]},"Path":"EditorGenLib.fcc"}],"NameSpace":{"UIDSeed":200000,"ID":9,"Name":"ns"}}`) != base {
		t.Fatal("reordered/re-ided serialization must hash equal")
	}
	if fp(`{"NameSpace":{"Name":"ns","ID":0,"UIDSeed":100010},"FileSpaces":[{"Path":"EditorGenLib.fcc","Symbol":{"Components":[{"Name":"Player","ID":14,"Props":[{"ID":100008,"Name":"ArgRenamed"}]},{"Name":"Collider","ID":165,"Props":[]}],"Events":[{"ID":100007,"Name":"OnTappedButton"}],"Enums":[{"ID":-5,"Name":"EResFCG","Items":[]}]}}]}`) == base {
		t.Fatal("member rename must hash differ")
	}
}

// TestWaitGoodSymbolEarlyExit: a permanently bad but stable symbol returns
// false well before the timeout instead of burning the whole budget.
func TestWaitGoodSymbolEarlyExit(t *testing.T) {
	dir := t.TempDir()
	bad := "not json"
	if err := os.WriteFile(filepath.Join(dir, editorGenSymbolName), []byte(bad), 0o644); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	if waitGoodSymbol(dir, 20*time.Second) {
		t.Fatal("stable bad symbol must not become good")
	}
	if time.Since(start) > 6*time.Second {
		t.Fatal("early exit too slow: " + time.Since(start).String())
	}
}
