package wrapper

import (
	"craftland/internal/compwire"
	"craftland/internal/generation"
	"craftland/internal/pathutil"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEventRoleProbe(t *testing.T) {
	cwd := os.Getenv("FC_TEST_PROJECT")
	if cwd == "" {
		t.Skip("set FC_TEST_PROJECT")
	}
	const rel = "Assets/Scripts/Core/PlayerSessionPhases.fcg"
	dir := compileEditedCopy(t, cwd, func(root string) {
		path := filepath.Join(root, rel)
		s := string(pathutil.ReadFileBytes(path))
		const call = "DispatchEventToEntity(Notify_PlayerDataReady, player, PlatformType.Client, List<object>{player})"
		if !strings.Contains(s, call) {
			t.Fatal("missing fixture")
		}
		probe := call + `
    DispatchEvent(Notify_PlayerDataReady, player, List<object>{player})
    DispatchEventWithPlatform(Notify_PlayerDataReady, player, PlatformType.Client, List<object>{player})
    DispatchCustomEvent(Notify_PlayerDataReady, player, PlatformType.Client, List<object>{player})
    DispatchEventWithPlatform_Deprecated(Notify_PlayerDataReady, player, true, List<object>{player})`
		if err := os.WriteFile(path, []byte(strings.Replace(s, call, probe, 1)), 0644); err != nil {
			t.Fatal(err)
		}
	})
	out := filepath.Join(dir, "compiled")
	g := compwire.DecodeMsg(compwire.UnwrapBlob(pathutil.ReadFileBytes(generation.FindBlobKind(out, rel, false))), "Graph")
	events := generation.EventIndexByID(out)
	ctx, err := generation.NewGeneration(os.Getenv("FC_TEST_COMPILER"), filepath.Join(dir, "Temp/UGCLanguage/editorGen"))
	if err != nil {
		t.Fatal(err)
	}
	expected := map[string]bool{}
	for name, role := range ctx.Registry.Roles {
		if role.Space == "event" && strings.HasPrefix(name, "Dispatch") {
			expected["Invoke "+name] = true
		}
	}
	if len(expected) == 0 {
		t.Fatal("no event dispatch roles")
	}
	generation.ScanGraphIDs(generation.ProcessGeneration.Load(), g, nil, nil, nil, func(f *compwire.Msg) {
		name := compwire.MsgStr(f, compwire.FuncCallerFieldName)
		if expected[name] {
			id, _ := compwire.MsgVar(f, compwire.FuncCallerFieldType)
			args := compwire.MsgList(f, compwire.FuncCallerFieldParams)
			for i, arg := range args {
				if n, ok := compwire.MsgVar(arg, compwire.VarValueFieldInt64Value); ok && events[n] == "Notify_PlayerDataReady" {
					a := ctx.Registry.APIs[generation.APIKey(id, strings.TrimPrefix(name, "Invoke "))]
					if a.Name == "" || ctx.Registry.Roles[a.Name].Position != i {
						t.Fatal("unexpected role", name, id, i)
					}
					delete(expected, name)
					t.Log(name, id, len(args), i, n, events[n])
				}
			}
		}
	})
	if len(expected) > 0 {
		t.Fatal("unobserved event dispatch roles", expected)
	}
}
