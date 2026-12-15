package specs

import (
	"strings"
	"testing"
)

// Tricky chunk: braces inside strings, comments, template text and a
// regex character class must not unbalance module spans; a fake
// header inside a string must not become a span; division must not
// be misread as a regex.
const trickyChunk = `(()=>{var m={77677:(e,t,n)=>{const q=a/b/c;const s="} { 123:(e,t,n)=>{";const u=` + "`tpl ${ {a:1} } tail }`" + `;/* } */const re=/[}]/g;if(s){return "image merge: invalid canvas size"}},123:(e,t,n)=>{return "{77677}"}};})()`

func TestExtractWebpackModulesMasking(t *testing.T) {
	spans := ExtractWebpackModules("js/main.js", trickyChunk)
	if len(spans) != 2 {
		t.Fatalf("spans = %+v, want exactly the two real modules", spans)
	}
	if spans[0].ModuleID != 77677 || spans[1].ModuleID != 123 {
		t.Fatalf("module ids = %d,%d", spans[0].ModuleID, spans[1].ModuleID)
	}
	for _, sp := range spans {
		if sp.Unbalanced {
			t.Fatalf("span %d wrongly unbalanced: %+v", sp.ModuleID, sp)
		}
	}
	seg := trickyChunk[spans[0].Start:spans[0].End]
	if !strings.Contains(seg, "image merge: invalid canvas size") {
		t.Fatalf("marker not inside 77677 span: %q", seg)
	}
	if strings.Contains(seg, `return "{77677}"`) {
		t.Fatalf("123 module leaked into 77677 span: %q", seg)
	}
}

func TestExtractWebpackModulesUnbalanced(t *testing.T) {
	spans := ExtractWebpackModules("js/x.js", `9:(e,t)=>{const s="unterminated`)
	if len(spans) != 1 || !spans[0].Unbalanced {
		t.Fatalf("spans = %+v, want one unbalanced span", spans)
	}
}

func sigSpec(find string) *Spec {
	s := &Spec{ID: "s1"}
	e := FileEntry{Path: "js/main.aaaa.js"}
	e.Replacements = []Replacement{{Find: find, Replace: "r", Count: ptrInt(1)}}
	s.Files = []FileEntry{e}
	return s
}

func sigRegistry(disps []SignatureDisposition) *SignatureRegistry {
	return &SignatureRegistry{
		Signatures:   []Signature{{ID: "dc", ModuleIDs: []int{77677}, Markers: []string{"image merge: invalid canvas size"}}},
		Dispositions: disps,
	}
}

func TestEvaluateSignaturesDispositions(t *testing.T) {
	blobs := map[string][]byte{"js/main.aaaa.js": []byte(trickyChunk)}
	insideFind := `return "image merge: invalid canvas size"`
	chunks := map[string]string{}
	patched := []SignatureDisposition{{SignatureID: "dc", Chunk: "js/main.aaaa.js", ModuleID: 77677, Disposition: DispositionPatched}}

	// Declared patched + find inside span: passes with evidence.
	rep := EvaluateSignatures([]*Spec{sigSpec(insideFind)}, blobs, chunks, sigRegistry(patched))
	if len(rep.Hits) != 1 || len(rep.Missing) != 0 || len(rep.Stale) != 0 {
		t.Fatalf("patched: hits=%d missing=%v stale=%v", len(rep.Hits), rep.Missing, rep.Stale)
	}
	if len(rep.Hits[0].PatchedBy) != 1 || rep.Hits[0].PatchedBy[0] != "s1#0" {
		t.Fatalf("patched-by = %v", rep.Hits[0].PatchedBy)
	}

	// Same hit without a declaration: missing, and the report names
	// the in-span evidence so the author can declare patched.
	rep = EvaluateSignatures([]*Spec{sigSpec(insideFind)}, blobs, chunks, sigRegistry(nil))
	if len(rep.Missing) != 1 || !strings.Contains(rep.Missing[0].Missing, "no disposition") {
		t.Fatalf("undeclared: missing = %+v", rep.Missing)
	}

	// Declared patched but the only selected find sits outside the
	// span (different leaf): the declaration is a lie -> missing.
	rep = EvaluateSignatures([]*Spec{sigSpec("not in the chunk at all")}, blobs, chunks, sigRegistry(patched))
	if len(rep.Missing) != 1 || !strings.Contains(rep.Missing[0].Missing, "no selected replacement find") {
		t.Fatalf("false patched: missing = %+v", rep.Missing)
	}

	// Accepted-miss and loader dispositions pass without evidence.
	rep = EvaluateSignatures([]*Spec{sigSpec("nope")}, blobs, chunks, sigRegistry([]SignatureDisposition{
		{SignatureID: "dc", Chunk: "js/main.aaaa.js", ModuleID: 77677, Disposition: DispositionAcceptedMiss, Reason: "documented miss"},
	}))
	if len(rep.Missing) != 0 {
		t.Fatalf("accepted-miss: missing = %+v", rep.Missing)
	}
	rep = EvaluateSignatures([]*Spec{sigSpec("nope")}, blobs, chunks, sigRegistry([]SignatureDisposition{
		{SignatureID: "dc", Chunk: "js/main.aaaa.js", ModuleID: 77677, Disposition: DispositionLoader, LoaderModule: "console-filters"},
	}))
	if len(rep.Missing) != 0 || rep.Hits[0].Reason != "console-filters" {
		t.Fatalf("loader: hits=%+v missing=%v", rep.Hits, rep.Missing)
	}

	// A disposition for a module that never hits is stale.
	stale := append(append([]SignatureDisposition{}, patched...),
		SignatureDisposition{SignatureID: "dc", Chunk: "js/main.aaaa.js", ModuleID: 999, Disposition: DispositionAcceptedMiss, Reason: "never hits"})
	rep = EvaluateSignatures([]*Spec{sigSpec(insideFind)}, blobs, chunks, sigRegistry(stale))
	if len(rep.Stale) != 1 || len(rep.Missing) != 0 {
		t.Fatalf("stale: stale=%v missing=%v", rep.Stale, rep.Missing)
	}
}

