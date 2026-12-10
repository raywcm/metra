//go:build darwin

package platform

import (
	"context"

	"golang.org/x/sys/unix"
)

func ReadMemoryPressure(ctx context.Context) MemoryPressure {
	if ctx.Err() != nil {
		return EmptyMemoryPressure()
	}
	vmLevel, vmErr := unix.SysctlUint32("kern.memorystatus_vm_pressure_level")
	headroom, levelErr := unix.SysctlUint32("kern.memorystatus_level")
	return darwinMemoryPressure(vmLevel, vmErr == nil, headroom, levelErr == nil)
}
