package uiview

import (
	"errors"
	"strings"
	"testing"

	"silver-wolf-launcher/internal/artwork"
)

// 内置图必须有 URI 且标成默认图。
func TestBuildArtworkBuiltin(t *testing.T) {
	hero, err := artwork.Builtin("hsr", artwork.KindHero)
	if err != nil {
		t.Fatal(err)
	}
	card, err := artwork.Builtin("hsr", artwork.KindCard)
	if err != nil {
		t.Fatal(err)
	}

	v := BuildArtwork("hsr", hero, card)
	if v.GameID != "hsr" {
		t.Fatalf("GameID 应回填，实际 %q", v.GameID)
	}
	for name, f := range map[string]Field[ArtworkImage]{"hero": v.Hero, "card": v.Card} {
		if !f.IsUsable() {
			t.Fatalf("%s 应可用: %s", name, f.Message)
		}
		if !strings.HasPrefix(f.Value.URI, "data:image/") {
			t.Fatalf("%s 的 URI 不是 data URI: %.30s", name, f.Value.URI)
		}
		if !f.Value.IsDefault {
			t.Fatalf("%s 是内置图，IsDefault 应为 true", name)
		}
		if f.Value.Width <= 0 || f.Value.Height <= 0 {
			t.Fatalf("%s 尺寸应已知: %dx%d", name, f.Value.Width, f.Value.Height)
		}
	}
}

// 用户图不能被标成默认图，界面据此显示「更换 / 恢复默认」。
func TestBuildArtworkUserImage(t *testing.T) {
	hero := artwork.Asset{
		GameID: "hsr", Kind: artwork.KindHero, Source: artwork.SourceUser,
		Path: `C:\art\hsr-hero.png`, DataURI: "data:image/png;base64,AAAA",
		Width: 16, Height: 9,
	}
	v := BuildArtwork("hsr", hero, artwork.Asset{})
	if v.Hero.Value.IsDefault {
		t.Fatal("用户图不该被标成默认图")
	}
}

// 硬要求：内置图生成失败必须是 Error 态，不能返回空 URI。
//
// 空 URI 进 <img src> 的结果是一枚破图图标，界面无法解释原因。
func TestBuildArtworkEmptyAssetIsError(t *testing.T) {
	v := BuildArtwork("hsr", artwork.Asset{}, artwork.Asset{})
	for name, f := range map[string]Field[ArtworkImage]{"hero": v.Hero, "card": v.Card} {
		if f.State != Error {
			t.Fatalf("%s 应为 Error 态，实际 %s", name, f.State)
		}
		if f.Value.URI != "" {
			t.Fatalf("%s 不该带 URI: %q", name, f.Value.URI)
		}
		if f.Message == "" {
			t.Fatalf("%s 的 Error 态必须带原因", name)
		}
		if f.IsUsable() {
			t.Fatalf("%s 的 Error 态不该被当成可用值", name)
		}
	}
}

// 解析失败同样落成 Error 态，且原文进 Message（排障要看得到原因）。
func TestArtworkFieldKeepsReason(t *testing.T) {
	f := ArtworkField(artwork.Asset{}, errors.New("素材目录不可写"))
	if f.State != Error {
		t.Fatalf("应为 Error 态，实际 %s", f.State)
	}
	if !strings.Contains(f.Message, "素材目录不可写") {
		t.Fatalf("Message 应带原始原因，实际 %q", f.Message)
	}
}
