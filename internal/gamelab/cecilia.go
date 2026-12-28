package gamelab

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

var (
	saveName = regexp.MustCompile(`^([0-9]{1,20})\.bin$`)
	roleName = regexp.MustCompile(`\.role\s*=\s*\.\{\s*\.avatar\s*=\s*"(Wise|Belle)"`)
	// Restrict matches to the typed structures in Cecilia's print-player output.
	// In particular, lineup avatars and sub-properties are not inventory entries.
	avatarEntry = regexp.MustCompile(`\.\{\s*\.name\s*=\s*"([^"\\\r\n]{1,128})",\s*\.level\s*=\s*([0-9]{1,3}),\s*\.rank\s*=`)
	weaponEntry = regexp.MustCompile(`\.\{\s*\.name\s*=\s*"([^"\\\r\n]{1,128})",\s*\.refine\s*=\s*([0-9]{1,3})`)
	gearEntry   = regexp.MustCompile(`\.id\s*=\s*\.\{\s*\.name\s*=\s*"([^"\\\r\n]{1,128})",\s*\.rarity\s*=\s*\.([a-zA-Z])\b`)
)

func ceciliaSummary(uid string, b []byte) (Player, error) {
	p := Player{UID: uid}
	role := roleName.FindSubmatch(b)
	if role == nil {
		return p, errors.New("无法识别 Cecilia 存档格式")
	}
	p.Name = string(role[1])
	for _, part := range []struct {
		re           *regexp.Regexp
		kind, detail string
	}{{avatarEntry, "代理人", " · Lv. "}, {weaponEntry, "音擎", " · 精炼 "}, {gearEntry, "驱动盘", " · "}} {
		counts := map[string]int{}
		matches := part.re.FindAllSubmatch(b, 20001)
		if len(matches) > 20000 {
			return Player{}, errors.New("存档条目过多")
		}
		for _, m := range matches {
			counts[string(m[1])+part.detail+strings.ToUpper(string(m[2]))]++
		}
		names := make([]string, 0, len(counts))
		for name := range counts {
			names = append(names, name)
		}
		slices.Sort(names)
		for _, name := range names {
			p.Items = append(p.Items, Item{Kind: part.kind, Name: name, Count: strconv.Itoa(counts[name])})
		}
	}
	return p, nil
}

// Use the server's own read-only exporter for numeric player files. Never read
// the SDK credential store or pass its contents to the desktop.
func (l Layout) ceciliaPlayers() ([]Player, error) {
	if _, err := l.ceciliaPlan(); err != nil {
		return nil, err
	}
	dir := filepath.Join(l.ServerPath, "cecilia-storage", "players")
	out := []Player{}
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return out, nil
	}
	if err != nil || len(entries) > 512 {
		return nil, errors.New("存档目录不可读或数量超过上限")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	temp, err := os.MkdirTemp("", "silver-wolf-cecilia-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(temp)
	for _, entry := range entries {
		m := saveName.FindStringSubmatch(entry.Name())
		if m == nil || !entry.Type().IsRegular() {
			continue
		}
		src := filepath.Join(dir, entry.Name())
		info, e := entry.Info()
		if e != nil || info.Size() > 16<<20 {
			return nil, errors.New("玩家存档大小异常")
		}
		dst := filepath.Join(temp, m[1]+".zon")
		if _, e = tool(ctx, l.ServerPath, l.binary("cecilia.exe"), "print-player", src, "--output="+dst); e != nil {
			return nil, errors.New("Cecilia 未能导出存档，请在保存结束后重试")
		}
		latest, e := os.Stat(src)
		if e != nil || !os.SameFile(info, latest) || !info.ModTime().Equal(latest.ModTime()) || latest.Size() != info.Size() {
			return nil, errors.New("存档已变化，请刷新")
		}
		b, e := readSmall(dst, 16<<20)
		if e != nil {
			return nil, errors.New("无法读取存档摘要")
		}
		p, e := ceciliaSummary(m[1], b)
		if e != nil {
			return nil, e
		}
		out = append(out, p)
	}
	return out, l.current()
}
