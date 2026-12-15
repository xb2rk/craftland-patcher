package wrapper

import "testing"

// Characterization for the pin boundary: without a pinned generation
// every registry lookup must fail closed (no identity evidence), while
// protectedID protects everything. With the reviewed profile pinned,
// the same helpers resolve the stable builtin domain.
func TestUnpinnedRegistryFailsClosed(t *testing.T) {
	var nilCtx *generationContext
	if cur := processGeneration.Load(); cur != nil {
		if !processGeneration.CompareAndSwap(cur, nil) {
			t.Fatal("could not clear pin")
		}
		defer processGeneration.CompareAndSwap(nil, cur)
	}
	if len(nilCtx.scalarNames()) != 0 {
		t.Fatal("unpinned scalarNames must be empty")
	}
	if len(nilCtx.roles()) != 0 {
		t.Fatal("unpinned currentRoles must be empty")
	}
	if nilCtx.reservedID(5) {
		t.Fatal("unpinned reserved must be false")
	}
	if !nilCtx.protectedID(5) || !nilCtx.protectedID(100001) {
		t.Fatal("unpinned protectedID must protect everything")
	}
	if nilCtx.stableOperand("rtype", 5) {
		t.Fatal("unpinned stableOperand must be false for stable-range ids")
	}
	if !nilCtx.stableOperand("rtype", 0) {
		t.Fatal("sentinel id 0 stays stable by contract")
	}
	if nilCtx.roleOf(nil).Space != "" || nilCtx.operandSpace(nil, 0) != "" {
		t.Fatal("unpinned role lookup must be empty")
	}
	if nilCtx.ownerMatches(41, "UIWidgetButton") {
		t.Fatal("unpinned ownerMatches must be false")
	}
}

func TestPinnedRegistrySemantics(t *testing.T) {
	pinLegacyProfile(t)
	ctx := processGeneration.Load()
	if ctx.scalarNames()[5] != "string" {
		t.Fatalf("scalarNames[5] = %q, want string", ctx.scalarNames()[5])
	}
	if !ctx.reservedID(5) || ctx.reservedID(100000) {
		t.Fatal("reserved floor semantics broken")
	}
	if !ctx.protectedID(99999) || ctx.protectedID(100000) {
		t.Fatal("protectedID seed/floor semantics broken")
	}
	if !ctx.stableOperand("rtype", 5) {
		t.Fatal("builtin scalar 5 must be a stable operand")
	}
	f := msgOf(map[int][]any{funcCallerFieldName: {"Invoke GetReplicationData"}})
	if ctx.roleOf(f).Space != "prop" {
		t.Fatalf("roleOf(GetReplicationData) = %+v, want prop space", ctx.roleOf(f))
	}
	if !ctx.ownerMatches(41, "UIWidgetButton") {
		t.Fatal("ownerMatches must accept the builtin alias")
	}
}
