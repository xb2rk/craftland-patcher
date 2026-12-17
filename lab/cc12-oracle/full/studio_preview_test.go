package main

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"craftland/internal/generation"
)

func TestStudioPreviewInvocation(t *testing.T) {
	args := []string{"-i", "Assets", "-o", "Temp/UGCLanguage/compiled", "-e", "Temp/UGCLanguage/editorGen",
		"-s", "Temp/UGCLanguage/editorGen/EditorGenSymbol.json", "-g", "-bnd", "-----------boundary-----------", "-d"}
	if got, ok := parsePreviewInvocation(args); !ok || !got.debug {
		t.Fatalf("expected the Studio Preview invocation, got %+v", got)
	}
	for name, input := range map[string][]string{
		"Publish":      append(slices.Clone(args), "-c"),
		"beta":         append(slices.Clone(args), "-beta"),
		"duplicate":    append(slices.Clone(args), "-i", "Assets"),
		"packages":     slices.Replace(args, 1, 2, "Assets;Temp/UGCLanguage/packages/foo"),
		"other symbol": slices.Replace(args, 7, 8, "Temp/UGCLanguage/editorGen/unknown.json"),
		"other output": slices.Replace(args, 3, 4, "Other/compiled"),
	} {
		t.Run(name, func(t *testing.T) {
			if _, ok := parsePreviewInvocation(input); ok {
				t.Fatalf("unsupported invocation accepted: %v", input)
			}
		})
	}
}

func TestStudioPreviewRestrictsNamedProjects(t *testing.T) {
	m := previewManifest{Projects: map[string]string{"plantsvszombiesfcc": "source-a", "digapet": "source-b"}, Sources: []string{"legacy"}}
	if !m.allows("PlantsVsZombiesFCC", "source-a") || !m.allows("DigAPet", "source-b") {
		t.Fatal("reviewed projects should be accepted")
	}
	for project, pin := range map[string]string{"Bee-Swarm": "source-a", "DigAPet": "source-a", "PVZ-clone": "legacy"} {
		if m.allows(project, pin) {
			t.Errorf("accepted an unreviewed project or source: %s", project)
		}
	}
}

func TestStudioPreviewPublication(t *testing.T) {
	collection := generation.StringCollectionName
	for _, tc := range []struct {
		name      string
		existing  map[string]string
		candidate map[string]string
		wantError bool
	}{
		{"empty", nil, map[string]string{"graph": "new"}, false},
		{"carry", map[string]string{collection: "editor bytes"}, map[string]string{"graph": "new"}, false},
		{"late foreign output", map[string]string{"old-graph": "existing"}, map[string]string{"graph": "new"}, true},
		{"candidate conflict", map[string]string{collection: "editor bytes"}, map[string]string{collection: "emitter bytes"}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			output := filepath.Join(root, "compiled")
			candidate := filepath.Join(root, "staging", "compiled")
			for dir, files := range map[string]map[string]string{output: tc.existing, candidate: tc.candidate} {
				if err := os.MkdirAll(dir, 0755); err != nil {
					t.Fatal(err)
				}
				for name, contents := range files {
					if err := os.WriteFile(filepath.Join(dir, name), []byte(contents), 0600); err != nil {
						t.Fatal(err)
					}
				}
			}
			if err := installStudioPreviewBundle(output, candidate); (err != nil) != tc.wantError {
				t.Fatalf("install error = %v, want failure = %v", err, tc.wantError)
			}
			want := map[string]string{}
			for name, contents := range tc.existing {
				want[name] = contents
			}
			if !tc.wantError {
				for name, contents := range tc.candidate {
					want[name] = contents
				}
			}
			entries, err := os.ReadDir(output)
			if err != nil || len(entries) != len(want) {
				t.Fatalf("compiled entries = %v, error = %v, want %v", entries, err, want)
			}
			for name, value := range want {
				data, err := os.ReadFile(filepath.Join(output, name))
				if err != nil || string(data) != value {
					t.Errorf("compiled %s = %q, error = %v, want %q", name, data, err, value)
				}
			}
		})
	}
}
