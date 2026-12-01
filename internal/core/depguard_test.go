package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// 依赖方向测试：core 不得知道任何具体游戏的存在。
//
// 这是 ADR-010 的硬约束，也是整个多游戏架构能否成立的前提。
// 没有这条测试，"core 不依赖 HSR" 只是一句文档承诺——
// 而文档承诺会在某次"就这一次，先 import 一下"之后失效。
//
// 实现方式刻意不引入额外依赖：只读源码，只匹配真正的 import 行。
// 早期版本用 strings.Contains 全文匹配，结果匹配到了禁词表自身（包括本文件），
// 是典型的自检测假阳性——现在跳过本文件，且只认 import 行。

const depguardSelf = "depguard_test.go"

var forbiddenImports = []string{
	"silver-wolf-launcher/internal/hsr",
	"silver-wolf-launcher/internal/adapters",
	"silver-wolf-launcher/internal/session",
	"silver-wolf-launcher/internal/srmi",
	"silver-wolf-launcher/internal/upstream",
}

// importLines 只返回形如 `\t"path"` 或 `\t"path" // note` 的导入行。
//
// 这样注释、字符串字面量、以及本文件里的禁词表都不会被误判。
func importLines(src string) []string {
	var out []string
	inBlock := false
	for _, raw := range strings.Split(src, "\n") {
		line := strings.TrimSpace(raw)
		switch {
		case strings.HasPrefix(line, "import ("):
			inBlock = true
			continue
		case inBlock && line == ")":
			inBlock = false
			continue
		}
		// 单行 import "x"
		if strings.HasPrefix(line, `import "`) {
			out = append(out, line)
			continue
		}
		if !inBlock {
			continue
		}
		if strings.HasPrefix(line, `"`) || strings.HasPrefix(line, "//") == false && strings.HasPrefix(line, "`") {
			out = append(out, line)
		}
	}
	return out
}

func scanFiles(t *testing.T, pattern string, skipSelf bool) {
	t.Helper()
	files, err := filepath.Glob(pattern)
	if err != nil {
		t.Fatal(err)
	}
	scanned := 0
	for _, f := range files {
		if skipSelf && filepath.Base(f) == depguardSelf {
			continue
		}
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatalf("读 %s 失败: %v", f, err)
		}
		scanned++
		for _, line := range importLines(string(data)) {
			for _, bad := range forbiddenImports {
				if strings.Contains(line, `"`+bad) {
					t.Errorf("%s 违反了依赖方向：core 不得 import %s（见 ADR-010）", f, bad)
				}
			}
		}
	}
	if scanned == 0 {
		t.Fatal("没有扫描到任何文件，测试本身失效了")
	}
}

func TestCoreDoesNotImportGameSpecificPackages(t *testing.T) {
	scanFiles(t, "*.go", true)
}

// 测试文件同样受限。
//
// 这条防止有人用 _test.go 绕过上面的检查：虽然测试代码不进二进制，
// 但一旦 core 的测试开始摸真实游戏代码，core 的边界就已经破了。
func TestCoreTestFilesOnlyUseCoreAndFake(t *testing.T) {
	scanFiles(t, "*_test.go", true)
}

// 自检：importLines 能正确识别导入行，且不把注释当导入。
func TestImportLinesParsing(t *testing.T) {
	src := `package x

import (
	"context"
	"strings"

	"silver-wolf-launcher/internal/core" // 合法
)

import "os"

// "silver-wolf-launcher/internal/hsr"  ← 注释，不应被当成导入
`
	lines := importLines(src)
	joined := strings.Join(lines, "\n")
	for _, want := range []string{`"context"`, `"strings"`, `"os"`} {
		if !strings.Contains(joined, want) {
			t.Errorf("应识别出 %s，实际: %v", want, lines)
		}
	}
	if strings.Contains(joined, "internal/hsr") {
		t.Error("注释里的包名不应被识别为导入")
	}
}
