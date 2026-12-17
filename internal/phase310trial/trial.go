package phase310trial

import (
	"os"
	"path/filepath"
	"strings"
)

// Requested limits the strict emitter lane to explicit Run Game requests for replay projects.
func Requested(cwd string) bool {
	if os.Getenv("FCC_PHASE310_ONLY") != "1" || os.Getenv("FCC_BUILD_KIND") != "preview" {
		return false
	}
	switch strings.ToLower(filepath.Base(cwd)) {
	case "plantsvszombiesfcc", "digapet":
		return true
	}
	return false
}
