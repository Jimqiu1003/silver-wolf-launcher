package main

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"silver-wolf-launcher/internal/adapters"
	"silver-wolf-launcher/internal/core"
)

// cmdGames 列出已注册的游戏适配器、其能力，以及本机探测到的安装。
//
// 这是 U1 最小可用入口：它证明 core → adapter → 真实探测这条路是通的，
// 又完全不碰会话/注入/代理这些已验证的行为。
func cmdGames(args []string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	reg, err := adapters.Default()
	if err != nil {
		return fmt.Errorf("构造游戏注册表失败: %w", err)
	}

	verbose := false
	for _, a := range args {
		if a == "-v" || a == "--verbose" {
			verbose = true
		}
	}

	fmt.Printf("已注册游戏 %d 个\n", reg.Len())
	for _, id := range reg.IDs() {
		adapter, err := reg.Get(id)
		if err != nil {
			fmt.Printf("\n  %s  ← 取不到适配器: %v\n", id, err)
			continue
		}

		fmt.Printf("\n  %s  %s\n", adapter.ID(), adapter.Name())
		fmt.Printf("    能力    %s\n", capabilityList(adapter.Capabilities()))

		insts, derr := adapter.DetectInstallations(ctx)
		if derr != nil {
			// 探测失败要说出来，但不算命令失败——其他游戏仍可展示
			fmt.Printf("    安装    探测失败: %v\n", derr)
			continue
		}
		if len(insts) == 0 {
			fmt.Printf("    安装    未探测到\n")
			continue
		}
		for _, inst := range insts {
			ver := inst.Version
			if ver == "" {
				ver = "版本未知"
			}
			fmt.Printf("    安装    %s  (%s)\n", inst.Root, ver)
			if verbose {
				fmt.Printf("            可执行文件 %s\n", inst.Executable)
				cfg, cerr := adapter.LoadConfig(ctx, inst)
				if cerr != nil {
					fmt.Printf("            读取配置失败: %v\n", cerr)
				} else {
					for _, k := range sortedKeys(cfg) {
						fmt.Printf("            %-14s %v\n", k, cfg[k])
					}
				}
			}
		}
	}

	fmt.Println()
	fmt.Println("能力说明：只有声明了对应能力的游戏，相关功能才会出现在界面上。")
	fmt.Println("未实现的功能不会声明能力，也不会显示入口。")
	_ = os.Stdout
	return nil
}

func capabilityList(caps []core.Capability) string {
	if len(caps) == 0 {
		return "（无）"
	}
	parts := make([]string, 0, len(caps))
	for _, c := range caps {
		parts = append(parts, string(c))
	}
	return strings.Join(parts, ", ")
}

func sortedKeys(m core.GameConfig) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	// 键少，插入排序足够，避免为一个 CLI 打印引入 sort 依赖的成本
	for i := 1; i < len(keys); i++ {
		for j := i; j > 0 && keys[j] < keys[j-1]; j-- {
			keys[j], keys[j-1] = keys[j-1], keys[j]
		}
	}
	return keys
}
