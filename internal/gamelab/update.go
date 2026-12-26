package gamelab

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"
)

const upstream = "https://git.xeondev.com/CoLynch/zizzy.git"

var revision = regexp.MustCompile("^[a-f0-9]{40}$")

func tool(ctx context.Context, dir, exe string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, exe, args...)
	cmd.Dir = dir
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	out, e := cmd.Output()
	return strings.TrimSpace(string(out)), e
}

func (l Layout) updateMarker() string {
	return filepath.Join(l.Data, "pending-update.json")
}

func (l Layout) update(ctx context.Context, apply bool) (string, error) {
	if isFile(l.updateMarker()) {
		return "", errors.New("更新曾中断，请先检查 " + l.updateMarker())
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	if l.Key != WuWa {
		return "", errors.New("当前游戏不支持更新")
	}
	git := func(args ...string) (string, error) { return tool(ctx, l.ServerPath, "git", args...) }
	origin, e := git("remote", "get-url", "origin")
	if e != nil || origin != upstream {
		return "", errors.New("请确认 Git 可用且服务端来源为 zizzy 上游")
	}
	head, e := git("rev-parse", "HEAD")
	if e != nil || !revision.MatchString(head) {
		return "", errors.New("无法确定本地版本")
	}
	out, e := git("ls-remote", "--exit-code", upstream, "refs/heads/master")
	next, _, _ := strings.Cut(out, "\t")
	if e != nil || !revision.MatchString(next) {
		return "", errors.New("无法检查 zizzy 更新，请检查网络与 Git")
	}
	if head == next {
		return "已与上游 master 同步 · " + head[:8], nil
	}
	if !apply {
		return "可用版本 " + head[:8] + " → " + next[:8] + "，更新将编译上游源码", nil
	}
	unlock, e := l.lock()
	if e != nil {
		return "", e
	}
	defer unlock()
	if e = l.idle(); e != nil {
		return "", e
	}
	if l.privateGameMayRun() {
		return "", errors.New("请先退出游戏")
	}
	clean := func() bool {
		branch, a := git("branch", "--show-current")
		status, b := git("status", "--porcelain", "--untracked-files=all")
		current, c := git("rev-parse", "HEAD")
		return a == nil && b == nil && c == nil && current == head && branch == "master" && status == ""
	}
	if !clean() {
		return "", errors.New("仅可更新干净的 master 工作树")
	}
	zig := filepath.Join(l.Work, "Tools", "zig-x86_64-windows-0.16.0", "zig.exe")
	if v, err := tool(ctx, l.Work, zig, "version"); err != nil || v != "0.16.0" {
		return "", errors.New("需要 Zig 0.16.0")
	}
	if _, e = git("fetch", "--no-tags", upstream, "refs/heads/master"); e != nil {
		return "", errors.New("拉取失败，保留当前版本")
	}
	if _, e = git("merge-base", "--is-ancestor", head, next); e != nil {
		return "", errors.New("上游无法快进，请检查版本")
	}
	readme, e := git("show", next+":README.md")
	if e != nil || !strings.Contains(readme, "targeting "+l.Line+" LIVE") || !strings.Contains(readme, "Zig 0.16.0") {
		return "", errors.New("上游版本或构建工具已变化，停止更新")
	}
	if changes, err := git("diff", "--name-only", head, next, "--", "state/player", "state/account", "player", "account", "assets/BinData", "zig-out"); err != nil || changes != "" {
		return "", errors.New("上游涉及存档或数据目录，停止更新")
	}
	dest := filepath.Join(l.Work, "Ops", "Backups")
	if e = os.MkdirAll(dest, 0700); e != nil {
		return "", e
	}
	backup, e := os.MkdirTemp(dest, "zizzy-"+head[:8]+"-")
	if e != nil {
		return "", e
	}
	for _, rel := range []string{"state", "account", "player", "assets/BinData", "zig-out/bin"} {
		p := filepath.Join(l.ServerPath, rel)
		if _, err := os.Stat(p); os.IsNotExist(err) && (rel == "account" || rel == "player") {
			continue
		}
		if e = os.CopyFS(filepath.Join(backup, rel), os.DirFS(p)); e != nil {
			return "", fmt.Errorf("备份 %s 失败，未更新", rel)
		}
	}
	stage := filepath.Join(backup, "candidate")
	if _, e = git("worktree", "add", "--detach", stage, next); e != nil {
		return "", errors.New("无法创建独立构建目录")
	}
	defer git("worktree", "remove", stage)
	if _, e = tool(ctx, stage, zig, "build", "-Doptimize=ReleaseSmall", "-j6"); e != nil {
		return "", errors.New("编译失败，当前服务未变更")
	}
	bin := filepath.Join(stage, "zig-out", "bin")
	for _, name := range l.Services {
		if !isFile(filepath.Join(bin, name)) {
			return "", errors.New("上游组件已更名，停止更新")
		}
	}
	if !clean() || l.idle() != nil || l.privateGameMayRun() {
		return "", errors.New("本机状态变化，停止更新")
	}
	if e = saveJSON(l.updateMarker(), map[string]string{"from": head, "to": next, "backup": backup}); e != nil {
		return "", e
	}
	if _, e = git("merge", "--ff-only", "--no-overwrite-ignore", next); e != nil {
		if clean() {
			os.Remove(l.updateMarker())
		}
		return "", errors.New("快进失败，请检查工作树")
	}
	live := filepath.Join(l.ServerPath, "zig-out", "bin")
	if e = os.Rename(live, filepath.Join(backup, "previous-bin")); e == nil {
		e = os.Rename(bin, live)
	}
	if e != nil {
		return "", fmt.Errorf("源码已更新，组件切换失败，请从 %s 恢复", backup)
	}
	if e = os.Remove(l.updateMarker()); e != nil {
		return "", e
	}
	return "已更新至 " + next[:8] + " · 备份 " + backup, nil
}
