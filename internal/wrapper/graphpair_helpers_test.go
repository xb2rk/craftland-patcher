package wrapper

import "craftland/internal/compwire"

// Test helpers originally defined in graphpair_test.go, which moved
// to internal/merge with the pair-walk tests. Staying wrapper tests
// (generation signatures, graphwalk, replay, wire, registry pin)
// still build compwire.Msg fixtures through them.

func msgOf(fields map[int][]any) *compwire.Msg { return &compwire.Msg{V: fields} }

func varDef(id, name string, typeID uint64, intVals ...uint64) *compwire.Msg {
	vv := msgOf(map[int][]any{compwire.VarValueFieldIntValue: {}})
	for _, x := range intVals {
		vv.V[compwire.VarValueFieldIntValue] = append(vv.V[compwire.VarValueFieldIntValue], x)
	}
	return msgOf(map[int][]any{
		compwire.VarDefFieldID:     {id},
		compwire.VarDefFieldName:   {name},
		compwire.VarDefFieldTypeID: {typeID},
		compwire.VarDefFieldValue:  {vv},
	})
}
