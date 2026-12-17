package main

import (
	"bytes"
	"fmt"
	"strings"
	"testing"
)

func TestPreviewDiagnosticsPrintEveryIssue(t *testing.T) {
	issues := map[string]bool{
		"Scripts/Zombie.fcg:unresolved-type:PlantSkillFxCue":                                       true,
		"Scripts/Fx.fcg:assignment-value:./Assets/Scripts/Fx.fcg:309:8":                            true,
		"Scripts/Fx.fcg:unbound-call-statement:.SetMaterialProperty:./Assets/Scripts/Fx.fcg:716:6": true,
		"Scripts/Fx.fcg:value-write:./Assets/Scripts/Fx.fcg:697:4:_SlowCue:PlantSkillFxCue=nil":    true,
	}
	for i := 0; i < 34; i++ {
		issues[fmt.Sprintf("Scripts/Zombie.fcg:local-value:./Assets/Scripts/Zombie.fcg:%d:4", i+20)] = true
	}
	var out bytes.Buffer
	report := newPreviewDiagnostics(issues)
	report.write(&out, "boundary")
	framed := strings.Split(strings.TrimSpace(out.String()), "\nboundary")
	if len(framed) != len(issues)+1 || !strings.HasPrefix(framed[0], "[Phase 3.10 unresolved-type] Cannot resolve type: PlantSkillFxCue\n\t./Assets/Scripts/Zombie.fcg") {
		t.Fatalf("incorrect diagnostic count or ordering: %s", report.Error())
	}
	for _, want := range []string{
		"Cannot bind assignment value\n\t./Assets/Scripts/Fx.fcg:309:8",
		"Cannot resolve call: .SetMaterialProperty\n\t./Assets/Scripts/Fx.fcg:716:6",
		"_SlowCue:PlantSkillFxCue=nil\n\t./Assets/Scripts/Fx.fcg:697:4",
	} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing diagnostic %q", want)
		}
	}
}
