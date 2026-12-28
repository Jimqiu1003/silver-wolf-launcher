package gamelab

import (
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"

	"silver-wolf-launcher/internal/xxmi"
)

func (l Layout) wuwaQuality() string {
	if l.Channel == "global" {
		return "-krqlv=hd"
	}
	return "-krqlv=uhd"
}

func wuwaEntryMatches(custom, entry string) bool {
	for _, suffix := range []string{"", " -krqlv=hd", " -krqlv=uhd"} {
		if strings.HasSuffix(custom, suffix) && targetsEntry(strings.TrimSuffix(custom, suffix), entry) {
			return true
		}
	}
	return false
}

func (l Layout) plainCommand() (*exec.Cmd, error) {
	if l.Entry == "" {
		return nil, errors.New("该版本需通过已配置的 XXMI 私服预设启动")
	}
	entry := filepath.Join(l.Client, l.Entry)
	if !isFile(entry) {
		return nil, fmt.Errorf("未找到本地私服入口 %s", filepath.Base(entry))
	}
	var args []string
	if l.Key == WuWa {
		args = []string{l.wuwaQuality()}
	}
	cmd := exec.Command(entry, args...)
	cmd.Dir = filepath.Dir(entry)
	return cmd, nil
}

func targetsEntry(custom, entry string) bool {
	return strings.EqualFold(custom, entry) || strings.EqualFold(custom, `"`+entry+`"`)
}

// Only invoke XXMI via its regular importer switch. These checks do not run
// user commands, edit the XXMI configuration or touch the client installation.
func (l Layout) checkProfile(cfg xxmi.Resolved) error {
	imp := cfg.Profile
	custom := strings.TrimSpace(imp.Custom)
	entry := filepath.Join(l.Client, l.Entry)
	if l.Key == WuWa {
		if imp.Launch != "CUSTOM" || !wuwaEntryMatches(custom, entry) {
			return errors.New("须在 XXMI 将自定义启动指向当前私服入口，避免误启官服")
		}
		return nil
	}
	if imp.PostEnabled || (imp.UseOptions && strings.TrimSpace(imp.Options) != "") {
		return errors.New("当前预设包含其他启动参数或后续命令，请在 XXMI 核对")
	}
	if imp.PreEnabled {
		// An old GameLab hook starts a second service (or Docker). Only allow
		// native-aware hooks. Users without legacy hooks need no extra scripts.
		path := filepath.Join(l.Root, l.Key+"-prelaunch.cmd")
		script, err := readSmall(filepath.Join(l.Root, l.Key+"-prelaunch.ps1"), 64<<10)
		guard := "if ($env:SILVER_WOLF_READY -eq '" + l.Key + "-" + l.Channel + "') { exit 0 }"
		if err != nil || !targetsEntry(strings.TrimSpace(imp.PreLaunch), path) || !isFile(path) ||
			!strings.HasPrefix(strings.TrimPrefix(string(script), "\ufeff"), guard+"\r\n") {
			return errors.New("旧版启动前命令可能重复启动服务，请在 XXMI 中停用此预启动命令")
		}
	}
	switch l.Key {
	case Genshin:
		if l.Channel != "local" || imp.Game != "GENSHIN_IMPACT" || imp.Launch != "DIRECT" || custom != "" ||
			!imp.ExtraEnabled || !sameFile(strings.Trim(strings.TrimSpace(imp.Extra), `"`), filepath.Join(l.Work, "patch", "astaps-patch.dll")) {
			return errors.New("未识别与当前 AstaPS 客户端配套的 GIMI 私服预设，已阻止直接启动官服")
		}
	case ZZZ:
		if imp.Game != "ZENLESS_ZONE_ZERO" || imp.Launch != "CUSTOM" || imp.ExtraEnabled || !isFile(entry) ||
			(!targetsEntry(custom, entry) && !legacyCecilia(custom, entry)) {
			return errors.New("ZZMI 预设未指向当前目录的 Cecilia 私服入口")
		}
	default:
		return errors.New("未知的导入器")
	}
	return nil
}

// Match the existing GameLab profile literally, including its working
// directory. Do not accept appended arguments or interpret shell syntax.
func legacyCecilia(custom, entry string) bool {
	if strings.ContainsAny(entry, "'\"$`%&|<>^\r\n") {
		return false
	}
	return strings.EqualFold(custom, fmt.Sprintf(`powershell.exe -NoProfile -Command "Start-Process -FilePath '%s' -WorkingDirectory '%s' -Verb RunAs -ErrorAction Stop"`, entry, filepath.Dir(entry)))
}
