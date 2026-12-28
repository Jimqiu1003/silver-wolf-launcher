package gamelab

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

type accountRow struct {
	ID       string `bson:"_id"`
	Username string `bson:"username"`
}
type playerRow struct {
	ID         int            `bson:"_id"`
	Account    string         `bson:"accountId"`
	Properties map[string]int `bson:"properties"`
}
type groupedItem struct {
	Key struct {
		Owner int `bson:"owner"`
		Item  int `bson:"item"`
	} `bson:"_id"`
	Count int64 `bson:"count"`
}

func readRows[T any](ctx context.Context, c *mongo.Collection, projection bson.M) ([]T, error) {
	cur, err := c.Find(ctx, bson.D{}, options.Find().SetSort(bson.D{{Key: "_id", Value: 1}}).SetProjection(projection).SetLimit(513))
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)
	var rows []T
	if err = cur.All(ctx, &rows); err != nil {
		return nil, err
	}
	if len(rows) > 512 {
		return nil, errors.New("本地存档数量超过上限")
	}
	return rows, nil
}

func (l Layout) genshinPlayers() ([]Player, error) {
	r, err := l.readRun()
	if err != nil || r.Phase != "ready" || l.requested(r) {
		return nil, errors.New("启动原神服务端后可读取本地账号和背包")
	}
	cli, err := l.database(r)
	if err != nil {
		return nil, err
	}
	defer cli.Disconnect(context.Background())
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	db := cli.Database("grasscutter")
	// Inclusion-only projections. Login credentials never leave MongoDB.
	accounts, err := readRows[accountRow](ctx, db.Collection("accounts"), bson.M{"username": 1})
	if err != nil {
		return nil, errors.New("无法读取本地账号摘要")
	}
	rows, err := readRows[playerRow](ctx, db.Collection("players"), bson.M{"accountId": 1, "properties.10013": 1})
	if err != nil {
		return nil, errors.New("无法读取本地角色摘要")
	}
	players := make([]Player, 0, len(rows))
	names := map[string]string{}
	linked := map[string]bool{}
	owner := map[int]int{}
	ids := make([]int, 0, len(rows))
	for _, a := range accounts {
		names[a.ID] = a.Username
	}
	for _, p := range rows {
		info := Player{UID: strconv.Itoa(p.ID), Name: names[p.Account]}
		if level := p.Properties["10013"]; level > 0 {
			info.Level = strconv.Itoa(level)
		}
		linked[p.Account] = true
		owner[p.ID] = len(players)
		ids = append(ids, p.ID)
		players = append(players, info)
	}
	for _, a := range accounts {
		if !linked[a.ID] {
			players = append(players, Player{Name: a.Username})
		}
	}
	if len(ids) == 0 {
		return players, nil
	}
	// One aggregate for all owners; never fetch inventory documents or make
	// a round trip for each individual item.
	pipe := mongo.Pipeline{
		{{Key: "$match", Value: bson.M{"ownerId": bson.M{"$in": ids}, "count": bson.M{"$gt": 0}}}},
		{{Key: "$group", Value: bson.M{"_id": bson.M{"owner": "$ownerId", "item": "$itemId"}, "count": bson.M{"$sum": "$count"}}}},
		{{Key: "$sort", Value: bson.D{{Key: "_id.owner", Value: 1}, {Key: "_id.item", Value: 1}}}},
		{{Key: "$limit", Value: 50001}},
	}
	cur, err := db.Collection("items").Aggregate(ctx, pipe)
	if err != nil {
		return nil, errors.New("无法汇总背包")
	}
	defer cur.Close(ctx)
	var groups []groupedItem
	if err = cur.All(ctx, &groups); err != nil {
		return nil, errors.New("无法读取背包摘要")
	}
	if len(groups) > 50000 {
		return nil, errors.New("背包条目超过读取上限")
	}
	var labels map[int]string
	if len(groups) > 0 {
		labels = l.itemLabels()
	}
	for _, group := range groups {
		i, ok := owner[group.Key.Owner]
		if !ok {
			continue
		}
		p := &players[i]
		p.Items = append(p.Items, Item{ID: strconv.Itoa(group.Key.Item), Count: strconv.FormatInt(group.Count, 10), Name: labels[group.Key.Item]})
	}
	current, e := l.readRun()
	if e != nil || current.Nonce != r.Nonce || current.Phase != "ready" {
		return nil, errors.New("读取期间服务端会话已切换，请刷新")
	}
	return players, nil
}

// Use optional, local ID lists. AstaPS text keys can differ between the
// resource dump and its translations, even within one client version.
// Never guess a name from nearby text keys or fetch a list on game startup.
var itemCache struct {
	sync.Mutex
	key   string
	names map[int]string
}

func (l Layout) itemLabels() map[int]string {
	root := filepath.Join(l.Work, "Ops", "ItemNames", "zh-cn")
	paths := []string{filepath.Join(root, "Item.txt"), filepath.Join(root, "Weapon.txt"), filepath.Join(root, "Artifact.txt")}
	key := root
	for _, p := range paths {
		if info, e := os.Stat(p); e == nil {
			key += "|" + strconv.FormatInt(info.ModTime().UnixNano(), 10) + "-" + strconv.FormatInt(info.Size(), 10)
		} else {
			key += "|-"
		}
	}
	itemCache.Lock()
	defer itemCache.Unlock()
	if itemCache.key == key {
		return itemCache.names
	}
	names := map[int]string{}
	for _, path := range paths {
		b, e := readSmall(path, 2<<20)
		if e != nil || !utf8.Valid(b) {
			continue
		}
		for line := range strings.Lines(strings.TrimPrefix(string(b), "\ufeff")) {
			code, name, ok := strings.Cut(line, ":")
			if !ok {
				continue
			}
			id, err := strconv.Atoi(strings.TrimSpace(code))
			name = strings.TrimSpace(name)
			if err != nil || id <= 0 || name == "" || len(name) > 256 || strings.HasPrefix(name, "[N/A]") {
				continue
			}
			if other, found := names[id]; found && other != name {
				names[id] = ""
				continue
			}
			names[id] = name
		}
	}
	itemCache.key, itemCache.names = key, names
	return names
}
