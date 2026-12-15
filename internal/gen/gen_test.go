package gen

import (
	"strings"
	"testing"
)

const fakeWire = `package wrapper

type FSpec struct {
	Name string
	Kind FKind
	Sub  string
}

var Schemas = map[string]map[int]FSpec{
	"Beta": {
		2: {"Second", KMsg, "Alpha"}, 1: {"First", KVar, ""},
	},
	"Alpha": {
		1: {"ID", KStr, ""},
	},
}
`

func TestParseSchemasAndRender(t *testing.T) {
	msgs, err := ParseSchemas([]byte(fakeWire))
	if err != nil {
		t.Fatal(err)
	}
	if len(msgs) != 2 {
		t.Fatalf("messages = %v", msgs)
	}
	// Fields sorted by number regardless of literal order.
	if msgs["Beta"][0].Num != 1 || msgs["Beta"][1].Num != 2 {
		t.Fatalf("fields not sorted: %+v", msgs["Beta"])
	}
	doc := RenderSchemaDoc(msgs)
	if !strings.Contains(doc, "## Alpha\n\n| # | Field | Kind | Submessage |\n|---:|---|---|---|\n| 1 | ID | string (len-delim) |  |") {
		t.Fatalf("rendered doc wrong:\n%s", doc)
	}
	if !strings.Contains(doc, "| 2 | Second | embedded message | Alpha |") {
		t.Fatalf("submessage render wrong:\n%s", doc)
	}
	// Messages sorted by name: Alpha before Beta.
	if strings.Index(doc, "## Alpha") > strings.Index(doc, "## Beta") {
		t.Fatal("messages not sorted")
	}
}

func TestParseSchemasMissing(t *testing.T) {
	if _, err := ParseSchemas([]byte("package x\n")); err == nil {
		t.Fatal("missing Schemas must error")
	}
}

func TestExtractComponents(t *testing.T) {
	data := []byte(`{
	  "FileSpaces": [{
	    "Symbol": {"Components": [
	      {"ID": 3, "Name": "int"},
	      {"ID": 100000, "Name": "too-big"},
	      {"ID": -1, "Name": "negative"},
	      {"ID": 5.0, "Name": "float-id"},
	      {"ID": "7", "Name": "string-id"},
	      {"Name": "no-id"}
	    ], "Members": [{"ID": 9, "Name": "member-not-component"}]}
	  }]
	}`)
	entries, err := ExtractComponents(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 {
		t.Fatalf("entries = %+v, want only int + float-id", entries)
	}
	// First wins on conflict, same-name duplicates are not conflicts.
	deduped, conflicts := DedupeBuiltinEntries([]BuiltinEntry{
		{2, "b"}, {1, "a"}, {2, "b"}, {2, "other"}, {1, "a"},
	})
	if conflicts != 1 || len(deduped) != 2 || deduped[0].Name != "a" || deduped[1].Name != "b" {
		t.Fatalf("deduped=%+v conflicts=%d", deduped, conflicts)
	}
}

func TestRenderBuiltinTypes(t *testing.T) {
	out := RenderBuiltinTypes([]BuiltinEntry{{0, "object"}, {3, "weird \"name\" \\"}}, "BuiltinSymbol.json", "0123456789abcdef")
	if !strings.HasPrefix(out, "package generation\n") {
		t.Fatal("must render package generation (the committed file's package; package wrapper was stale)")
	}
	if !strings.Contains(out, "\t3: \"weird \\\"name\\\" \\\\\",") {
		t.Fatalf("escaping wrong:\n%s", out)
	}
	if !strings.HasSuffix(out, "}\n") {
		t.Fatal("must end with closing brace + newline")
	}
}
