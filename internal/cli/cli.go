// Package cli implements crafttool argument handling and command orchestration.
package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type command struct {
	name        string
	description string
	run         func([]string) int
}

// The same ordered list drives dispatch and help.
var commands = []command{
	{"config show", "show user settings and environment overrides", configShow},
	{"config set", "set cpu-policy system|auto|performance, gc-trace, parallel or workers", configSet},
	{"clean", "remove generated output (--dry-run, --all)", runClean},
	{"asar validate", "validate patch specs (--specs-dir)", asarValidate},
	{"asar list", "list specs with deny-list markers", asarList},
	{"asar build", "build a patched app.asar candidate", asarBuild},
	{"gen schema-doc", "regenerate docs/SCHEMA-REFERENCE.md (--check)", genSchemaDoc},
	{"gen builtin-types", "regenerate builtin_types.go (--check)", genBuiltinTypes},
	{"loader gen-spec", "regenerate specs/loader.spec.json from snippets (--check)", loaderGenSpec},
	{"loader sync", "sync _patchmods to a destination (--dest required)", loaderSync},
	{"loader build", "build loader-only candidate asar", loaderBuild},
	{"loader verify", "verify loader candidate vs stock (7 checks + report)", loaderVerify},
	{"loader anchors", "verify loader spec anchors occur once in stock", loaderAnchors},
	{"audit", "read-only release audit of <project> (--zip, --baseline)", runAudit},
	{"status", "live install vs pinned manifest + cache size", runStatus},
	{"doctor", "environment checks (studio, stock, node, git)", runDoctor},
	{"explain", "tail shadow-v2 decisions (--key12, -n)", runExplain},
	{"build", "build wrapper + ASAR (--parallel, --workers 1..4)", runBuild},
	{"publish", "publish artifacts to the live install (dry-run default)", runPublish},
	{"install", "install pinned serve build (--execute, --parallel, --workers, --cpu-policy)", runInstall},
	{"accept logs", "FE log pattern counts + registration suffix check", acceptLogs},
	{"accept packages", "snapshot/compare Cache packages+Atlas inventory", acceptPackages},
	{"accept cow-test", "generate the copy-on-write test", acceptCowTest},
	{"verify", "full verification battery (--skip-asar)", runVerify},
	{"fixture", "bootstrap a clean project fixture (--execute)", runFixture},
	{"spawn", "staged compile (--parallel, --workers 1..4)", runSpawn},
	{"analyze parity", "shadow v1/v2 parity report (--since, --cache-root)", analyzeParity},
	{"analyze focus", "correlate renderer and compiler events (--dir, --limit)", analyzeFocus},
	{"analyze build-log", "FE log spawn timings + signatures (--json)", analyzeBuildLog},
	{"analyze gif-hud", "GIF/HUD outcome verification (--since, --project)", analyzeGifHud},
}

// Run returns the process exit code. Only main exits the process.
func Run(args []string, version string) int {
	if len(args) == 0 {
		usage()
		return 2
	}
	switch args[0] {
	case "version", "--version", "-version":
		fmt.Printf("crafttool %s\n", version)
		return 0
	case "help", "-h", "--help":
		usage()
		return 0
	}
	var subs []string
	for _, cmd := range commands {
		name, sub, grouped := strings.Cut(cmd.name, " ")
		if name != args[0] {
			continue
		}
		if !grouped {
			return cmd.run(args[1:])
		}
		if len(args) > 1 && args[1] == sub {
			return cmd.run(args[2:])
		}
		subs = append(subs, sub)
	}
	if len(subs) == 0 {
		fmt.Fprintf(os.Stderr, "unknown command %q\n\n", args[0])
		usage()
		return 2
	}
	if len(args) > 1 {
		return fail("unknown %s subcommand %q", args[0], args[1])
	}
	hint := fmt.Sprintf("usage: crafttool %s <%s> [flags]", args[0], strings.Join(subs, "|"))
	if args[0] == "asar" {
		// Preserve the historical usage exit code.
		fmt.Fprintln(os.Stderr, hint)
		return 2
	}
	return fail("%s", hint)
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: crafttool <command> [flags]\n\ncommands:")
	fmt.Fprintf(os.Stderr, "  %-24s%s\n", "version", "print tool version")
	for _, cmd := range commands {
		fmt.Fprintf(os.Stderr, "  %-24s%s\n", cmd.name, cmd.description)
	}
}

// findRepoRoot walks up from the working directory looking for the
// root go.mod (module craftland), so defaults work from any subdir.
func findRepoRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		gomod := filepath.Join(dir, "go.mod")
		if data, err := os.ReadFile(gomod); err == nil && strings.HasPrefix(string(data), "module craftland") {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("repo root (go.mod, module craftland) not found from %s", dir)
		}
		dir = parent
	}
}

func fail(format string, args ...any) int {
	fmt.Fprintf(os.Stderr, "ERROR: "+format+"\n", args...)
	return 1
}
