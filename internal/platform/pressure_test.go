package platform

import (
	"context"
	"math"
	"runtime"
	"testing"
)

func TestParsePSIMemory(t *testing.T) {
	sample := "some avg10=0.08 avg60=0.02 avg300=0.00 total=12345\nfull avg10=0.08 avg60=0.02 avg300=0.00 total=12345\n"
	p := parsePSIMemory(sample)
	if !p.Known || p.Kind != MemoryPressurePSI || p.Level != PressureNormal {
		t.Fatalf("unexpected PSI result: %+v", p)
	}
	if p.Percent != 0.08 || p.SomeAvg10 != 0.08 || p.SomeAvg60 != 0.02 || p.SomeAvg300 != 0.00 || p.FullAvg10 != 0.08 {
		t.Fatalf("unexpected PSI values: %+v", p)
	}

	warn := parsePSIMemory("some avg10=28.50 avg60=3.00 avg300=1.00 total=10\nfull avg10=1.00 avg60=0.50 avg300=0.10 total=2\n")
	if !warn.Known || warn.Level != PressureWarning || warn.Percent != 28.5 {
		t.Fatalf("expected warning from some avg10: %+v", warn)
	}

	warnFull := parsePSIMemory("some avg10=16.00 avg60=1.00 avg300=0.00 total=10\nfull avg10=15.50 avg60=1.00 avg300=0.00 total=10\n")
	if !warnFull.Known || warnFull.Level != PressureWarning {
		t.Fatalf("expected warning from full avg10: %+v", warnFull)
	}

	normal := parsePSIMemory("some avg10=8.37 avg60=2.00 avg300=1.00 total=10\nfull avg10=8.37 avg60=2.00 avg300=1.00 total=10\n")
	if !normal.Known || normal.Level != PressureNormal || normal.Percent != 8.37 {
		t.Fatalf("expected normal PSI at 8.37%%: %+v", normal)
	}

	crit := parsePSIMemory("some avg10=60.00 avg60=30.00 avg300=10.00 total=99\nfull avg10=32.00 avg60=8.00 avg300=2.00 total=50\n")
	if !crit.Known || crit.Level != PressureCritical || crit.Percent != 60 {
		t.Fatalf("expected critical PSI: %+v", crit)
	}

	someOnly := parsePSIMemory("some avg10=1.25 avg60=0.50 avg300=0.10 total=4\n")
	if !someOnly.Known || someOnly.Percent != 1.25 || !math.IsNaN(someOnly.FullAvg10) {
		t.Fatalf("expected some-only PSI to work: %+v", someOnly)
	}

	for _, invalid := range []string{"", "garbage", "some avg10=-1.00\n", "some avg10=101.00\n", "some avg10=NaN\n"} {
		if got := parsePSIMemory(invalid); got.Known {
			t.Fatalf("invalid PSI %q marked known: %+v", invalid, got)
		}
	}
}

func TestDarwinMemoryPressureInvertedToMax100(t *testing.T) {
	p := darwinMemoryPressure(1, true, 77, true)
	if !p.Known || p.Kind != MemoryPressureVM || p.Level != PressureNormal || p.Percent != 23 {
		t.Fatalf("expected Normal 23%% pressure for headroom 77: %+v", p)
	}
	if p := darwinMemoryPressure(1, true, 100, true); p.Percent != 0 {
		t.Fatalf("expected 0%% pressure for headroom 100: %+v", p)
	}
	if p := darwinMemoryPressure(4, true, 0, true); p.Level != PressureCritical || p.Percent != 100 {
		t.Fatalf("expected Critical 100%% pressure for headroom 0: %+v", p)
	}
	if p := darwinMemoryPressure(2, true, 30, true); p.Level != PressureWarning || p.Percent != 70 {
		t.Fatalf("expected Warning 70%% pressure for headroom 30: %+v", p)
	}
	if p := darwinMemoryPressure(2, true, 0, false); !p.Known || p.Level != PressureWarning || !math.IsNaN(p.Percent) {
		t.Fatalf("expected level-only pressure: %+v", p)
	}
	if p := darwinMemoryPressure(0, false, 60, true); !p.Known || p.Level != "" || p.Percent != 40 {
		t.Fatalf("expected percent-only pressure: %+v", p)
	}
	if p := darwinMemoryPressure(0, false, 101, true); p.Known {
		t.Fatalf("out-of-range headroom accepted: %+v", p)
	}
	if p := darwinMemoryPressure(0, false, 0, false); p.Known {
		t.Fatalf("missing darwin sysctls marked known: %+v", p)
	}
}

func TestCgroupV2MemoryPressure(t *testing.T) {
	root := t.TempDir()
	put(t, root, "proc/self/cgroup", "0::/jobs/child\n")
	put(t, root, "proc/self/mountinfo", "1 0 0:1 / /sys/fs/cgroup rw - cgroup2 cgroup rw\n")
	put(t, root, "sys/fs/cgroup/jobs/child/memory.max", "1073741824")
	put(t, root, "sys/fs/cgroup/jobs/child/memory.current", "536870912")
	put(t, root, "sys/fs/cgroup/jobs/child/memory.pressure", "some avg10=28.20 avg60=4.50 avg300=1.25 total=900\nfull avg10=2.10 avg60=0.80 avg300=0.20 total=100\n")

	r := detectLimits(root, []int{0, 1}, noEnv, 8, 16*GiB)
	if !r.MemoryPressure.Known || r.MemoryPressure.Kind != MemoryPressurePSI || r.MemoryPressure.Level != PressureWarning || r.MemoryPressure.Percent != 28.2 {
		t.Fatalf("unexpected cgroup v2 memory pressure: %+v", r.MemoryPressure)
	}
	if r.Partial {
		t.Fatal("memory.pressure should not mark limits partial")
	}
}

func TestReadMemoryPressureCanceledAndDarwinLive(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if got := ReadMemoryPressure(ctx); got.Known {
		t.Fatalf("canceled context returned pressure: %+v", got)
	}
	if runtime.GOOS == "darwin" {
		got := ReadMemoryPressure(context.Background())
		if !got.Known || got.Kind != MemoryPressureVM {
			t.Fatalf("expected live darwin memory pressure, got %+v", got)
		}
		if !math.IsNaN(got.Percent) && (got.Percent < 0 || got.Percent > 100) {
			t.Fatalf("darwin pressure percent out of range: %+v", got)
		}
	}
}
