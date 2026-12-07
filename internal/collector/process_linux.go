//go:build linux

package collector

import (
	"bytes"
	"context"
	"encoding/binary"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/shirou/gopsutil/v4/host"
	"github.com/shirou/gopsutil/v4/process"
)

var (
	linuxPageSize = uint64(os.Getpagesize())
	linuxClkTck   = readLinuxClkTck()
	bootTimeOnce  sync.Once
	linuxBootSec  uint64
)

func init() {
	// Every process stat query otherwise scans /proc/stat for the same boot
	// timestamp. On many-core hosts this makes a process sweep quadratic in
	// cores × processes and can exhaust the sampling deadline. Configure once
	// at package initialization, before any concurrent process queries.
	process.EnableBootTimeCache(true)
}

func readLinuxClkTck() uint64 {
	const atClkTck = 17
	data, err := os.ReadFile("/proc/self/auxv")
	if err != nil {
		return 100
	}
	word := strconv.IntSize / 8
	for i := 0; i+2*word <= len(data); i += 2 * word {
		var tag, val uint64
		if word == 8 {
			tag = binary.NativeEndian.Uint64(data[i : i+8])
			val = binary.NativeEndian.Uint64(data[i+8 : i+16])
		} else {
			tag = uint64(binary.NativeEndian.Uint32(data[i : i+4]))
			val = uint64(binary.NativeEndian.Uint32(data[i+4 : i+8]))
		}
		if tag == 0 {
			break
		}
		if tag == atClkTck && val > 0 {
			return val
		}
	}
	return 100
}

func cachedBootTimeSec(ctx context.Context) uint64 {
	bootTimeOnce.Do(func() {
		if b, err := os.ReadFile("/proc/stat"); err == nil {
			for _, line := range strings.Split(string(b), "\n") {
				if value, ok := strings.CutPrefix(line, "btime "); ok {
					if sec, err := strconv.ParseUint(strings.TrimSpace(value), 10, 64); err == nil {
						linuxBootSec = sec
						return
					}
				}
			}
		}
		if sec, err := host.BootTimeWithContext(ctx); err == nil {
			linuxBootSec = sec
		}
	})
	return linuxBootSec
}

func readProcess(ctx context.Context, pid int32) (Process, processCounter, bool) {
	if ctx.Err() != nil {
		return Process{}, processCounter{}, false
	}
	pidStr := strconv.Itoa(int(pid))
	statData, err := os.ReadFile(filepath.Join("/proc", pidStr, "stat"))
	if err != nil {
		return Process{}, processCounter{}, false
	}
	return parseLinuxProcStat(ctx, pid, pidStr, statData, time.Now())
}

func parseLinuxProcStat(ctx context.Context, pid int32, pidStr string, statData []byte, now time.Time) (Process, processCounter, bool) {
	nameStart := bytes.IndexByte(statData, '(')
	nameEnd := bytes.LastIndexByte(statData, ')')
	if nameStart < 0 || nameEnd < nameStart || nameEnd+2 > len(statData) {
		return Process{}, processCounter{}, false
	}
	name := string(statData[nameStart+1 : nameEnd])
	rest := strings.Fields(string(statData[nameEnd+2:]))
	if len(rest) < 22 {
		return Process{}, processCounter{}, false
	}
	ppid, err := strconv.ParseInt(rest[1], 10, 32)
	if err != nil {
		return Process{}, processCounter{}, false
	}
	utime, err1 := strconv.ParseUint(rest[11], 10, 64)
	stime, err2 := strconv.ParseUint(rest[12], 10, 64)
	threads, err3 := strconv.ParseInt(rest[17], 10, 32)
	startTicks, err4 := strconv.ParseUint(rest[19], 10, 64)
	vsize, err5 := strconv.ParseUint(rest[20], 10, 64)
	rssPages, err6 := strconv.ParseUint(rest[21], 10, 64)

	if len(name) >= 15 && ctx.Err() == nil {
		if extended := readLongProcName(pidStr, name); extended != "" {
			name = extended
		}
	}
	if name == "" {
		name = "N/A"
	}

	var created int64
	if err4 == nil {
		boot := cachedBootTimeSec(ctx)
		created = int64((startTicks*1000)/linuxClkTck + boot*1000)
	}
	row := Process{
		PID:          pid,
		PPID:         int32(ppid),
		Name:         name,
		Created:      created,
		CPU:          missing(),
		Threads:      int32(threads),
		ThreadsKnown: err3 == nil && threads > 0,
	}
	if err5 == nil && err6 == nil {
		row.MemoryKnown = true
		row.VMS = vsize
		row.RSS = rssPages * linuxPageSize
	}
	var counter processCounter
	if ctx.Err() != nil {
		return Process{}, processCounter{}, false
	}
	if err1 == nil && err2 == nil {
		counter = processCounter{
			total:   float64(utime+stime) / float64(linuxClkTck),
			created: created,
			at:      now,
		}
	}
	return row, counter, true
}

func readLongProcName(pidStr, shortName string) string {
	b, err := os.ReadFile(filepath.Join("/proc", pidStr, "cmdline"))
	if err != nil || len(b) == 0 {
		return ""
	}
	var first string
	if idx := bytes.IndexByte(b, 0); idx >= 0 {
		first = string(b[:idx])
	} else if fields := strings.Fields(string(b)); len(fields) > 0 {
		first = fields[0]
	}
	if first == "" {
		return ""
	}
	base := filepath.Base(first)
	if strings.HasPrefix(base, shortName) {
		return base
	}
	return ""
}
