//go:build darwin

package collector

import (
	"context"
	"time"

	"github.com/shirou/gopsutil/v4/process"
)

func readProcess(ctx context.Context, pid int32) (Process, processCounter, bool) {
	p, err := process.NewProcessWithContext(ctx, pid)
	if err != nil {
		return Process{}, processCounter{}, false
	}
	name, err := p.NameWithContext(ctx)
	if err != nil {
		name = "N/A"
	}
	created, _ := p.CreateTimeWithContext(ctx)
	ppid, _ := p.PpidWithContext(ctx)
	mi, memErr := p.MemoryInfoWithContext(ctx)
	threads, threadsErr := p.NumThreadsWithContext(ctx)
	row := Process{PID: pid, PPID: ppid, Name: name, Created: created, CPU: missing(), Threads: threads, ThreadsKnown: threadsErr == nil && threads > 0}
	if mi != nil && memErr == nil && row.ThreadsKnown {
		row.MemoryKnown = true
		row.RSS = mi.RSS
		row.VMS = mi.VMS
	}
	var counter processCounter
	times, err := p.TimesWithContext(ctx)
	if ctx.Err() != nil {
		return Process{}, processCounter{}, false
	}
	if err == nil && row.ThreadsKnown {
		counter = processCounter{total: times.User + times.System, created: created, at: time.Now()}
	}
	return row, counter, true
}
