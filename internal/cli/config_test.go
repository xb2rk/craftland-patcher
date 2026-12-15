package cli

import (
	"os"
	"path/filepath"
	"testing"

	"craftland/internal/runtimecfg"
)

func TestConfigCLI(t *testing.T) {
	dir := t.TempDir()
	for _, key := range []string{"APPDATA", "XDG_CONFIG_HOME", "HOME"} {
		t.Setenv(key, dir)
	}
	path, err := runtimecfg.Path()
	if err != nil || !filepath.IsLocal(mustRel(t, dir, path)) {
		t.Fatal("test config outside tmp", path, err)
	}
	if Run([]string{"config", "set", "workers", "5"}, "test") == 0 {
		t.Fatal("invalid worker count")
	}
	on := true
	if err := updateConfig(runtimecfg.Options{Parallel: &on}, false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("dry run wrote configuration")
	}
	for _, args := range [][]string{{"config", "set", "cpu-policy", "auto"}, {"config", "set", "gc-trace", "true"}, {"config", "set", "workers", "2"}, {"config", "set", "parallel", "true"}, {"config", "show"}} {
		if Run(args, "test") != 0 {
			t.Fatal(args)
		}
	}
	cfg, err := runtimecfg.Load(path)
	if Run([]string{"config", "set", "cpu-policy", "bogus"}, "test") == 0 || cfg.CPU() != "auto" || !cfg.TraceGC() {
		t.Fatal("invalid or lost CPU/GC settings")
	}
	if err != nil || cfg.Workers == nil || *cfg.Workers != 2 || cfg.Parallel == nil || !*cfg.Parallel {
		t.Fatal(err, cfg)
	}
}

func mustRel(t *testing.T, root, path string) string {
	t.Helper()
	rel, err := filepath.Rel(root, path)
	if err != nil {
		t.Fatal(err)
	}
	return rel
}
