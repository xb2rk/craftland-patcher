// Command crafttool is the single binary for all production-line
// tooling (build/verify/publish/asar/loader/...), replacing the
// collection of Python scripts under scripts/ and the per-module
// tools/ directories. It is built incrementally per the rebuild
// master plan: the asar subcommands below are the first ported slice,
// proven byte-for-byte against the Python builder before the Python
// originals are retired.
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

var toolVersion = "dev"

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	if len(args) == 0 {
		usage()
		return 2
	}
	switch args[0] {
	case "version", "--version", "-version":
		fmt.Printf("crafttool %s\n", toolVersion)
		return 0
	case "asar":
		return runAsar(args[1:])
	case "gen":
		return runGen(args[1:])
	case "loader":
		return runLoader(args[1:])
	case "audit":
		return runAudit(args[1:])
	case "status":
		return runStatus(args[1:])
	case "doctor":
		return runDoctor(args[1:])
	case "explain":
		return runExplain(args[1:])
	case "build":
		return runBuild(args[1:])
	case "publish":
		return runPublish(args[1:])
	case "install":
		return runInstall(args[1:])
	case "accept":
		return runAccept(args[1:])
	case "verify":
		return runVerify(args[1:])
	case "fixture":
		return runFixture(args[1:])
	case "spawn":
		return runSpawn(args[1:])
	case "analyze":
		return runAnalyze(args[1:])
	case "help", "-h", "--help":
		usage()
		return 0
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n\n", args[0])
		usage()
		return 2
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, `usage: crafttool <command> [flags]

commands:
  version                 print tool version
  asar validate           validate patch specs (--specs-dir)
  asar list               list specs with deny-list markers
  asar build              build a patched app.asar candidate
  gen schema-doc          regenerate docs/SCHEMA-REFERENCE.md (--check)
  gen builtin-types       regenerate builtin_types.go (--check)
  loader gen-spec         regenerate specs/loader.spec.json from snippets (--check)
  loader sync             sync _patchmods to a destination (--dest required)
  loader build            build loader-only candidate asar
  loader verify           verify loader candidate vs stock (7 checks + report)
  loader anchors          verify loader spec anchors occur once in stock
  audit <project>         read-only release audit (--zip, --baseline)
  status                  live install vs pinned manifest + cache size
  doctor                  environment checks (studio, stock, node, git)
  explain                 tail shadow-v2 decisions (--key12, -n)
  build                   build wrapper + asar candidates + release manifest
  publish                 publish artifacts to the live install (dry-run default)
  install                 build serve + pin check + profiles + publish (--execute)
  accept logs             FE log pattern counts + registration suffix check
  accept packages         snapshot/compare Cache packages+Atlas inventory
  verify                    full verification battery (--skip-asar, --legacy)
  fixture                   bootstrap a clean project fixture (--execute)
  spawn                     headless staged fccompile spawn (A/B measurements)
  analyze parity            shadow v1/v2 parity report (--since, --cache-root)
  analyze build-log         FE log spawn timings + signatures (--json)
  analyze gif-hud           GIF/HUD outcome verification (--since, --project)`)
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
