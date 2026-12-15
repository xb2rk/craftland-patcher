package wrapper

import "craftland/internal/generation"

import "craftland/internal/compwire"

import "testing"

// Characterization for the pin boundary: without a pinned generation
// every registry lookup must fail closed (no identity evidence), while
// protectedID protects everything. With the reviewed profile pinned,
// the same helpers resolve the stable builtin domain.
func TestUnpinnedRegistryFailsClosed(t *testing.T) {
	var nilCtx *generation.Context
	if cur := generation.ProcessGeneration.Load(); cur != nil {
		if !generation.ProcessGeneration.CompareAndSwap(cur, nil) {
			t.Fatal("could not clear pin")
		}
		defer generation.ProcessGeneration.CompareAndSwap(nil, cur)
	}
	if len(nilCtx.ScalarNames()) != 0 {
		t.Fatal("unpinned scalarNames must be empty")
	}
	if len(nilCtx.Roles()) != 0 {
		t.Fatal("unpinned currentRoles must be empty")
	}
	if nilCtx.ReservedID(5) {
		t.Fatal("unpinned reserved must be false")
	}
	if !nilCtx.ProtectedID(5) || !nilCtx.ProtectedID(100001) {
		t.Fatal("unpinned protectedID must protect everything")
	}
	if nilCtx.StableOperand("rtype", 5) {
		t.Fatal("unpinned stableOperand must be false for stable-range ids")
	}
	if !nilCtx.StableOperand("rtype", 0) {
		t.Fatal("sentinel id 0 stays stable by contract")
	}
	if nilCtx.RoleOf(nil).Space != "" || nilCtx.OperandSpace(nil, 0) != "" {
		t.Fatal("unpinned role lookup must be empty")
	}
	if nilCtx.OwnerMatches(41, "UIWidgetButton") {
		t.Fatal("unpinned ownerMatches must be false")
	}
}

func TestPinnedRegistrySemantics(t *testing.T) {
	pinLegacyProfile(t)
	ctx := generation.ProcessGeneration.Load()
	if ctx.ScalarNames()[5] != "string" {
		t.Fatalf("scalarNames[5] = %q, want string", ctx.ScalarNames()[5])
	}
	if !ctx.ReservedID(5) || ctx.ReservedID(100000) {
		t.Fatal("reserved floor semantics broken")
	}
	if !ctx.ProtectedID(99999) || ctx.ProtectedID(100000) {
		t.Fatal("protectedID seed/floor semantics broken")
	}
	if !ctx.StableOperand("rtype", 5) {
		t.Fatal("builtin scalar 5 must be a stable operand")
	}
	f := msgOf(map[int][]any{compwire.FuncCallerFieldName: {"Invoke GetReplicationData"}})
	if ctx.RoleOf(f).Space != "prop" {
		t.Fatalf("roleOf(GetReplicationData) = %+v, want prop space", ctx.RoleOf(f))
	}
	if !ctx.OwnerMatches(41, "UIWidgetButton") {
		t.Fatal("ownerMatches must accept the builtin alias")
	}
}
