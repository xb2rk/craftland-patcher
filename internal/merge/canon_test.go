package merge

import (
	"strings"
	"testing"

	"craftland/internal/compwire"
	"craftland/internal/generation"
)

// Unit tests for canon.go canonical-form comparators. These functions are
// the cross-generation equality oracle for stub/parallel compares; the
// logic-type fallback pinned here is the exact behaviour the 2026-12-12
// real-project measurement proved blocks parallel-iso: unnamed types
// (>=100000 logic types) render as "#<generation-local number>", which
// necessarily differs between generations (see docs/REA-2026-12-12.md).

func TestResolveTypeID(t *testing.T) {
	maps := generation.GenMaps{TypeByID: map[uint64]string{7: "MyType"}}
	if got := resolveTypeIDTr(maps, 7, nil); got != "MyType" {
		t.Errorf("named type = %q, want MyType", got)
	}
	if got := resolveTypeIDTr(maps, 102052, nil); got != "#102052" {
		t.Errorf("unnamed logic type = %q, want #102052 (generation-local fallback)", got)
	}
	if got := resolveTypeIDTr(generation.GenMaps{}, 42, nil); got != "#42" {
		t.Errorf("empty maps = %q, want #42", got)
	}
}

func TestReplSpaceOfFunc(t *testing.T) {
	pinLegacyProfile(t)
	cases := map[string]string{
		"Entity.GetReplicationData":    "prop",
		"SetReplicationData":           "prop",
		"DispatchEventToEntity":        "event",
		"BroadcastCustomEvent":         "event",
		"SomeOtherCall":                "",
		"":                             "",
		"DispatchEventToEntityAndMore": "",
		"GetReplicationDataForAll":     "",
	}
	for name, want := range cases {
		f := msgOf(map[int][]any{compwire.FuncCallerFieldName: {name}})
		if got := generation.ProcessGeneration.Load().RoleOf(f).Space; got != want {
			t.Errorf("replSpaceOfFunc(%q) = %q, want %q", name, got, want)
		}
	}
	if got := generation.ProcessGeneration.Load().RoleOf(nil).Space; got != "" {
		// compwire.MsgStr(nil) is "", so a nil func must degrade to no space.
		t.Errorf("replSpaceOfFunc(nil) = %q, want empty", got)
	}
}

func TestCanonVarValueEnumContext(t *testing.T) {
	enums := map[string]generation.EnumInfo{"MyEnum": {Name: "MyEnum", Rev: map[uint64]string{7: "Idle", 9: "Run"}}}
	v := msgOf(map[int][]any{compwire.VarValueFieldIntValue: {uint64(7), uint64(9), uint64(12345)}})
	got := canonVarValueStr(generation.ProcessGeneration.Load(), v, generation.GenMaps{}, enums, nil, nil, "MyEnum", "", nil)
	if got != "IntValue=Idle,Run,#12345" {
		t.Errorf("enum canon = %q, want IntValue=Idle,Run,#12345 (unknown falls back to #num)", got)
	}
	// Without enum context the same values render numerically.
	got = canonVarValueStr(generation.ProcessGeneration.Load(), v, generation.GenMaps{}, enums, nil, nil, "", "", nil)
	if got != "IntValue=7,9,12345" {
		t.Errorf("no-ctx canon = %q, want IntValue=7,9,12345", got)
	}
}

func TestCanonVarValueField17Spaces(t *testing.T) {
	props := map[uint64]string{55: "Comp.prop"}
	events := map[uint64]string{66: "MyEvent"}
	v := msgOf(map[int][]any{compwire.VarValueFieldInt64Value: {uint64(55), uint64(77)}})
	if got := canonVarValueStr(generation.ProcessGeneration.Load(), v, generation.GenMaps{}, nil, props, events, "", "prop", nil); got != "Int64Value=Comp.prop,#77" {
		t.Errorf("prop canon = %q, want Int64Value=Comp.prop,#77", got)
	}
	if got := canonVarValueStr(generation.ProcessGeneration.Load(), v, generation.GenMaps{}, nil, props, events, "", "event", nil); got != "Int64Value=#55,#77" {
		t.Errorf("event canon = %q, want Int64Value=#55,#77 (55 unknown in event space)", got)
	}
	if got := canonVarValueStr(generation.ProcessGeneration.Load(), v, generation.GenMaps{}, nil, props, events, "", "", nil); got != "Int64Value=55,77" {
		t.Errorf("no-space canon = %q, want Int64Value=55,77 (literal passthrough)", got)
	}
	ev := msgOf(map[int][]any{compwire.VarValueFieldInt64Value: {uint64(66)}})
	if got := canonVarValueStr(generation.ProcessGeneration.Load(), ev, generation.GenMaps{}, nil, props, events, "", "event", nil); got != "Int64Value=MyEvent" {
		t.Errorf("event canon = %q, want Int64Value=MyEvent", got)
	}
	if canonVarValueStr(generation.ProcessGeneration.Load(), nil, generation.GenMaps{}, nil, nil, nil, "", "", nil) != "nil" {
		t.Error("nil VarValue canon must be \"nil\"")
	}
}

