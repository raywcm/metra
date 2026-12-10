package tui

import (
	"regexp"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/raywcm/metra/internal/collector"
	"github.com/raywcm/metra/internal/platform"
)

func TestCompactFooterAndProcessSummary(t *testing.T) {
	for _, language := range []string{"en", "zh-CN"} {
		m, _ := model(t)
		m.settings.Language = language
		m.width, m.height = 160, 36
		footer := func() string {
			lines := strings.Split(ansi.Strip(m.View().Content), "\n")
			return lines[len(lines)-1]
		}
		if strings.Contains(footer(), m.tr("LIVE")) {
			t.Fatal("redundant live label", language, footer())
		}
		m.paused = true
		if !strings.Contains(footer(), m.tr("PAUSED")) {
			t.Fatal("paused state must remain visible", language)
		}
		m.paused = false
		if strings.Contains(footer(), m.tr("PAUSED")) {
			t.Fatal("paused state did not clear", language)
		}
		heading := strings.Split(ansi.Strip(m.processView(158, 31)), "\n")[0]
		if strings.Contains(heading, "3/3") || strings.Contains(heading, m.tr("list")) || !strings.Contains(heading, "3 · ") || !strings.Contains(heading, "RSS ↓") {
			t.Fatal("process heading was not simplified", language, heading)
		}
		m.rows = m.rows[:1]
		heading = strings.Split(ansi.Strip(m.processView(158, 31)), "\n")[0]
		if !strings.Contains(heading, "1/3") {
			t.Fatal("filtered process count missing", language, heading)
		}
		m.tree = true
		if !strings.Contains(ansi.Strip(m.processView(158, 31)), m.tr("tree (siblings sorted)")) {
			t.Fatal("tree mode lost its indicator", language)
		}
	}
}

func TestPausedStatusSurvivesCompactWindowAndLongHostname(t *testing.T) {
	for _, language := range []string{"en", "zh-CN"} {
		m, _ := model(t)
		m.settings.Language = language
		m.snapshot.Host = strings.Repeat("long-host-", 10)
		m.Update(key(" "))
		for _, height := range []int{1, 2, 3, 6, 12} {
			m.Update(tea.WindowSizeMsg{Width: 30, Height: height})
			if got := ansi.Strip(m.View().Content); !strings.Contains(got, m.tr("PAUSED")) {
				t.Errorf("%s %d rows: missing pause indicator in %q", language, height, got)
			}
		}
		m.Update(key(" "))
		if strings.Contains(ansi.Strip(m.View().Content), m.tr("PAUSED")) {
			t.Fatal("pause indicator survived resume")
		}
	}
}

func TestSwapUsageColorAndMemorySummary(t *testing.T) {
	background := regexp.MustCompile(`\x1b\[[0-9;]*48;(2|5);[0-9;]*m`)
	foreground := regexp.MustCompile(`\x1b\[[0-9;]*38;(2|5);[0-9;]*m`)
	for _, language := range []string{"en", "zh-CN"} {
		m, _ := model(t)
		m.settings.Language = language
		memory := &m.snapshot.Memory
		memory.UsageKnown, memory.AvailableKnown, memory.CachedKnown, memory.SwapKnown = true, true, true, true
		memory.Cached = 7 << 30
		var previous string
		for _, used := range []uint64{0, 4 << 30, 8 << 30} {
			memory.SwapUsed, memory.SwapTotal = used, 8<<30
			output := m.memoryView(118, 31)
			plain := ansi.Strip(output)
			for _, removed := range []string{m.tr("Used %s", bytes(float64(memory.Used))), m.tr("Available %s", bytes(float64(memory.Available))), m.tr("Cached %s", bytes(float64(memory.Cached)))} {
				if strings.Contains(plain, removed) {
					t.Fatal("duplicate memory detail retained", language, removed)
				}
			}
			expected := m.tr("Swap %s / %s", bytes(float64(used)), "8.0 GiB")
			found := false
			for _, line := range strings.Split(output, "\n") {
				if !strings.Contains(ansi.Strip(line), expected) {
					continue
				}
				if background.MatchString(line) {
					t.Fatal("swap must not have a usage background", language, line)
				}
				color := foreground.FindString(line)
				if color == "" || color == previous {
					t.Fatal("swap text color did not reflect usage", language, used, line)
				}
				previous, found = color, true
			}
			if !found {
				t.Fatal("swap values missing", language, expected)
			}
		}
		memory.SwapUsed, memory.SwapTotal = 0, 0
		output := m.memoryView(118, 31)
		for _, line := range strings.Split(output, "\n") {
			if strings.Contains(ansi.Strip(line), m.tr("Swap %s / %s", "0 B", "0 B")) && background.MatchString(line) {
				t.Fatal("unknown swap capacity received a usage background", language)
			}
		}
		memory.SwapKnown = false
		if strings.Contains(ansi.Strip(m.memoryView(118, 31)), m.tr("Swap %s / %s", "0 B", "0 B")) {
			t.Fatal("unavailable swap shown", language)
		}
	}
}

