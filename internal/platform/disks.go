package platform

import (
	"strings"

	"github.com/shirou/gopsutil/v4/disk"
)

type DiskReading struct {
	Sequence uint64 // Linux identifies each attachment, even when its name is reused.
	Type     string // NVMe, SSD, HDD, eMMC, SD, UFS, USB, or "" when unknown.
	Counters *disk.IOCountersStat
}

type DiskInventory struct {
	Devices    map[string]DiskReading
	Incomplete bool
}

func isSDCardReaderModel(model string) bool {
	upper := strings.ToUpper(model)
	for _, token := range []string{"CARD READER", "SD/MMC", "SDXC", "SDHC", "MICROSD", "SD CARD"} {
		if strings.Contains(upper, token) {
			return true
		}
	}
	return false
}

func classifyDarwinDisk(interconnect, mediumType, productName string, removable bool) string {
	bus := strings.ToLower(strings.TrimSpace(interconnect))
	media := strings.ToLower(strings.TrimSpace(mediumType))
	switch {
	case bus == "secure digital" || bus == "sd":
		return "SD"
	case strings.Contains(bus, "nvme"):
		return "NVMe"
	case strings.Contains(bus, "pci-express") && media == "solid state":
		return "NVMe"
	case strings.Contains(bus, "apple fabric") && media == "solid state":
		return "SSD"
	case strings.Contains(bus, "usb"):
		if removable && isSDCardReaderModel(productName) {
			return "SD"
		}
		return "USB"
	case media == "solid state":
		return "SSD"
	case media == "rotational":
		return "HDD"
	default:
		return ""
	}
}

func classifyLinuxDisk(name, sysfsPath, devType, model, rotational string, removable bool) string {
	lowerPath := strings.ToLower(sysfsPath)
	upperType := strings.ToUpper(strings.TrimSpace(devType))
	rot := strings.TrimSpace(rotational)
	switch {
	case strings.HasPrefix(name, "mmcblk") || strings.Contains(lowerPath, "/mmc"):
		switch upperType {
		case "SD", "SDIO", "SDCOMBO":
			return "SD"
		case "MMC":
			return "eMMC"
		}
		if removable {
			return "SD"
		}
		return "eMMC"
	case strings.HasPrefix(name, "nvme") || strings.Contains(lowerPath, "/nvme"):
		return "NVMe"
	case strings.Contains(lowerPath, "ufshcd") || strings.Contains(lowerPath, "/ufs"):
		return "UFS"
	case strings.Contains(lowerPath, "/usb"):
		if removable && isSDCardReaderModel(model) {
			return "SD"
		}
		return "USB"
	case strings.HasPrefix(name, "vd") || strings.HasPrefix(name, "xvd"):
		if rot == "1" {
			return "HDD"
		}
		return ""
	case rot == "1":
		return "HDD"
	case rot == "0":
		return "SSD"
	default:
		return ""
	}
}
