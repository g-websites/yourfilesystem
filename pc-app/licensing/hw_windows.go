//go:build windows

package licensing

import (
	"bytes"
	"context"
	"os/exec"
	"strings"
	"syscall"
	"time"
)

// HardwareSerials 本机硬件序列号（只在本地读，不联网、不上传）。
type HardwareSerials struct {
	Mainboard string `json:"mainboard"` // 实际参与算机器码的主板序列号
	RawBoard  string `json:"rawBoard"`  // WMI 读到的原始主板序列号
	BIOS      string `json:"bios"`      // BIOS 序列号（主板序列号读不到时用它顶替）
	Disk      string `json:"disk"`      // 系统盘所在物理硬盘的序列号
	Note      string `json:"note"`      // 回退 / 提示说明
}

// 主板序列号是这些值的都是厂商没写真实序列号，不能当唯一标识用。
func isPlaceholderSerial(s string) bool {
	t := strings.ToLower(strings.TrimSpace(s))
	if t == "" {
		return true
	}
	if strings.Contains(t, "to be filled") {
		return true
	}
	switch t {
	case "default string", "system serial number", "not specified", "not applicable",
		"none", "n/a", "na", "unknown", "0", "123456789", "serial number":
		return true
	}
	return false
}

// cleanSerial 清理 WMI 读出来的序列号：去控制字符、压空白、去首尾空白。
func cleanSerial(s string) string {
	s = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return ' '
		}
		return r
	}, s)
	return strings.Join(strings.Fields(s), " ")
}

const hwPS = `$ErrorActionPreference = 'SilentlyContinue'
$mb = (Get-CimInstance Win32_BaseBoard | Select-Object -First 1 -ExpandProperty SerialNumber)
$bios = (Get-CimInstance Win32_BIOS | Select-Object -First 1 -ExpandProperty SerialNumber)
$disk = (Get-CimInstance Win32_DiskDrive | Where-Object { $_.MediaType -notmatch 'Removable' } | Sort-Object Index | Select-Object -First 1 -ExpandProperty SerialNumber)
Write-Output ('MB=' + $mb)
Write-Output ('BIOS=' + $bios)
Write-Output ('DISK=' + $disk)
`

// ReadHardwareSerials 读主板序列号、硬盘序列号（Windows：PowerShell 调 CIM / WMI）。
// 主板序列号是占位符（很多品牌机写 To be filled by O.E.M.）时改用 BIOS 序列号；
// 读不到 / 占位符的序列号统一置为空字符串参与机器码计算，不再报错（这类机器会共享同一个机器码）。
func ReadHardwareSerials() (HardwareSerials, error) {
	var out HardwareSerials
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-Command", hwPS)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		out.Note = "读取本机硬件序列号失败（" + err.Error() + "），使用空占位生成机器码"
		return out, nil
	}
	for _, line := range strings.Split(strings.ReplaceAll(stdout.String(), "\r", ""), "\n") {
		switch {
		case strings.HasPrefix(line, "MB="):
			out.RawBoard = cleanSerial(line[3:])
		case strings.HasPrefix(line, "BIOS="):
			out.BIOS = cleanSerial(line[5:])
		case strings.HasPrefix(line, "DISK="):
			out.Disk = cleanSerial(line[5:])
		}
	}
	var notes []string
	out.Mainboard = out.RawBoard
	if isPlaceholderSerial(out.Mainboard) {
		if !isPlaceholderSerial(out.BIOS) {
			out.Mainboard = out.BIOS
			if out.RawBoard != "" {
				notes = append(notes, "主板序列号是厂商占位符「"+out.RawBoard+"」，改用 BIOS 序列号")
			} else {
				notes = append(notes, "读不到主板序列号，改用 BIOS 序列号")
			}
		} else {
			out.Mainboard = ""
			notes = append(notes, "读不到可用的主板/BIOS 序列号，已用空字符串占位参与机器码计算")
		}
	}
	if out.Disk == "" {
		notes = append(notes, "读不到硬盘序列号，已用空字符串占位参与机器码计算")
	}
	out.Note = strings.Join(notes, "；")
	return out, nil
}
