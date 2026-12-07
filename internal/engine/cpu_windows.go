//go:build windows

package engine

import "time"

// cpuTime is not measured on Windows.
func cpuTime() time.Duration { return -1 }
