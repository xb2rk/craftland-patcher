package main

import "craftland/internal/compwire"

// The fake compiler speaks the same wire protocol as the wrapper; both
// now share the compwire definitions instead of a hand-copied table.
type Msg = compwire.Msg

var (
	encodeMsg = compwire.EncodeMsg
	wrapBlob  = compwire.WrapBlob
)
