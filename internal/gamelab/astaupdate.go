package gamelab

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"silver-wolf-launcher/internal/update"
	"silver-wolf-launcher/internal/version"
)

const astaRepo = "MeChen618/AstaPS"

func (l Layout) astaPackage(rel update.Release) (update.ProdRelease, error) {
	var empty update.ProdRelease
	if l.Key != Genshin || l.Channel != "live" || !clientNumber.MatchString(rel.TagName) || !strings.HasPrefix(rel.TagName, l.Line+".") {
		return empty, errors.New("上游已经更换版本系列，保留当前配套服务端")
	}
	for _, a := range rel.Assets {
		if a.Name != "grasscutter.jar" {
			continue
		}
		digest, ok := strings.CutPrefix(a.Digest, "sha256:")
		sha, err := hex.DecodeString(digest)
		if !ok || err != nil || len(sha) != 32 || a.Size < 1 || a.Size > 192<<20 ||
			a.URL != "https://github.com/"+astaRepo+"/releases/download/"+rel.TagName+"/"+a.Name {
			return empty, errors.New("AstaPS 发布文件来源、大小或摘要异常")
		}
		return update.ProdRelease{Version: rel.TagName, Size: a.Size, SHA256: digest, AssetURL: a.URL}, nil
	}
	return empty, errors.New("上游没有对应的服务端 JAR")
}

func (l Layout) updateAsta(ctx context.Context, apply bool) (string, error) {
	checker := &update.Checker{Repo: astaRepo, Current: version.Version}
	local, e := l.activeJar()
	if e != nil {
		return "", e
	}
	rel, e := checker.LatestReleaseDetail(ctx)
	if e != nil {
		return "", fmt.Errorf("无法检查 AstaPS 更新，仍可使用本地版本。%w", e)
	}
	next, e := l.astaPackage(rel)
	if e != nil {
		return "", e
	}
	if versionCompare(next.Version, local.Version) <= 0 {
		return "已是当前系列最新版本 · " + local.Version, nil
	}
	if !apply {
		return fmt.Sprintf("AstaPS %s → %s · %.1f MiB，仅更新服务端", local.Version, next.Version, float64(next.Size)/(1<<20)), nil
	}
	return l.applyAsta(ctx, checker, local, next)
}

// A versioned JAR and an atomic release pointer let a failed update leave
// the previous version usable. Data and resource directories are never swapped.
func (l Layout) applyAsta(ctx context.Context, checker *update.Checker, old release, next update.ProdRelease) (string, error) {
	unlock, e := l.lock()
	if e != nil {
		return "", e
	}
	defer unlock()
	unchanged := func() bool {
		active, err := l.activeJar()
		return err == nil && active == old && l.current() == nil && !isFile(l.updateMarker()) && l.idle() == nil && !l.privateGameMayRun()
	}
	if !unchanged() || !digestMatches(l.jar(old.Version), old.SHA256) {
		return "", errors.New("游戏、服务端或当前版本已变更，未更新")
	}
	dest := l.jar(next.Version)
	if _, err := os.Lstat(dest); os.IsNotExist(err) {
		dir, err := os.MkdirTemp(l.ServerPath, ".jar-")
		if err != nil {
			return "", err
		}
		defer os.RemoveAll(dir)
		tmp, err := checker.DownloadProdRelease(ctx, next, dir, nil)
		if err != nil {
			return "", err
		}
		// A hard link publishes the verified complete file without replacing an
		// existing destination (including a file created while downloading).
		if err = os.Link(tmp, dest); err != nil {
			return "", fmt.Errorf("无法保存新的服务端文件，原版本未变更。%w", err)
		}
	}
	st, e := os.Lstat(dest)
	if e != nil || !st.Mode().IsRegular() || st.Size() != next.Size || !digestMatches(dest, next.SHA256) {
		return "", errors.New("本地候选 JAR 校验失败，未覆盖现有文件")
	}
	root := filepath.Join(l.Work, "Ops", "Backups")
	if e = os.MkdirAll(root, 0700); e != nil {
		return "", e
	}
	backup, e := os.MkdirTemp(root, "AstaPS-"+old.Version+"-")
	if e != nil {
		return "", e
	}
	for _, p := range []string{l.releasePath(), l.jar(old.Version), filepath.Join(l.ServerPath, "config.json")} {
		if e = copyChecked(p, filepath.Join(backup, filepath.Base(p))); e != nil {
			return "", fmt.Errorf("备份失败，原版本未变更。%w", e)
		}
	}
	for _, name := range []string{"data", "mongo-native"} {
		src := filepath.Join(l.ServerPath, name)
		if _, e = os.Stat(src); os.IsNotExist(e) && name == "mongo-native" {
			continue
		}
		if e = os.CopyFS(filepath.Join(backup, name), os.DirFS(src)); e != nil {
			return "", fmt.Errorf("存档备份失败，原版本未变更。%w", e)
		}
	}
	if ctx.Err() != nil || !unchanged() {
		return "", errors.New("本机状态变化，原版本未变更")
	}
	if e = saveJSON(l.releasePath(), release{Version: next.Version, SHA256: next.SHA256}); e != nil {
		return "", e
	}
	return "已更新至 " + next.Version + " · 备份 " + backup, nil
}
