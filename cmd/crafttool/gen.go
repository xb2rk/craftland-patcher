package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"craftland/internal/gen"
)

func runGen(args []string) int {
	if len(args) == 0 {
		return fail("usage: crafttool gen <schema-doc|builtin-types> [--check]")
	}
	switch args[0] {
	case "schema-doc":
		return genSchemaDoc(args[1:])
	case "builtin-types":
		return genBuiltinTypes(args[1:])
	default:
		return fail("unknown gen subcommand %q", args[0])
	}
}

func genSchemaDoc(args []string) int {
	root, err := findRepoRoot()
	if err != nil {
		return fail("%v", err)
	}
	fs := flag.NewFlagSet("gen schema-doc", flag.ContinueOnError)
	wirePath := fs.String("wire", filepath.Join(root, "wrapper", "internal", "wrapper", "wire.go"), "wire.go to parse")
	outPath := fs.String("out", filepath.Join(root, "docs", "SCHEMA-REFERENCE.md"), "output markdown path")
	check := fs.Bool("check", false, "exit 1 if the output is stale")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	raw, err := os.ReadFile(*wirePath)
	if err != nil {
		return fail("%v", err)
	}
	messages, err := gen.ParseSchemas(raw)
	if err != nil {
		return fail("%v", err)
	}
	rendered := gen.RenderSchemaDoc(messages)
	if *check {
		current, _ := os.ReadFile(*outPath)
		if string(current) != rendered {
			return fail("stale: %s does not match wire.go Schemas", *outPath)
		}
		fmt.Printf("ok: %s is up to date (%d messages)\n", filepath.Base(*outPath), len(messages))
		return 0
	}
	if err := os.WriteFile(*outPath, []byte(rendered), 0o644); err != nil {
		return fail("%v", err)
	}
	fmt.Printf("wrote %s (%d messages)\n", *outPath, len(messages))
	return 0
}

func genBuiltinTypes(args []string) int {
	root, err := findRepoRoot()
	if err != nil {
		return fail("%v", err)
	}
	fs := flag.NewFlagSet("gen builtin-types", flag.ContinueOnError)
	sourceFlag := fs.String("source", "", "BuiltinSymbol.json path (default: env/install resolution)")
	outPath := fs.String("out", filepath.Join(root, "wrapper", "internal", "wrapper", "builtin_types.go"), "output Go path")
	check := fs.Bool("check", false, "exit 1 if the output is stale")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	source := *sourceFlag
	if source == "" {
		source = gen.FindBuiltinSource()
	}
	if source == "" {
		return fail("BuiltinSymbol.json not found (set CRAFTLAND_BUILTIN_SYMBOL or pass --source)")
	}
	raw, err := os.ReadFile(source)
	if err != nil {
		return fail("%v", err)
	}
	sha := gen.BuiltinSourceSHA(raw)
	pairs, err := gen.ExtractComponents(raw)
	if err != nil {
		return fail("%v", err)
	}
	entries, conflicts := gen.DedupeBuiltinEntries(pairs)
	if conflicts > 0 {
		fmt.Fprintf(os.Stderr, "warning: %d duplicate-ID name conflicts ignored (first wins)\n", conflicts)
	}
	rendered := gen.RenderBuiltinTypes(entries, filepath.Base(source), sha)
	if *check {
		current, _ := os.ReadFile(*outPath)
		if string(current) != rendered {
			return fail("stale: %s does not match %s", *outPath, source)
		}
		fmt.Printf("ok: %s is up to date (%d builtin types from %s sha256=%s)\n", filepath.Base(*outPath), len(entries), filepath.Base(source), sha)
		return 0
	}
	if err := os.MkdirAll(filepath.Dir(*outPath), 0o755); err != nil {
		return fail("%v", err)
	}
	if err := os.WriteFile(*outPath, []byte(rendered), 0o644); err != nil {
		return fail("%v", err)
	}
	fmt.Printf("wrote %s (%d builtin types, source sha256=%s, conflicts=%d)\n", *outPath, len(entries), sha, conflicts)
	return 0
}
