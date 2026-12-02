package uiview

import "silver-wolf-launcher/internal/artwork"

// 素材视图（0.9.5 P3：Dashboard Hero + 游戏库卡片）。
//
// 这里对 Field 的用法是硬要求：**内置图生成失败必须是 Error 态**。
// 把空 URI 交给 <img> 的结果是一枚破图图标，用户读到的是「程序坏了」；
// 而 Error 态能让界面写出「图表没出来，原因是 X」。
// 四态存在的理由，见 field.go 开头。

// ArtworkImage 是一张可直接渲染的图。
type ArtworkImage struct {
	// URI 是 data: URI，直接进 <img src>，不需要额外协议挂载。
	URI    string `json:"uri"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
	// IsDefault 为真表示这是内置占位图（不是用户上传的替换图）。
	// 界面据此显示「使用默认图 / 更换」的不同措辞。
	IsDefault bool `json:"isDefault"`
}

// ArtworkView 是一个游戏的两张图。
type ArtworkView struct {
	GameID string              `json:"gameId"`
	Hero   Field[ArtworkImage] `json:"hero"`
	Card   Field[ArtworkImage] `json:"card"`
}

// ArtworkField 把一次解析结果落成四态字段。
//
// 两条失败路径都要显式变成 Error，不能被当成「有个空值的 OK」：
//   - 解析本身失败（目录不可写、图片读不出来）
//   - 解析成功却没有图像数据（不该发生，但真发生时必须是错误而不是空 URI）
func ArtworkField(a artwork.Asset, err error) Field[ArtworkImage] {
	switch {
	case err != nil:
		return NewError[ArtworkImage]("素材不可用: " + err.Error())
	case a.DataURI == "":
		return NewError[ArtworkImage]("素材不可用：没有图像数据")
	}
	return NewOK(ArtworkImage{
		URI:    a.DataURI,
		Width:  a.Width,
		Height: a.Height,
		// 只要不是用户图就算内置图：未知来源保守地当占位图，
		// 免得界面把一张来路不明的图标成「我的图」。
		IsDefault: a.Source != artwork.SourceUser,
	})
}

// BuildArtwork 构造一个游戏的两张图。
//
// Asset 允许是零值：零值的 DataURI 为空，对应的一侧会是 Error 态，
// 调用方（app 层）据此不必自己判空。
func BuildArtwork(gameID string, hero, card artwork.Asset) ArtworkView {
	return ArtworkView{
		GameID: gameID,
		Hero:   ArtworkField(hero, nil),
		Card:   ArtworkField(card, nil),
	}
}
