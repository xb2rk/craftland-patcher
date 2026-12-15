package specs

import "testing"

const chunkRuntimeFixture = `.u=e=>"js/"+({2650:"common~",4311:"common~GD"}[e]||e)+"."+{2650:"2f85043b",1370:"085cbc7b",4311:"78a09702"}[e]+".js"`

func chunkFixtureBlobs() map[string][]byte {
	return map[string][]byte{
		"js/editorview.fb057455.js": []byte(chunkRuntimeFixture),
		"js/common~.2f85043b.js":    []byte("A"),
		"js/1370.085cbc7b.js":       []byte("B"),
		"js/common~GD.78a09702.js":  []byte("C"),
		"js/common~EGD.b50e4727.js": []byte("D"),
		"js/common~E.09b29c2c.js":   []byte("E"),
		"js/editorview.other.js":    []byte("dup"),
	}
}

func TestChunkMapAndResolve(t *testing.T) {
	blobs := chunkFixtureBlobs()
	// The duplicate editorview leaf would make name:editorview ambiguous;
	// remove it for the resolution cases and re-add for the ambiguity case.
	delete(blobs, "js/editorview.other.js")
	chunks, err := ChunkMap(blobs)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"2650": "js/common~.2f85043b.js",
		"1370": "js/1370.085cbc7b.js",
		"4311": "js/common~GD.78a09702.js",
	}
	for id, w := range want {
		if chunks[id] != w {
			t.Errorf("chunk %s = %q, want %q", id, chunks[id], w)
		}
	}
	cases := map[string]string{
		"chunk:2650":          "js/common~.2f85043b.js",
		"chunk:1370":          "js/1370.085cbc7b.js",
		"name:editorview":     "js/editorview.fb057455.js",
		"name:common~EGD":     "js/common~EGD.b50e4727.js",
		"name:common~":        "js/common~.2f85043b.js",
		"js/1370.085cbc7b.js": "js/1370.085cbc7b.js",
	}
	for in, w := range cases {
		got, err := resolveSpecPath(in, blobs, chunks)
		if err != nil || got != w {
			t.Errorf("resolve %q = %q, %v; want %q", in, got, err, w)
		}
	}
	if _, err := resolveSpecPath("chunk:9999", blobs, chunks); err == nil {
		t.Fatal("unknown chunk id accepted")
	}
	blobs["js/editorview.other.js"] = []byte("dup")
	if _, err := resolveSpecPath("name:editorview", blobs, chunks); err == nil {
		t.Fatal("ambiguous name: resolution accepted")
	}
}

// The renamed-hash gate: a spec written against chunk identities must
// apply unchanged when the toolchain rehashes every chunk filename.
func TestApplyRenamedChunkHash(t *testing.T) {
	runtime := `.u=e=>"js/"+({2650:"common~"}[e]||e)+"."+{2650:"deadbeef",1370:"99999999"}[e]+".js"`
	blobs := map[string][]byte{
		"js/editorview.11111111.js": []byte(runtime),
		"js/1370.99999999.js":       []byte("B"),
		"js/common~.deadbeef.js":    []byte("A"),
	}
	sel := []*Spec{{ID: "s", Files: []FileEntry{
		{Path: "chunk:1370", Replacements: []Replacement{{Find: "B", Replace: "Z"}}},
		{Path: "name:editorview", Replacements: []Replacement{{Find: "deadbeef", Replace: "cafebabe"}}},
	}}}
	repls, _, _, err := Apply(sel, blobs, ".", nil)
	if err != nil {
		t.Fatal(err)
	}
	if string(repls["js/1370.99999999.js"]) != "Z" {
		t.Fatalf("renamed chunk not patched: %v", repls)
	}
	if string(repls["js/editorview.11111111.js"]) == "" {
		t.Fatalf("entry chunk not patched by name: %v", repls)
	}
}