func TestDiskDetailsOmitFreeSpaceAndServiceTimes(t *testing.T) {
	for _, language := range []string{"en", "zh-CN"} {
		m, _ := model(t)
		m.settings.Language = language
		disk := &m.snapshot.Disks[0]
		disk.Busy, disk.ReadBusy, disk.WriteBusy, disk.CombinedBusy = 3, 1, 2, 3
		disk.Mounts = []collector.Mount{{Path: "/", FSType: "ext4", Used: 781 << 30, Total: 878 << 30, Free: 52 << 30}}
		plain := ansi.Strip(m.diskView(0, 118, 31))
		if !strings.Contains(plain, "ext4") || !strings.Contains(plain, "781.0 GiB / 878.0 GiB") || !strings.Contains(plain, m.tr("Combined read/write utilization")) {
			t.Fatal("useful disk details missing", language, plain)
		}
		for _, removed := range []string{"52.0 GiB", m.tr("Read time %s", "1.0%"), m.tr("Write time %s", "2.0%"), m.tr("Active %s", "3.0%")} {
			if strings.Contains(plain, removed) {
				t.Fatal("redundant disk detail retained", language, removed)
			}
		}
	}
}

func TestProcessHeadingUsesCountFromSameSweep(t *testing.T) {
	m, _ := model(t)
	m.settings.Language = "en"
	s := m.snapshot
	s.ProcessCount = 1 // Two PIDs exited after the last full process sweep.
	m.Update(sampleMsg{snapshot: s})
	heading := func() string {
		return strings.SplitN(ansi.Strip(m.processView(100, 20)), "\n", 2)[0]
	}
	if h := heading(); !strings.Contains(h, "3 ·") || strings.Contains(h, "3/1") {
		t.Fatalf("process heading mixed two different sampling times: %q", h)
	}
	m.query = "worker"
	m.refreshRows()
	if h := heading(); !strings.Contains(h, "1/3") {
		t.Fatalf("filtered count has the wrong denominator: %q", h)
	}
}

func TestUnavailableDiskCountersAndMountCapacity(t *testing.T) {
	m, _ := model(t)
	m.settings.Language = "en"
	d := &m.snapshot.Disks[0]
	d.CountersUnavailable = true
	d.Mounts = []collector.Mount{{Path: "/data", FSType: "ext4", CapacityUnavailable: true}}
	text := ansi.Strip(m.diskView(0, 110, 28))
	if !strings.Contains(text, "Total read — · Total written —") || !strings.Contains(text, "/data (ext4) · — / —") {
		t.Fatal("missing disk data printed as a measured zero", text)
	}
}

func TestOverviewShowsCPUModelOnCPUCardAndAcceleratorTempPower(t *testing.T) {
	m, _ := model(t)
	m.settings.Language = "en"
	s := m.snapshot
	s.CPU.Name = "AMD EPYC 9654 96-Core Processor"
	s.GPUs[0].Utilization = 42
	s.GPUs[0].MemoryUsed = 12 << 30
	s.GPUs[0].MemoryTotal = 80 << 30
	s.GPUs[0].Temperature = 54
	s.GPUs[0].Power = 215.5
	npu := platform.EmptyNPU("ascend:0:0", "Ascend910 · 0:0", "npu-smi")
	npu.Utilization = 10
	npu.MemoryUsed = 3 << 30
	npu.MemoryTotal = 64 << 30
	npu.Temperature = 43
	s.NPUs = []platform.NPU{npu}
	m.Update(sampleMsg{snapshot: s})

	out := ansi.Strip(m.overview(150, 36))
	lines := strings.Split(out, "\n")
	if strings.Contains(lines[0], "AMD EPYC 9654") {
		t.Fatalf("CPU model should not be in Performance title: %q", lines[0])
	}
	if !strings.Contains(out, "CPU · AMD EPYC 9654 96-Core Processor") {
		t.Fatalf("CPU model missing from CPU card: %s", out)
	}
	if !strings.Contains(out, "54.0 °C") || !strings.Contains(out, "215.5 W") {
		t.Fatalf("GPU temperature or power missing from overview: %s", out)
	}
	if !strings.Contains(out, "43.0 °C") || strings.Contains(out, "NaN W") {
		t.Fatalf("NPU temperature missing or unknown power leaked in overview: %s", out)
	}
}

