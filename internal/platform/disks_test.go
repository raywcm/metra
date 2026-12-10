package platform

import (
	"context"
	"runtime"
	"testing"
)

func TestClassifyLinuxDisk(t *testing.T) {
	cases := []struct {
		name       string
		devName    string
		sysfsPath  string
		devType    string
		model      string
		rotational string
		removable  bool
		want       string
	}{
		{"nvme by name", "nvme0n1", "/sys/devices/pci0000:00/nvme/nvme0", "", "Samsung SSD", "0", false, "NVMe"},
		{"sata ssd", "sda", "/sys/devices/pci0000:00/ata1/host0/target0:0:0/0:0:0:0", "", "CT1000MX500SSD1", "0", false, "SSD"},
		{"sata hdd", "sdb", "/sys/devices/pci0000:00/ata2/host1/target1:0:0/1:0:0:0", "", "WDC WD10JPVT", "1", false, "HDD"},
		{"emmc by device type", "mmcblk0", "/sys/devices/platform/fe2e0000.mmc/mmc_host/mmc0/mmc0:0001", "MMC", "", "0", false, "eMMC"},
		{"sd/tf by device type", "mmcblk1", "/sys/devices/platform/fe2b0000.mmc/mmc_host/mmc1/mmc1:aaaa", "SD", "", "0", true, "SD"},
		{"sd fallback by removable", "mmcblk0", "/sys/devices/platform/mmc", "", "", "0", true, "SD"},
		{"emmc fallback non-removable", "mmcblk0", "/sys/devices/platform/mmc", "", "", "0", false, "eMMC"},
		{"ufs storage", "sda", "/sys/devices/platform/soc/1d84000.ufshcd/host0/target0:0:0", "", "UFS", "0", false, "UFS"},
		{"usb flash", "sdc", "/sys/devices/pci0000:00/usb1/1-1/1-1:1.0/host2/target2:0:0", "", "SanDisk Ultra", "0", true, "USB"},
		{"usb sd card reader", "sdd", "/sys/devices/pci0000:00/usb2/2-1/2-1:1.0/host3/target3:0:0", "", "USB3.0 SD/MMC Card Reader", "0", true, "SD"},
		{"usb ssd enclosure not misread as sd", "sde", "/sys/devices/pci0000:00/usb2/2-2/2-2:1.0/host4/target4:0:0", "", "Samsung Portable SSD T7", "0", false, "USB"},
		{"virtio unknown media", "vda", "/sys/devices/pci0000:00/virtio1", "", "", "0", false, ""},
		{"virtio explicit rotational", "vdb", "/sys/devices/pci0000:00/virtio2", "", "", "1", false, "HDD"},
		{"unknown", "dm-0", "", "", "", "", false, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := classifyLinuxDisk(tc.devName, tc.sysfsPath, tc.devType, tc.model, tc.rotational, tc.removable); got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestClassifyDarwinDisk(t *testing.T) {
	cases := []struct {
		name         string
		interconnect string
		mediumType   string
		product      string
		removable    bool
		want         string
	}{
		{"sata ssd", "SATA", "Solid State", "BR 256GB", false, "SSD"},
		{"sata hdd", "SATA", "Rotational", "WDC WD10JPVT", false, "HDD"},
		{"apple fabric ssd", "Apple Fabric", "Solid State", "APPLE SSD AP0512Z", false, "SSD"},
		{"pcie nvme", "PCI-Express", "Solid State", "Samsung 990 PRO", false, "NVMe"},
		{"built-in sd reader", "Secure Digital", "", "Built In SDXC Reader", true, "SD"},
		{"usb drive", "USB", "Solid State", "SanDisk Extreme", true, "USB"},
		{"usb sd reader", "USB", "", "USB3.0 SDXC Card Reader", true, "SD"},
		{"unknown", "", "", "", false, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := classifyDarwinDisk(tc.interconnect, tc.mediumType, tc.product, tc.removable); got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestReadDisksDetectsTypesOnDarwin(t *testing.T) {
	if runtime.GOOS != "darwin" {
		return
	}
	inv, err := ReadDisks(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(inv.Devices) == 0 {
		t.Skip("no physical disks exposed")
	}
	typed := false
	for _, d := range inv.Devices {
		if d.Type != "" {
			typed = true
			break
		}
	}
	if !typed {
		t.Fatalf("expected at least one darwin physical disk with a detected type, got %+v", inv.Devices)
	}
}
