//go:build !windows

package wrapper

import (
	"os"
	"time"
)

func profileCompiler(int, time.Time, *childPerf) func(*os.ProcessState) { return nil }
