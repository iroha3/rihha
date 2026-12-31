package version

import (
	"fmt"
	"runtime"
)

// Build-time metadata populated via -ldflags "-X rihha/internal/version.Version=..."
var (
	Version     = "dev"
	Commit      = "none"
	BuildDate   = "unknown"
	DefaultRepo = "iroha3/rihha"
)

// String returns a formatted version banner.
func String() string {
	return fmt.Sprintf("rihha %s (commit=%s, built=%s, %s/%s)",
		Version, Commit, BuildDate, runtime.GOOS, runtime.GOARCH)
}
