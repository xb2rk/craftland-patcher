package wrapper

// Shared single-tree traversal for the observation walkers.
//
// walkFuncTree/walkVVTree implement the one recursion shape shared by
// scanGraphIDs (mergeiso_scan.go, also driving replication and event
// validation through its visit hook) and validateGraphSignatures
// (generation_validate.go): pre-order over FuncCallers — a caller is
// reported before its params and subcallers — with VarValue children
// visited list-entries first, then FuncValue entries, then map keys
// and values. The callback may stop the walk by returning an error;
// a nil callback means pure descent.
//
// The declared flag is true only for roots taken from
// graphFieldFunctions: declared functions skip the call-site Type
// check in signature validation (anonymous func-point types have no
// name to resolve). Every nested caller (params, FuncValue entries,
// subcallers) is visited with declared=false.
//
// Deliberately not unified here: canon.go (bottom-up string rendering
// with enum/replication context), graphpair_transform.go (rebuilds a
// remapped copy of the tree), graphpair.go pairWalker (paired
// iso/prev descent with canonical list matching), and refindex.go
// (schema-driven walks over arbitrary Msg trees). Their recursion
// contracts differ structurally, not only in the per-node action, so
// forcing them through this visitor would be cosmetic.

// walkFuncTree visits f (unless fn is nil), then walks every param
// value and subcaller in order. The first callback error stops the
// walk and is returned.
func walkFuncTree(f *Msg, declared bool, fn func(f *Msg, declared bool) error) error {
	if f == nil {
		return nil
	}
	if fn != nil {
		if err := fn(f, declared); err != nil {
			return err
		}
	}
	for _, p := range msgList(f, funcCallerFieldParams) {
		if err := walkVVTree(p, fn); err != nil {
			return err
		}
	}
	for _, s := range msgList(f, funcCallerFieldSubCallerData) {
		if err := walkFuncTree(s, false, fn); err != nil {
			return err
		}
	}
	return nil
}

// walkVVTree walks a VarValue subtree: list entries, then every
// FuncValue entry, then map keys and values.
func walkVVTree(v *Msg, fn func(f *Msg, declared bool) error) error {
	if v == nil {
		return nil
	}
	for _, x := range msgList(v, varValueFieldListValue) {
		if err := walkVVTree(x, fn); err != nil {
			return err
		}
	}
	for _, x := range msgList(v, varValueFieldFuncValue) {
		if err := walkFuncTree(x, false, fn); err != nil {
			return err
		}
	}
	if mv := msgFirst(v, varValueFieldMapValue); mv != nil {
		for _, x := range msgList(mv, mapValueFieldKeys) {
			if err := walkVVTree(x, fn); err != nil {
				return err
			}
		}
		for _, x := range msgList(mv, mapValueFieldValues) {
			if err := walkVVTree(x, fn); err != nil {
				return err
			}
		}
	}
	return nil
}
