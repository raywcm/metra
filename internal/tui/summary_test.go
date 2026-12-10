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

		// macOS VM pressure (100% = max pressure) shows percentage only and changes color across levels with no background.
		seenColors := map[string]bool{}
		for _, tc := range []struct {
			level platform.MemoryPressureLevel
			pct   float64
			label string
		}{
			{platform.PressureNormal, 23, "23%"},
			{platform.PressureWarning, 70, "70%"},
			{platform.PressureCritical, 95, "95%"},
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
			wantOver := "10.0 GiB · " + m.tr("Pressure") + " " + tc.label
			if !strings.Contains(overOut, wantOver) {
				t.Fatalf("%s overview missing compact %q in:\n%s", language, wantOver, overOut)
			}
			for _, unwanted := range []string{"Normal", "Warning", "Critical", "正常", "警告", "严重"} {
				if strings.Contains(overOut, unwanted) || strings.Contains(ansi.Strip(memOut), unwanted) {
					t.Fatalf("%s unexpected level word %q rendered", language, unwanted)
				}
			}
		}
		if len(seenColors) != 3 {
			t.Fatalf("%s expected 3 distinct colors for normal/warning/critical, got %d", language, len(seenColors))
		}

		// Linux PSI renders stall percentage + 60s/300s + full detail in memoryView, colored smoothly by percentage.
		m.snapshot.Memory.Pressure = platform.MemoryPressure{
			Known: true, Kind: platform.MemoryPressurePSI, Level: platform.PressureNormal,
			Percent: 8.37, SomeAvg10: 8.37, SomeAvg60: 0.02, SomeAvg300: 0.00, FullAvg10: 8.37,
		}
		psiOut := ansi.Strip(m.memoryView(118, 31))
		for _, want := range []string{
			m.tr("Memory pressure %s", "8.37%") + " · PSI 60s 0.02% · 300s 0.00% · PSI full 8.37%",
		} {
			if !strings.Contains(psiOut, want) {
				t.Fatalf("%s PSI memoryView missing compact %q in:\n%s", language, want, psiOut)
			}
		}
		overPSI := ansi.Strip(m.overview(150, 36))
		if !strings.Contains(overPSI, "10.0 GiB · "+m.tr("Pressure")+" 8.37%") {
			t.Fatalf("%s PSI overview missing compact pressure: %s", language, overPSI)
		}
	}
}

func TestDiskTypeLabelsInTabsOverviewAndDetail(t *testing.T) {
	for _, language := range []string{"en", "zh-CN"} {
		m, _ := model(t)
		m.settings.Language = language
		s := m.snapshot
		s.Disks = []collector.Disk{
			{ID: "nvme0n1", Name: "nvme0n1", Type: "NVMe", ReadRate: 1 << 20, WriteRate: 2 << 20},
			{ID: "disk0", Name: "disk0", Type: "SSD", ReadRate: 1 << 20, WriteRate: 2 << 20},
			{ID: "disk1", Name: "disk1", Type: "HDD", ReadRate: 1 << 20, WriteRate: 2 << 20},
			{ID: "mmcblk0", Name: "mmcblk0", Type: "eMMC", ReadRate: 1 << 20, WriteRate: 2 << 20},
			{ID: "mmcblk1", Name: "mmcblk1", Type: "SD", ReadRate: 1 << 20, WriteRate: 2 << 20},
			{ID: "vda", Name: "vda", Type: "", ReadRate: 1 << 20, WriteRate: 2 << 20},
		}
		m.Update(sampleMsg{snapshot: s})

		tabs := ansi.Strip(m.tabBar(200))
		for _, want := range []string{"NVMe0", "SSD0", "HDD0", "eMMC0", "SD0", m.tr("Disk%d", 0)} {
			if !strings.Contains(tabs, want) {
				t.Fatalf("%s tabBar missing %q in %q", language, want, tabs)
			}
		}
		over := ansi.Strip(m.overview(180, 48))
		for _, want := range []string{"NVMe0 · nvme0n1", "SSD0 · disk0", "HDD0 · disk1", "eMMC0 · mmcblk0", "SD0 · mmcblk1", m.tr("Disk%d", 0) + " · vda"} {
			if !strings.Contains(over, want) {
				t.Fatalf("%s overview missing %q in:\n%s", language, want, over)
			}
		}
		detail := ansi.Strip(m.diskView(4, 100, 24))
		if !strings.Contains(detail, "SD0  mmcblk1") {
			t.Fatalf("%s diskView missing SD0 title: %s", language, detail)
		}
	}
}
