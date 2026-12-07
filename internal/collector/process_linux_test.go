//go:build linux

package collector

import (
	"context"
	"math"
	"testing"
	"time"
)

func TestParseLinuxProcStat(t *testing.T) {
	bootTimeOnce.Do(func() { linuxBootSec = 1700000000 })
	statLine := []byte("1234 (Web Content (1)) S 42 1234 1234 0 -1 4194304 10 0 0 0 250 50 0 0 20 0 7 0 1000 1048576 256 18446744073709551615 0\n")
	now := time.Now()
	row, counter, ok := parseLinuxProcStat(context.Background(), 1234, "1234", statLine, now)
	if !ok {
		t.Fatal("failed to parse stat line")
	}
	if row.PID != 1234 || row.PPID != 42 || row.Name != "Web Content (1)" {
		t.Fatalf("unexpected identity fields: %+v", row)
	}
	if !row.ThreadsKnown || row.Threads != 7 {
		t.Fatalf("unexpected threads: %+v", row)
	}
	if !row.MemoryKnown || row.VMS != 1048576 || row.RSS != 256*linuxPageSize {
		t.Fatalf("unexpected memory fields: %+v", row)
	}
	wantTotal := float64(300) / float64(linuxClkTck)
	if math.Abs(counter.total-wantTotal) > 1e-9 || counter.created != row.Created || !counter.at.Equal(now) {
		t.Fatalf("unexpected counter: %+v wantTotal=%v", counter, wantTotal)
	}
}
