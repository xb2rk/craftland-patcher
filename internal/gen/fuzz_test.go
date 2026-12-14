package gen

import "testing"

// FuzzParseSchemas asserts the AST extraction never panics on
// arbitrary source text (errors are fine, panics are not).
func FuzzParseSchemas(f *testing.F) {
	f.Add(fakeWire)
	f.Add("")
	f.Add("package x\nvar Schemas = map[string]map[int]FSpec{")
	f.Fuzz(func(t *testing.T, src string) {
		_, _ = ParseSchemas([]byte(src))
	})
}