func canonTestFunc(id, name string, typ, ret uint64) *compwire.Msg {
	return msgOf(map[int][]any{
		compwire.FuncCallerFieldID: {id}, compwire.FuncCallerFieldName: {name},
		compwire.FuncCallerFieldType: {typ}, compwire.FuncCallerFieldReturnType: {ret},
	})
}

// TestCanonGraphStrCrossGenerationEquality is the oracle's core promise:
// the same graph compiled in two generations (different numeric type IDs,
// same type names) renders identically; a renamed member breaks equality.
func TestCanonGraphStrCrossGenerationEquality(t *testing.T) {
	mapsA := generation.GenMaps{TypeByID: map[uint64]string{100: "IntT", 200: "StrT"}}
	mapsB := generation.GenMaps{TypeByID: map[uint64]string{555: "IntT", 666: "StrT"}}
	mk := func(varType, fnType, fnRet uint64, fnName string) *compwire.Msg {
		return msgOf(map[int][]any{
			compwire.GraphFieldID: {"g"}, compwire.GraphFieldName: {"G"},
			compwire.GraphFieldVariables: {varDef("v1", "x", varType, 3)},
			compwire.GraphFieldFunctions: {canonTestFunc("f1", fnName, fnType, fnRet)},
		})
	}
	a := mk(100, 200, 100, "Foo")
	b := mk(555, 666, 555, "Foo")
	ca, cb := CanonGraphStr(generation.ProcessGeneration.Load(), a, mapsA, nil, nil), CanonGraphStr(generation.ProcessGeneration.Load(), b, mapsB, nil, nil)
	if ca != cb {
		t.Errorf("cross-generation canon differs:\nA: %s\nB: %s", ca, cb)
	}
	c := mk(555, 666, 555, "Bar")
	if CanonGraphStr(generation.ProcessGeneration.Load(), c, mapsB, nil, nil) == cb {
		t.Error("renamed member must break canon equality")
	}
	// Unnamed logic types stay generation-local (pinned behaviour the
	// parallel oracle trips on): same graph, different logic numbers.
	d1 := mk(102052, 200, 100, "Foo")
	d2 := mk(101112, 666, 555, "Foo")
	if CanonGraphStr(generation.ProcessGeneration.Load(), d1, mapsA, nil, nil) == CanonGraphStr(generation.ProcessGeneration.Load(), d2, mapsB, nil, nil) {
		t.Error("unnamed logic-type IDs must NOT silently compare equal across generations")
	}
	if !strings.Contains(CanonGraphStr(generation.ProcessGeneration.Load(), d1, mapsA, nil, nil), "#102052") {
		t.Error("logic type must render as #<num> fallback")
	}
	// With the pair correspondence supplied (iso -> prev), the same
	// unnamed graph renders equal in prev space — the parallel-iso
	// oracle's cross-generation comparison (CanonGraphStrTr).
	tr := map[uint64]uint64{102052: 101112}
	if got := CanonGraphStrTr(generation.ProcessGeneration.Load(), d1, mapsA, nil, nil, tr); got != CanonGraphStr(generation.ProcessGeneration.Load(), d2, mapsB, nil, nil) {
		t.Errorf("translated unnamed canon must equal prev-space canon:\ntranslated: %s\nplain B:    %s", got, CanonGraphStr(generation.ProcessGeneration.Load(), d2, mapsB, nil, nil))
	}
	// A wrong correspondence must still break equality.
	if got := CanonGraphStrTr(generation.ProcessGeneration.Load(), d1, mapsA, nil, nil, map[uint64]uint64{102052: 999999}); got == CanonGraphStr(generation.ProcessGeneration.Load(), d2, mapsB, nil, nil) {
		t.Error("wrong type translation must not compare equal")
	}
}

// TestCanonGraphStrOrderIndependent: rule/member listing order in the
// decoded graph must not affect the canonical form.
func TestCanonGraphStrOrderIndependent(t *testing.T) {
	mkRule := func(eventType uint64, fnName string) *compwire.Msg {
		caller := canonTestFunc("c1", fnName, 1, 1)
		return msgOf(map[int][]any{
			compwire.RuleFieldEventType:  {eventType},
			compwire.RuleFieldCallerData: {caller},
		})
	}
	maps := generation.GenMaps{TypeByID: map[uint64]string{1: "T"}}
	evNames := map[uint64]string{10: "EvA", 20: "EvB"}
	g1 := msgOf(map[int][]any{
		compwire.GraphFieldName:      {"G"},
		compwire.GraphFieldRules:     {mkRule(10, "A"), mkRule(20, "B")},
		compwire.GraphFieldVariables: {varDef("v1", "x", 1), varDef("v2", "y", 1)},
	})
	g2 := msgOf(map[int][]any{
		compwire.GraphFieldName:      {"G"},
		compwire.GraphFieldRules:     {mkRule(20, "B"), mkRule(10, "A")},
		compwire.GraphFieldVariables: {varDef("v2", "y", 1), varDef("v1", "x", 1)},
	})
	if CanonGraphStr(generation.ProcessGeneration.Load(), g1, maps, nil, evNames) != CanonGraphStr(generation.ProcessGeneration.Load(), g2, maps, nil, evNames) {
		t.Error("member/rule order must not affect canon form")
	}
}
