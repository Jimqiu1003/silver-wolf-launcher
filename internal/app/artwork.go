package app

// 素材的会话层绑定（0.9.5 P3：Dashboard 大图 + 游戏库卡片）。
//
// 分工：图像由 internal/artwork 负责（磁盘文件 + 运行时生成的 SVG 占位图），
// 索引落在 launcher.db 的 artwork 表（internal/store/repo_artwork.go）。
// 这里只做三件事：把前端传来的字符串校验成参数、把「落文件 + 写索引」串成
// 一次操作、把失败翻成人话。
//
// 返回值统一是 (string, error)，与 Profiles 一致：成功消息直接给界面提示，
// 失败时前端拿到 error 自己展示。

import (
	"errors"
	"fmt"
	"strings"

	hsradapter "silver-wolf-launcher/internal/adapters/hsr"
	"silver-wolf-launcher/internal/artwork"
	"silver-wolf-launcher/internal/store"
	"silver-wolf-launcher/internal/uiview"
)

// Artwork 返回一个游戏的两张素材图。gameID 为空时取当前游戏。
//
// 不读数据库、只读磁盘：素材的真相在文件本身，库里的那一行是索引镜像。
// 这样「用户手动删了文件」会安静回退到内置图，而不是返回一个空路径。
func (l *Launcher) Artwork(gameID string) uiview.ArtworkView {
	id := currentGameID(gameID)

	hero, heroErr := artwork.Resolve(id, artwork.KindHero)
	card, cardErr := artwork.Resolve(id, artwork.KindCard)
	v := uiview.BuildArtwork(id, hero, card)

	// 失败的那一侧单独覆盖：BuildArtwork 只看到零值 Asset，
	// 说不出真实原因（目录不可写、文件读不出来）。
	if heroErr != nil {
		v.Hero = uiview.NewError[uiview.ArtworkImage]("Hero 素材不可用: " + heroErr.Error())
	}
	if cardErr != nil {
		v.Card = uiview.NewError[uiview.ArtworkImage]("卡片素材不可用: " + cardErr.Error())
	}
	return v
}

// SetArtwork 用一张本地图片替换内置图。
//
// 顺序刻意是「先确认能写索引，再动磁盘」：
//
//  1. 打开数据库 + 确认游戏已登记（artwork.game_id 有外键，未登记的游戏
//     会在写库时才报 FOREIGN KEY，那时文件已经落盘了）；
//  2. 导入文件（校验魔数、大小、原子替换）；
//  3. 写索引；失败则把刚落下的文件删掉。
//
// 宁可退回内置图，也不留下「文件在、索引没有」的半状态。
func (l *Launcher) SetArtwork(gameID, kind, srcPath string) (string, error) {
	id, k, err := artworkArgs(gameID, kind)
	if err != nil {
		return "", err
	}

	r, err := launcherStore()
	if err != nil {
		return "", err
	}
	if _, err := r.GetGame(id); err != nil {
		return "", fmt.Errorf("未登记的游戏 %s，不能设置素材", id)
	}

	a, err := artwork.Import(id, k, srcPath)
	if err != nil {
		return "", err
	}

	if err := r.UpsertArtwork(store.Artwork{
		GameID:    id,
		Kind:      string(k),
		Path:      a.Path,
		Source:    a.Source,
		UpdatedAt: a.UpdatedAt,
	}); err != nil {
		_ = artwork.Reset(id, k)
		return "", fmt.Errorf("素材已写入本地但索引写入失败，已回滚: %w", err)
	}
	return "已更换" + kindLabel(k) + "素材", nil
}

// ResetArtwork 删除用户图，回到内置占位图。
//
// 先删文件再删索引：Resolve 以磁盘为准，文件删掉之后界面立刻就是默认图；
// 索引删不掉（库打不开）不影响这个结果，所以那种情况不报错。
func (l *Launcher) ResetArtwork(gameID, kind string) (string, error) {
	id, k, err := artworkArgs(gameID, kind)
	if err != nil {
		return "", err
	}

	if err := artwork.Reset(id, k); err != nil {
		return "", err
	}
	if r, err := launcherStore(); err == nil {
		if err := r.DeleteArtwork(id, string(k)); err != nil && !errors.Is(err, store.ErrNotFound) {
			return "", err
		}
	}
	return "已恢复默认" + kindLabel(k) + "素材", nil
}

// currentGameID 归一 gameID：前端不传时用当前游戏。
//
// 只做这一层兜底，不校验字符合法性——那件事在 internal/artwork 里，
// 而且必须和「会变成文件名」这个前提绑在一起判断。
func currentGameID(gameID string) string {
	if id := strings.TrimSpace(gameID); id != "" {
		return id
	}
	return hsradapter.GameID
}

func artworkArgs(gameID, kind string) (string, artwork.Kind, error) {
	k, err := artwork.ParseKind(kind)
	if err != nil {
		return "", "", err
	}
	return currentGameID(gameID), k, nil
}

func kindLabel(k artwork.Kind) string {
	if k == artwork.KindCard {
		return "卡片"
	}
	return "Hero"
}

// Posters 列出本机海报，不发生网络请求或写磁盘操作。
func (l *Launcher) Posters(gameID string) ([]artwork.Poster, error) {
	return artwork.Posters(currentGameID(gameID))
}
