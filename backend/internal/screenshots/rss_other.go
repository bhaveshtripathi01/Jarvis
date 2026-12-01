//go:build !linux

package screenshots

import "os"

func peakRSS(_ *os.ProcessState) int64 { return 0 }
