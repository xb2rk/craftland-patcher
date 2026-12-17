package generation

import (
	"maps"
	"os"
	"path/filepath"
	"testing"

	"craftland/internal/compwire"
)

func TestPropNameIndexDoesNotTreatTupleFieldsAsReplication(t *testing.T) {
	msg := func(fields map[int][]any) *compwire.Msg { return &compwire.Msg{V: fields} }
	tree := msg(map[int][]any{
		typeTreeFieldTypeMap: {
			msg(map[int][]any{1: {uint64(2)}, ugcTypeFieldID: {uint64(100101)}, ugcTypeFieldName: {"Component"}}),
			msg(map[int][]any{1: {uint64(compwire.UgcTypeDeclareTuple)}, ugcTypeFieldID: {uint64(100102)}, ugcTypeFieldName: {"Tuple"}}),
		},
		typeTreeFieldCmpProps: {
			msg(map[int][]any{typePropFieldID: {uint64(100201)}, typePropFieldName: {"Value"}}),
			msg(map[int][]any{typePropFieldID: {uint64(100202)}, typePropFieldName: {"Value"}}),
		},
		typeTreeFieldComponents: {
			msg(map[int][]any{typeCompFieldID: {uint64(100101)}, typeCompFieldProps: {[]uint64{100201}}}),
			msg(map[int][]any{typeCompFieldID: {uint64(100102)}, typeCompFieldProps: {[]uint64{100202}}}),
		},
	})
	dir := t.TempDir()
	asm := msg(map[int][]any{assemblyFieldCustomTypeMap: {tree}})
	if err := os.WriteFile(filepath.Join(dir, "tuple.fccb"), compwire.WrapBlob(compwire.EncodeMsg(asm, "Assembly")), 0600); err != nil {
		t.Fatal(err)
	}
	want := map[uint64]string{100201: "Component.Value"}
	if got := PropNameIndex(dir); !maps.Equal(got, want) {
		t.Fatalf("replication property index: got %v, want %v", got, want)
	}
}
