//go:build !windows

package wrapper

import (
	"os"
	"time"
)

func profileCompiler(int, time.Time) func(*os.ProcessState) { return nil }
