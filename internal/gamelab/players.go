package gamelab

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
)

type Player struct {
	Name  string `json:"name"`
	UID   string `json:"uid"`
	Level string `json:"level"`
	Items []Item `json:"items"`
}
type Item struct {
	ID    string `json:"id"`
	Count string `json:"count"`
	Name  string `json:"name,omitempty"`
	Kind  string `json:"kind,omitempty"`
}

var playerID = regexp.MustCompile(`\.player_id\s*=\s*([0-9]+)\b`)
var level = regexp.MustCompile(`\.level\s*=\s*([0-9]+)\b`)
var normalItems = regexp.MustCompile(`\.normal_items\s*=\s*\.\{`)
var item = regexp.MustCompile(`\.\{\s*\.id\s*=\s*([0-9]+)\s*(?:,\s*\.count\s*=\s*([0-9]+))?\s*,?\s*\}`)

func inventory(b []byte) []Item {
	loc := normalItems.FindIndex(b)
	if loc == nil {
		return nil
	}
	b = b[loc[1]:]
	var result []Item
	for len(b) > 0 {
		for len(b) > 0 && (b[0] == ' ' || b[0] == '\n' || b[0] == '\r' || b[0] == '\t' || b[0] == ',') {
			b = b[1:]
		}
		if len(b) == 0 || b[0] == '}' {
			break
		}
		m := item.FindSubmatchIndex(b)
		if m == nil || m[0] != 0 {
			return nil
		}
		count := "1"
		if m[4] >= 0 {
			count = string(b[m[4]:m[5]])
		}
		result = append(result, Item{ID: string(b[m[2]:m[3]]), Count: count})
		b = b[m[1]:]
	}
	return result
}

// Only read account links and numeric player directories. No credential files.
func (l Layout) Players() ([]Player, error) {
	if err := l.current(); err != nil {
		return nil, err
	}
	switch l.Key {
	case Genshin:
		return l.genshinPlayers()
	case ZZZ:
		return l.ceciliaPlayers()
	}
	if l.Key != WuWa || !isDir(l.ServerPath) {
		return nil, errors.New("无法定位存档")
	}
	state := filepath.Join(l.ServerPath, "state")
	links := filepath.Join(state, "account", "link")
	out := []Player{}
	entries, e := os.ReadDir(links)
	if os.IsNotExist(e) {
		return out, nil
	}
	if e != nil {
		return nil, errors.New("无法读取账号目录")
	}
	if len(entries) > 512 {
		return nil, errors.New("本地账号数量超过读取上限")
	}
	for _, entry := range entries {
		if !entry.Type().IsRegular() {
			continue
		}
		data, e := readSmall(filepath.Join(links, entry.Name()), 4096)
		m := playerID.FindSubmatch(data)
		if e != nil || m == nil {
			return nil, errors.New("账号映射不可读，请稍后刷新")
		}
		p := Player{Name: entry.Name(), UID: string(m[1])}
		dir := filepath.Join(state, "player", p.UID)
		basic, _ := readSmall(filepath.Join(dir, "basic_info"), 65536)
		if m := level.FindSubmatch(basic); m != nil {
			p.Level = string(m[1])
		}
		items, _ := readSmall(filepath.Join(dir, "inventory_info"), 1<<20)
		p.Items = inventory(items)
		out = append(out, p)
	}
	return out, nil
}
