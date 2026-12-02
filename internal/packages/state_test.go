package packages

import (
	"strings"
	"testing"
)

func TestEvaluateCurrent(t *testing.T) {
	v, msg := Evaluate(State{Latest: "2.4.3", Deployed: "2.4.3"})
	if v != Current {
		t.Fatalf("应为 Current，实际 %s", v)
	}
	if !strings.Contains(msg, "2.4.3") {
		t.Fatalf("说明应含版本号: %s", msg)
	}
	if ShouldPrompt(v) {
		t.Fatal("已是最新不应提示")
	}
}

func TestEvaluateUpdateAvailable(t *testing.T) {
	v, msg := Evaluate(State{Latest: "2.4.4", Deployed: "2.4.3"})
	if v != UpdateAvailable {
		t.Fatalf("应为 UpdateAvailable，实际 %s", v)
	}
	if !strings.Contains(msg, "2.4.3") || !strings.Contains(msg, "2.4.4") {
		t.Fatalf("说明应含新旧版本: %s", msg)
	}
	if !ShouldPrompt(v) {
		t.Fatal("可更新应提示")
	}
}

// 跳过某版本后，同样是"有新版本"，结论必须变成 Skipped 且不提示。
func TestEvaluateSkipped(t *testing.T) {
	v, msg := Evaluate(State{Latest: "2.4.4", Deployed: "2.4.3", Skipped: "2.4.4"})
	if v != Skipped {
		t.Fatalf("应为 Skipped，实际 %s", v)
	}
	if ShouldPrompt(v) {
		t.Fatal("已跳过的版本不应再提示")
	}
	if !strings.Contains(msg, "跳过") {
		t.Fatalf("说明应提到跳过: %s", msg)
	}
}

// 跳过的是旧版本、现在又出了更新的版本 → 应重新提示。
func TestEvaluateSkipOnlyAppliesToThatVersion(t *testing.T) {
	v, _ := Evaluate(State{Latest: "2.4.5", Deployed: "2.4.3", Skipped: "2.4.4"})
	if v != UpdateAvailable {
		t.Fatalf("跳过的不是当前最新版时应仍提示更新，实际 %s", v)
	}
}

// 清除跳过 → 回到可更新。
func TestEvaluateAfterClearingSkip(t *testing.T) {
	s := State{Latest: "2.4.4", Deployed: "2.4.3", Skipped: "2.4.4"}
	if v, _ := Evaluate(s); v != Skipped {
		t.Fatalf("前置状态应为 Skipped，实际 %s", v)
	}
	s.Skipped = ClearSkip()
	if v, _ := Evaluate(s); v != UpdateAvailable {
		t.Fatalf("清除跳过后应为 UpdateAvailable，实际 %s", v)
	}
}

// 未安装但知道上游版本。
func TestEvaluateNotInstalled(t *testing.T) {
	v, msg := Evaluate(State{Latest: "2.4.4"})
	if v != NotInstalled {
		t.Fatalf("应为 NotInstalled，实际 %s", v)
	}
	if !strings.Contains(msg, "2.4.4") {
		t.Fatalf("说明应含上游版本: %s", msg)
	}
}

// 信息不足 → Unknown，绝不猜"已是最新"。
func TestEvaluateUnknown(t *testing.T) {
	cases := []State{
		{},
		{Deployed: "2.4.3"},              // 没有上游版本
		{Latest: "2.4.4", Deployed: "9"}, // 本地比上游新
	}
	for _, s := range cases {
		v, msg := Evaluate(s)
		if v != Unknown {
			t.Errorf("状态 %+v 应为 Unknown，实际 %s", s, v)
		}
		if msg == "" {
			t.Errorf("状态 %+v 应给出说明", s)
		}
		if ShouldPrompt(v) {
			t.Errorf("Unknown 不应触发更新提示（需要的是补全信息）")
		}
	}
}

// 版本比较必须按语义，不能按字符串：
// 0.10.0 > 0.9.0（字符串比较会得到相反结论）。
func TestSemanticVersionComparison(t *testing.T) {
	v, _ := Evaluate(State{Latest: "0.10.0", Deployed: "0.9.0"})
	if v != UpdateAvailable {
		t.Fatalf("0.10.0 应大于 0.9.0，实际判定 %s", v)
	}

	v, _ = Evaluate(State{Latest: "0.9.0", Deployed: "0.10.0"})
	if v != Unknown {
		t.Fatalf("本地 0.10.0 高于上游 0.9.0，应为 Unknown，实际 %s", v)
	}
}

// 带前缀的版本号（March7thHoney 的 prod-* tag）必须按数字比较。
//
// 这条曾经是失败的：splitVersion 先把 "-" 之后的内容当后缀丢掉，
// 于是 prod-4.7.0 被切成 "prod" 并按 0 处理，与 prod-4.6.0 判为相等，
// 结果是"永远已是最新"。修复后此断言必须成立。
func TestPrefixedVersions(t *testing.T) {
	v, msg := Evaluate(State{Latest: "prod-4.7.0", Deployed: "prod-4.6.0"})
	if v != UpdateAvailable {
		t.Fatalf("prod-4.7.0 应高于 prod-4.6.0，期望 UpdateAvailable，实际 %s（%s）", v, msg)
	}
	if !ShouldPrompt(v) {
		t.Fatal("可更新应提示")
	}

	// 相同版本
	if v, _ := Evaluate(State{Latest: "prod-4.7.0", Deployed: "prod-4.7.0"}); v != Current {
		t.Fatalf("同版本应为 Current，实际 %s", v)
	}

	// 跳过 prod 版本后应不再提示
	v, _ = Evaluate(State{Latest: "prod-4.7.0", Deployed: "prod-4.6.0", Skipped: "prod-4.7.0"})
	if v != Skipped {
		t.Fatalf("跳过 prod 版本后应为 Skipped，实际 %s", v)
	}
}

// 空白版本号按缺失处理，不当作 0。
func TestBlankVersionsTreatedAsMissing(t *testing.T) {
	v, _ := Evaluate(State{Latest: "  ", Deployed: "  "})
	if v != Unknown {
		t.Fatalf("全空白应为 Unknown，实际 %s", v)
	}
}
