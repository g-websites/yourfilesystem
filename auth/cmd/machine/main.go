// machine 在命令行里看本机的主板序列号、硬盘序列号，以及按某个软件标识算出的机器码。
// 只是调试 / 核对用；真正的机器码由「软件授权工具」自动算。
//
// 用法（在 auth 目录下）：go run ./cmd/machine -software onlyforyou
package main

import (
	"flag"
	"fmt"
	"os"

	"onlyforyou/auth/core"
)

func main() {
	software := flag.String("software", "onlyforyou", "软件标识")
	flag.Parse()

	hw, err := core.ReadHardwareSerials()
	if err != nil {
		fmt.Println("读取硬件序列号失败：", err)
		os.Exit(1)
	}
	fmt.Println("主板序列号：", hw.Mainboard)
	if hw.Note != "" {
		fmt.Println("  说明：", hw.Note, "（WMI 原始值：", hw.RawBoard, "）")
	}
	fmt.Println("硬盘序列号：", hw.Disk)
	fmt.Println("软件标识：  ", *software)
	fmt.Println("机器码：    ", core.MachineCode(hw.Mainboard, hw.Disk, *software))
}
