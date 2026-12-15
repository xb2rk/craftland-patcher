package wrapper

import (
	"os/exec"
	"path/filepath"
	"testing"
)

// stageTestCompilers builds both binaries beside each other in a private
// directory. Tests never read stale executables from the checkout or race
// another go test process writing the same fake compiler.
func stageTestCompilers(t *testing.T) (stage, wrapperExe string) {
	t.Helper()
	stage = t.TempDir()
	wrapperExe = filepath.Join(stage, "fccompile-wrapper.exe")
	build := func(pkg, target string) {
		t.Helper()
		cmd := exec.Command("go", "build", "-o", target, pkg)
		cmd.Dir = filepath.Join("..", "..")
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("build %s: %v\n%s", pkg, err, output)
		}
	}
	build("./cmd/fakefc", filepath.Join(stage, realExePrimaryName))
	build("./cmd/fcwrap", wrapperExe)
	return stage, wrapperExe
}
