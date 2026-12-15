package specs

import "testing"

func TestScanDuplicatesResolvedCoverage(t *testing.T) {
	window := map[string]string{
		"js/gd.js":   `x("distinctive literal one")`,
		"js/copy.js": `y("distinctive literal one")`,
	}
	a := specWithFinds("sa", map[string][]string{"chunk:4311": {`x("distinctive literal one")`}})
	cover := specWithFinds("sb", map[string][]string{"name:copy": {`z("distinctive literal one")`}})
	resolve := func(p string) string {
		switch p {
		case "chunk:4311":
			return "js/gd.js"
		case "name:copy":
			return "js/copy.js"
		}
		return p
	}
	results, _ := ScanDuplicates([]*Spec{a, cover}, window, 8, 6, resolve)
	if len(results) != 2 {
		t.Fatalf("results = %+v", results)
	}
	for _, r := range results {
		if r.Disposition != "patched-target" {
			t.Fatalf("[%s] resolved coverage must see the sharing replacement, got %+v", r.SpecID, r)
		}
	}
	if results[0].Path != "chunk:4311" || results[0].ResolvedPath != "js/gd.js" {
		t.Fatalf("path fields = %q/%q", results[0].Path, results[0].ResolvedPath)
	}
	// Regression lock: without a resolver, chunk:/name: authored
	// paths never match leaf names and both look uncovered.
	results, _ = ScanDuplicates([]*Spec{a, cover}, window, 8, 6, nil)
	for _, r := range results {
		if r.Disposition != "duplicate-found-unpatched" {
			t.Fatalf("nil resolver: [%s] = %+v, want duplicate-found-unpatched (documents the old false-positive)", r.SpecID, r)
		}
	}
}

func TestDupscanUnallowedClassification(t *testing.T) {
	find := `x("distinctive literal one")`
	results := []DupResult{{
		SpecID: "s1", Path: "chunk:4311", ResolvedPath: "js/gd.js", Index: 0, Find: find,
		Disposition: "duplicate-found-unpatched",
		Candidates: []DupCandidate{
			{Chunk: "js/copy.js", CoveredBy: []string{"s2#0"}},
			{Chunk: "js/other.111.js"},
			{Chunk: "js/third.js"},
		},
	}}
	chunks := map[string]string{"9": "js/other.111.js"}
	// Entry uses the name: spelling while the chunk map knows the
	// chunk: id — alternate spellings must match.
	allow := []DupAllowEntry{{
		SpecID: "s1", Path: "chunk:4311", FindSHA256: FindSHA256(find),
		CandidateChunk: "name:other", Reason: "documented candidate",
	}}
	bad := DupscanUnallowed(results, allow, chunks)
	if len(bad) != 1 || bad[0].CandidateLeaf != "js/third.js" {
		t.Fatalf("unallowed = %+v, want only js/third.js", bad)
	}
	if bad[0].CandidateAddress != "name:third" {
		t.Fatalf("candidate address = %q, want name:third", bad[0].CandidateAddress)
	}
	// Editing the find breaks the hash binding: the previously
	// allowed candidate becomes unallowed too.
	results[0].Find = `x("distinctive literal one edited")`
	bad = DupscanUnallowed(results, allow, chunks)
	if len(bad) != 2 {
		t.Fatalf("edited find: unallowed = %+v, want 2", bad)
	}
}

func TestLoadDupAllowlistValidation(t *testing.T) {
	dir := t.TempDir()
	if _, present, err := LoadDupAllowlist(dir); err != nil || present {
		t.Fatalf("missing file: present=%v err=%v", present, err)
	}
	sha := FindSHA256("findtext")
	writeAuxFile(t, dir, "dupscan-allowlist.json", `{"entries":[{"specId":"s1","path":"chunk:4311","findSha256":"`+sha+`","candidateChunk":"chunk:1370","reason":"ok"}]}`)
	entries, present, err := LoadDupAllowlist(dir)
	if err != nil || !present || len(entries) != 1 {
		t.Fatalf("valid file: entries=%v present=%v err=%v", entries, present, err)
	}
	writeAuxFile(t, dir, "dupscan-allowlist.json", `{"entries":[{"specId":"s1","path":"chunk:4311","findSha256":"`+sha+`","candidateChunk":"chunk:1370"}]}`)
	if _, _, err := LoadDupAllowlist(dir); err == nil {
		t.Fatal("missing reason accepted")
	}
	writeAuxFile(t, dir, "dupscan-allowlist.json", `{"entries":[{"specId":"s1","path":"chunk:4311","findSha256":"`+sha+`","candidateChunk":"chunk:1370","reason":"ok"},{"specId":"s1","path":"chunk:4311","findSha256":"`+sha+`","candidateChunk":"chunk:1370","reason":"dup"}]}`)
	if _, _, err := LoadDupAllowlist(dir); err == nil {
		t.Fatal("duplicate entry accepted")
	}
	// The aux file must not be treated as a patch spec.
	if !IsAuxSpecFile("dupscan-allowlist.json") {
		t.Fatal("dupscan-allowlist.json must be aux")
	}
}
