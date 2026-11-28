// Package hsr 提供崩坏：星穹铁道客户端与服务端的只读探测能力。
package hsr

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// ClientVersion 从客户端 config.ini 读取 game_version。
// 该文件由 miHoYo Launcher 维护，本项目只读。
func ClientVersion(gameDir string) (string, error) {
	ini := filepath.Join(gameDir, "config.ini")
	f, err := os.Open(ini)
	if err != nil {
		return "", fmt.Errorf("读取 %s 失败: %w", ini, err)
	}
	defer f.Close()

	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, ";") || strings.HasPrefix(line, "[") {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		if strings.EqualFold(strings.TrimSpace(key), "game_version") {
			return strings.TrimSpace(value), nil
		}
	}
	if err := sc.Err(); err != nil {
		return "", err
	}
	return "", errors.New("config.ini 里没有 game_version")
}

// Major 取版本号的前两段，例如 "4.7.0" -> "4.7"。
func Major(version string) string {
	parts := strings.Split(strings.TrimSpace(version), ".")
	if len(parts) < 2 {
		return strings.TrimSpace(version)
	}
	return parts[0] + "." + parts[1]
}

// Compatible 判断客户端版本与服务端声称的版本是否同线。
// 服务端版本可能形如 "4.7.0"、"4.7.51"；只比较主次号。
func Compatible(clientVersion, serverVersion string) bool {
	c, s := Major(clientVersion), Major(serverVersion)
	if c == "" || s == "" {
		return false
	}
	return c == s
}