func TestEvaluateSignaturesMarkerOnlyHit(t *testing.T) {
	// Same markers under a different module id must also disposition.
	blobs := map[string][]byte{"js/main.aaaa.js": []byte(trickyChunk)}
	reg := &SignatureRegistry{Signatures: []Signature{{ID: "dc2", Markers: []string{"image merge: invalid canvas size"}}}}
	rep := EvaluateSignatures(nil, blobs, nil, reg)
	if len(rep.Hits) != 1 || rep.Hits[0].ModuleID != 77677 || len(rep.Missing) != 1 {
		t.Fatalf("marker-only hit: %+v missing=%v", rep.Hits, rep.Missing)
	}
}

func TestParseSignatureRegistryValidation(t *testing.T) {
	valid := `{"signatures":[{"id":"dc","moduleIds":[77677],"markers":["m"]}],"dispositions":[{"signature":"dc","chunk":"chunk:4311","moduleId":77677,"disposition":"accepted-miss","reason":"ok"}]}`
	if _, err := ParseSignatureRegistry([]byte(valid)); err != nil {
		t.Fatalf("valid registry rejected: %v", err)
	}
	bads := map[string]string{
		"accepted-miss without reason": `{"signatures":[{"id":"dc","moduleIds":[77677]}],"dispositions":[{"signature":"dc","chunk":"chunk:4311","moduleId":77677,"disposition":"accepted-miss"}]}`,
		"loader without module":        `{"signatures":[{"id":"dc","moduleIds":[77677]}],"dispositions":[{"signature":"dc","chunk":"chunk:4311","moduleId":77677,"disposition":"loader"}]}`,
		"unknown signature":            `{"signatures":[{"id":"dc","moduleIds":[77677]}],"dispositions":[{"signature":"nope","chunk":"chunk:4311","moduleId":77677,"disposition":"patched"}]}`,
		"bad disposition value":        `{"signatures":[{"id":"dc","moduleIds":[77677]}],"dispositions":[{"signature":"dc","chunk":"chunk:4311","moduleId":77677,"disposition":"whatever"}]}`,
		"duplicate signature id":       `{"signatures":[{"id":"dc","moduleIds":[1]},{"id":"dc","moduleIds":[2]}],"dispositions":[]}`,
		"empty signature":              `{"signatures":[{"id":"dc"}],"dispositions":[]}`,
		"unknown field":                `{"signatures":[{"id":"dc","moduleIds":[1],"bogus":true}],"dispositions":[]}`,
	}
	for name, doc := range bads {
		if _, err := ParseSignatureRegistry([]byte(doc)); err == nil {
			t.Errorf("%s: accepted, want schema error", name)
		}
	}
}
