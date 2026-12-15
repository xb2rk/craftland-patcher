package wrapper

// Test helpers originally defined in graphpair_test.go, which moved
// to internal/merge with the pair-walk tests. Staying wrapper tests
// (generation signatures, graphwalk, replay, wire, registry pin)
// still build Msg fixtures through them.

func msgOf(fields map[int][]any) *Msg { return &Msg{V: fields} }

func varDef(id, name string, typeID uint64, intVals ...uint64) *Msg {
	vv := msgOf(map[int][]any{varValueFieldIntValue: {}})
	for _, x := range intVals {
		vv.V[varValueFieldIntValue] = append(vv.V[varValueFieldIntValue], x)
	}
	return msgOf(map[int][]any{
		varDefFieldID:     {id},
		varDefFieldName:   {name},
		varDefFieldTypeID: {typeID},
		varDefFieldValue:  {vv},
	})
}
