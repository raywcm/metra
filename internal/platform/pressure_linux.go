//go:build linux

package platform

import "context"

func ReadMemoryPressure(ctx context.Context) MemoryPressure {
	if ctx.Err() != nil {
		return EmptyMemoryPressure()
	}
	return readPSIMemoryFile("/proc/pressure/memory")
}
