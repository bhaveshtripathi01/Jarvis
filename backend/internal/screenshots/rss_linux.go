//go:build linux

package screenshots

import (
	"os"
	"syscall"
)

func peakRSS(state *os.ProcessState) int64 {
	if state != nil {
		if stat, ok := state.SysUsage().(*syscall.Rusage); ok {
			return stat.Maxrss
		}
	}
	return 0
}
