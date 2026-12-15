package cli

import (
	"strings"
	"testing"
)

func TestCommands(t *testing.T) {
	seen := map[string]bool{}
	for _, cmd := range commands {
		parts := strings.Fields(cmd.name)
		if len(parts) < 1 || len(parts) > 2 || strings.Join(parts, " ") != cmd.name || cmd.description == "" || cmd.run == nil {
			t.Fatalf("invalid command %q", cmd.name)
		}
		if seen[cmd.name] {
			t.Fatalf("duplicate command %q", cmd.name)
		}
		seen[cmd.name] = true
	}
	for name := range seen {
		if parent, _, grouped := strings.Cut(name, " "); grouped && seen[parent] {
			t.Errorf("%q is shadowed by %q", name, parent)
		}
	}
}

func TestRun(t *testing.T) {
	for _, tc := range []struct {
		args string
		want int
	}{
		{"", 2}, {"help", 0}, {"--help", 0}, {"-h", 0}, {"--version", 0}, {"version", 0}, {"-version", 0},
		{"unknown", 2}, {"asar", 2}, {"loader", 1}, {"gen", 1}, {"accept", 1}, {"analyze", 1},
		{"loader unknown", 1}, {"audit", 2}, {"audit --help", 2},
		{"asar validate", 0}, {"gen schema-doc --check", 0}, {"analyze build-log --bad-option", 2},
		{"accept cow-test --bad-option", 2}, {"verify --verify-name ../outside.asar", 1},
	} {
		t.Run(tc.args, func(t *testing.T) {
			if got := Run(strings.Fields(tc.args), "test"); got != tc.want {
				t.Errorf("exit %d, want %d", got, tc.want)
			}
		})
	}
}
