package generation

import (
	"strings"
	"testing"

	"craftland/internal/compwire"
)

func TestReplicationUsesPairedEditorProperty(t *testing.T) {
	sym := []byte(`{"FileSpaces":[{"Path":"EditorGenLib.fcc","Symbol":{"Components":[{"ID":101000,"Name":"Widget","Props":[{"ID":101001,"Name":"Selection"}]}]}}]}`)
	editor := ParsePartialFields(sym)
	if editor[101001] != (PartialField{Owner: 101000, Component: "Widget", Name: "Selection"}) {
		t.Fatalf("unexpected EditorGen index: %v", editor)
	}
	graph := &compwire.Msg{}
	row := func(owner string) map[string]any {
		return map[string]any{"PartialPropItems": map[string]any{owner: []any{float64(101001)}}}
	}
	for _, tt := range []struct {
		name, owner, assemblyProp, assemblyType, want string
	}{
		{name: "editor-only", owner: "101000"},
		{name: "same-assembly-declaration", owner: "101000", assemblyProp: "Widget.Selection", assemblyType: "Widget"},
		{name: "different-owner", owner: "101004", want: "does not bind"},
		{name: "conflicting-property", owner: "101000", assemblyProp: "Widget.Other", want: "does not bind"},
		{name: "conflicting-type", owner: "101000", assemblyType: "Other", want: "does not bind"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			err := validateBindings(nil, "Test.fcg", graph, row(tt.owner), map[uint64]string{101001: tt.assemblyProp}, map[uint64]string{101000: tt.assemblyType}, editor, false)
			if tt.want == "" && err != nil || tt.want != "" && (err == nil || !strings.Contains(err.Error(), tt.want)) {
				t.Fatalf("error = %v, want %q", err, tt.want)
			}
		})
	}
}