func TestMemoryPressureDisplayAndColoring(t *testing.T) {
	background := regexp.MustCompile(`\x1b\[[0-9;]*48;(2|5);[0-9;]*m`)
	foreground := regexp.MustCompile(`\x1b\[[0-9;]*38;(2|5);[0-9;]*m`)
	for _, language := range []string{"en", "zh-CN"} {
		m, _ := model(t)
		m.settings.Language = language

		// Unknown pressure is omitted everywhere.
		m.snapshot.Memory.Pressure = platform.EmptyMemoryPressure()
		if strings.Contains(ansi.Strip(m.memoryView(118, 31)), m.tr("Memory pressure %s", "")) {
			t.Fatal("unknown pressure should be omitted in memoryView", language)
		}
		if strings.Contains(ansi.Strip(m.overview(150, 36)), m.tr("Pressure %s", "")) {
			t.Fatal("unknown pressure should be omitted in overview", language)
		}

		// macOS VM pressure (100% = max pressure) changes color across levels with no background.
		seenColors := map[string]bool{}
		for _, tc := range []struct {
			level platform.MemoryPressureLevel
			pct   float64
			label string
		}{
			{platform.PressureNormal, 23, m.tr("Normal") + " 23%"},
			{platform.PressureWarning, 70, m.tr("Warning") + " 70%"},
			{platform.PressureCritical, 95, m.tr("Critical") + " 95%"},
		} {
			m.snapshot.Memory.Pressure = platform.MemoryPressure{
				Known: true, Kind: platform.MemoryPressureVM, Level: tc.level, Percent: tc.pct,
			}
			memOut := m.memoryView(118, 31)
			wantMem := m.tr("Memory pressure %s", tc.label)
			found := false
			for _, line := range strings.Split(memOut, "\n") {
				if !strings.Contains(ansi.Strip(line), wantMem) {
					continue
				}
				if background.MatchString(line) {
					t.Fatal("memory pressure must not have a background highlight", language, line)
				}
				color := foreground.FindString(line)
				if color == "" {
					t.Fatal("memory pressure missing foreground color", language, line)
				}
				seenColors[color] = true
				found = true
			}
			if !found {
				t.Fatalf("%s memoryView missing %q in:\n%s", language, wantMem, ansi.Strip(memOut))
			}
			overOut := ansi.Strip(m.overview(150, 36))
			wantOver := m.tr("Pressure %s", tc.label)
			if !strings.Contains(overOut, wantOver) {
				t.Fatalf("%s overview missing %q in:\n%s", language, wantOver, overOut)
			}
		}
		if len(seenColors) != 3 {
			t.Fatalf("%s expected 3 distinct colors for normal/warning/critical, got %d", language, len(seenColors))
		}

		// Linux PSI renders stall percentage + 60s/300s + full detail in memoryView.
		m.snapshot.Memory.Pressure = platform.MemoryPressure{
			Known: true, Kind: platform.MemoryPressurePSI, Level: platform.PressureNormal,
			Percent: 0.08, SomeAvg10: 0.08, SomeAvg60: 0.02, SomeAvg300: 0.00, FullAvg10: 0.08,
		}
		psiOut := ansi.Strip(m.memoryView(118, 31))
		for _, want := range []string{
			m.tr("Memory pressure %s", m.tr("Normal")+" 0.08%"),
			"PSI 60s 0.02% · 300s 0.00%",
			"PSI full 0.08%",
		} {
			if !strings.Contains(psiOut, want) {
				t.Fatalf("%s PSI memoryView missing %q in:\n%s", language, want, psiOut)
			}
		}
		overPSI := ansi.Strip(m.overview(150, 36))
		if !strings.Contains(overPSI, m.tr("Pressure %s", m.tr("Normal")+" 0.08%")) {
			t.Fatalf("%s PSI overview missing pressure: %s", language, overPSI)
		}
	}
}
