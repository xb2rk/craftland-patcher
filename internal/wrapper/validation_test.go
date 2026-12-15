package wrapper

import (
	"craftland/internal/generation"
	"os"
	"strings"
	"testing"
)

type validationRunner struct {
	fakeRunner
	path string
}

func (r *validationRunner) Direct(_ string, args []string, _ string) int {
	if len(args) >= 2 && args[len(args)-2] == "-o" {
		r.path = args[len(args)-1]
		if _, err := os.Stat(r.path); err != nil {
			return 3
		}
	}
	return 7
}
func TestAgentIsolation(t *testing.T) {
	t.Setenv("FCC_BUILD_KIND", "preview")
	inv := Invocation{Args: strings.Fields("-i Assets -agent test -session 1")}
	r := &validationRunner{}
	if delegateForMode(inv, modeServe, r) != 7 || r.path == "" {
		t.Fatal("validation not isolated")
	}
	if _, err := os.Stat(r.path); !os.IsNotExist(err) {
		t.Fatal("validation output not cleaned")
	}
	for _, s := range []string{"-i Assets", "-i Assets -agent test -g", "-i Assets -agent test -o output", "-i Assets -agent test -c", "-agent test -i Assets -unknown", "-i Assets -agent"} {
		if agentValidation(strings.Fields(s)) {
			t.Fatal(s)
		}
	}
	t.Setenv("FCC_BUILD_KIND", "release")
	r.path = ""
	if delegateForMode(inv, modeServe, r) != 7 || r.path != "" {
		t.Fatal("release modified")
	}
}
func TestInvalidPartialMetadata(t *testing.T) {
	for _, data := range []any{"bad", map[string]any{"41": "bad"}, map[string]any{"41": []any{100001.5}}, map[string]any{"41": []any{float64(100001)}, "165": []any{float64(100001)}}} {
		if err := generation.ValidateBindings(nil, "invalid", nil, map[string]any{"PartialPropItems": data}, nil, nil, true); err == nil || !strings.Contains(err.Error(), "partial property") {
			t.Fatal(err)
		}
	}
}
