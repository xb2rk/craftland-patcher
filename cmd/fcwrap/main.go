// Thin entry point for the fcwrap2 executable. All logic lives in
// internal/wrapper; this file only forwards the ldflags-stamped
// version/mode (see scripts/build_all.py: -X main.wrapperVersion and
// -X main.defaultWrapperMode) and propagates the exit code.
package main

import (
	"os"

	logic "craftland/internal/wrapper"
)

var wrapperVersion = "v2.0-skeleton"
var defaultWrapperMode string

func main() {
	logic.WrapperVersion = wrapperVersion
	logic.DefaultWrapperMode = defaultWrapperMode
	os.Exit(logic.Run())
}
