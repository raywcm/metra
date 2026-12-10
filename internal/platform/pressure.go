package platform

import (
	"math"
	"os"
	"strconv"
	"strings"
)

type MemoryPressureKind string

const (
	MemoryPressureNone MemoryPressureKind = ""
	MemoryPressureVM   MemoryPressureKind = "vm"
	MemoryPressurePSI  MemoryPressureKind = "psi"
)

type MemoryPressureLevel string

const (
	PressureNormal   MemoryPressureLevel = "normal"
	PressureWarning  MemoryPressureLevel = "warning"
	PressureCritical MemoryPressureLevel = "critical"
)

// MemoryPressure reports kernel memory pressure on a unified 0–100% scale where
// 100% is maximum pressure. On macOS, Percent is derived from 100 minus
// kern.memorystatus_level alongside kern.memorystatus_vm_pressure_level. On
// Linux, Percent comes from PSI stall percentages (/proc/pressure/memory or
// cgroup v2 memory.pressure). Unavailable readings stay unknown rather than
// falling back to capacity usage.
type MemoryPressure struct {
	Known      bool
	Kind       MemoryPressureKind
	Level      MemoryPressureLevel
	Percent    float64
	SomeAvg10  float64
	SomeAvg60  float64
	SomeAvg300 float64
	FullAvg10  float64
	FullAvg60  float64
	FullAvg300 float64
}

func EmptyMemoryPressure() MemoryPressure {
	nan := math.NaN()
	return MemoryPressure{
		Percent:    nan,
		SomeAvg10:  nan,
		SomeAvg60:  nan,
		SomeAvg300: nan,
		FullAvg10:  nan,
		FullAvg60:  nan,
		FullAvg300: nan,
	}
}

func readPSIMemoryFile(path string) MemoryPressure {
	data, err := os.ReadFile(path)
	if err != nil {
		return EmptyMemoryPressure()
	}
	return parsePSIMemory(string(data))
}

func parsePSIMemory(text string) MemoryPressure {
	p := EmptyMemoryPressure()
	parseFloat := func(s string) (float64, bool) {
		v, err := strconv.ParseFloat(s, 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || v < 0 || v > 100 {
			return math.NaN(), false
		}
		return v, true
	}
	for _, line := range strings.Split(text, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		kind := fields[0]
		if kind != "some" && kind != "full" {
			continue
		}
		for _, field := range fields[1:] {
			key, raw, ok := strings.Cut(field, "=")
			if !ok {
				continue
			}
			v, valid := parseFloat(raw)
			if !valid {
				continue
			}
			switch kind + ":" + key {
			case "some:avg10":
				p.SomeAvg10 = v
			case "some:avg60":
				p.SomeAvg60 = v
			case "some:avg300":
				p.SomeAvg300 = v
			case "full:avg10":
				p.FullAvg10 = v
			case "full:avg60":
				p.FullAvg60 = v
			case "full:avg300":
				p.FullAvg300 = v
			}
		}
	}
	if math.IsNaN(p.SomeAvg10) && math.IsNaN(p.FullAvg10) {
		return EmptyMemoryPressure()
	}
	p.Known = true
	p.Kind = MemoryPressurePSI
	p.Percent = p.SomeAvg10
	if math.IsNaN(p.Percent) {
		p.Percent = p.FullAvg10
	}
	p.Level = psiPressureLevel(p.SomeAvg10, p.FullAvg10)
	return p
}

func psiPressureLevel(some10, full10 float64) MemoryPressureLevel {
	if (!math.IsNaN(full10) && full10 >= 30) || (!math.IsNaN(some10) && some10 >= 60) {
		return PressureCritical
	}
	if (!math.IsNaN(full10) && full10 >= 15) || (!math.IsNaN(some10) && some10 >= 25) {
		return PressureWarning
	}
	return PressureNormal
}

func darwinMemoryPressure(vmLevel uint32, vmLevelOK bool, headroom uint32, headroomOK bool) MemoryPressure {
	p := EmptyMemoryPressure()
	if vmLevelOK {
		switch vmLevel {
		case 1:
			p.Level = PressureNormal
		case 2:
			p.Level = PressureWarning
		case 4:
			p.Level = PressureCritical
		}
	}
	if headroomOK && headroom <= 100 {
		p.Percent = float64(100 - headroom)
	}
	if p.Level == "" && math.IsNaN(p.Percent) {
		return EmptyMemoryPressure()
	}
	p.Known = true
	p.Kind = MemoryPressureVM
	return p
}
