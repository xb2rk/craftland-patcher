// Command crafttool builds, verifies and installs Craftland patches.
package main

import (
	"os"

	"craftland/internal/cli"
)

var toolVersion = "dev"

func main() {
	os.Exit(cli.Run(os.Args[1:], toolVersion))
}
