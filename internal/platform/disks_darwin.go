//go:build darwin

package platform

import (
	"context"
	"path/filepath"
	"regexp"

	"github.com/shirou/gopsutil/v4/disk"
)

var physicalDisk = regexp.MustCompile(`^disk[0-9]+$`)

func ReadDisks(ctx context.Context, previous []string) (DiskInventory, error) {
	counters, err := disk.IOCountersWithContext(ctx)
	inv := DiskInventory{Devices: make(map[string]DiskReading), Incomplete: err != nil}
	types := darwinDiskTypes(ctx)
	if err != nil {
		for _, name := range previous {
			inv.Devices[name] = DiskReading{Type: types[name]}
		}
	}
	for name, value := range counters {
		if physicalDisk.MatchString(name) {
			inv.Devices[name] = DiskReading{Type: types[name], Counters: &value}
		}
	}
	return inv, err
}

func darwinDiskTypes(ctx context.Context) map[string]string {
	out := map[string]string{}
	if ctx.Err() != nil {
		return out
	}
	a, err := nativeIOKit()
	if err != nil {
		return out
	}
	_ = a.objects("IOMedia", func(entry uint32) {
		if ctx.Err() != nil {
			return
		}
		whole := a.prop(entry, "Whole")
		if whole != 0 {
			defer a.release(whole)
		}
		if !a.flag(whole) {
			return
		}
		bsd := a.prop(entry, "BSD Name")
		if bsd == 0 {
			return
		}
		name := a.text(bsd)
		a.release(bsd)
		if !physicalDisk.MatchString(name) {
			return
		}
		rem := a.prop(entry, "Removable")
		removable := false
		if rem != 0 {
			removable = a.flag(rem)
			a.release(rem)
		}
		var interconnect, mediumType, productName string
		if proto := a.searchParentProp(entry, "Protocol Characteristics"); proto != 0 {
			interconnect = a.text(a.value(proto, "Physical Interconnect"))
			a.release(proto)
		}
		if dev := a.searchParentProp(entry, "Device Characteristics"); dev != 0 {
			mediumType = a.text(a.value(dev, "Medium Type"))
			productName = a.text(a.value(dev, "Product Name"))
			a.release(dev)
		}
		if kind := classifyDarwinDisk(interconnect, mediumType, productName, removable); kind != "" {
			out[name] = kind
		}
	})
	return out
}

func MountBelongs(device, disk string) bool {
	name := filepath.Base(device)
	return name == disk || regexp.MustCompile(`^`+regexp.QuoteMeta(disk)+`s[0-9]+(s[0-9]+)?$`).MatchString(name)
}
