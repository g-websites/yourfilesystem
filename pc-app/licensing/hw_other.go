//go:build !windows

package licensing

import "errors"

// HardwareSerials 非 Windows 上占位，读硬件序列号只实现了 Windows（WMI）。
type HardwareSerials struct {
	Mainboard string `json:"mainboard"`
	RawBoard  string `json:"rawBoard"`
	BIOS      string `json:"bios"`
	Disk      string `json:"disk"`
	Note      string `json:"note"`
}

// ReadHardwareSerials 非 Windows 平台不支持。
func ReadHardwareSerials() (HardwareSerials, error) {
	return HardwareSerials{}, errors.New("读取主板 / 硬盘序列号只支持 Windows")
}