package gamelab

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

const mongoVersion = "7.0.50"
const mongoSHA = "5c30caec2fa0ab9fe6750096da373d58f7a276353eead0440155b67d55182965"

type release struct {
	Version string `json:"version"`
	SHA256  string `json:"sha256"`
}

func (l Layout) mongoData() string { return filepath.Join(l.ServerPath, "mongo-native") }
func (l Layout) mongoExe() string {
	return filepath.Join(l.Root, "Tools", "MongoDB", mongoVersion, "bin", "mongod.exe")
}
func (l Layout) jar(ver string) string { return filepath.Join(l.ServerPath, "grasscutter-"+ver+".jar") }
func (l Layout) releasePath() string   { return filepath.Join(l.ServerPath, "silverwolf-release.json") }

func (l Layout) activeJar() (release, error) {
	var r release
	b, err := readSmall(l.releasePath(), 4096)
	if err != nil || json.Unmarshal(b, &r) != nil || !clientNumber.MatchString(r.Version) || !strings.HasPrefix(r.Version, l.Line+".") {
		return r, errors.New("无法确认当前 AstaPS 发布版本")
	}
	if sum, err := hex.DecodeString(r.SHA256); err != nil || len(sum) != sha256.Size || !isFile(l.jar(r.Version)) {
		return r, errors.New("服务端 JAR 或校验信息不完整")
	}
	return r, nil
}

func digestMatches(path, sha string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	h := sha256.New()
	if _, err = io.Copy(h, f); err != nil {
		return false
	}
	return strings.EqualFold(sha, hex.EncodeToString(h.Sum(nil)))
}

// Prefer a locally installed JDK 21, without changing PATH or selecting a
// java.exe from a server checkout or the launcher's working directory.
func (l Layout) java() string {
	dirs := []string{filepath.Join(l.Root, "Tools", "Java", "21")}
	if base := os.Getenv("ProgramFiles"); filepath.IsAbs(base) {
		list, _ := filepath.Glob(filepath.Join(base, "Eclipse Adoptium", "jdk-21*"))
		for i := len(list) - 1; i >= 0; i-- {
			dirs = append(dirs, list[i])
		}
	}
	dirs = append(dirs, os.Getenv("JAVA_HOME"))
	for _, dir := range dirs {
		exe := filepath.Join(dir, "bin", "java.exe")
		if filepath.IsAbs(dir) && isFile(exe) {
			return exe
		}
	}
	return ""
}

func loopback(port int) string { return "127.0.0.1:" + strconv.Itoa(port) }

type binding struct {
	BindAddress, AccessAddress string
	BindPort, AccessPort       int
}

func (b binding) valid(port int) bool {
	return b.BindAddress == "127.0.0.1" && b.BindPort == port && b.AccessAddress == "127.0.0.1" && (b.AccessPort == 0 || b.AccessPort == port)
}

type dbTarget struct{ ConnectionURI, Collection string }

func checkAstaConfig(b []byte) error {
	var c struct {
		DatabaseInfo struct{ Server, Game dbTarget }
		Server       struct {
			RunMode string
			HTTP    struct {
				binding
				WebConsole struct{ Enabled *bool }
			}
			Game binding
		}
	}
	if json.Unmarshal(b, &c) != nil || c.Server.RunMode != "HYBRID" ||
		!c.Server.HTTP.valid(8088) || !c.Server.Game.valid(22101) {
		return errors.New("AstaPS 配置异常，要求 HTTP 和游戏服务仅监听 127.0.0.1 的 8088 和 22101")
	}
	if enabled := c.Server.HTTP.WebConsole.Enabled; enabled == nil || *enabled {
		return errors.New("原生实例要求关闭 AstaPS Web 控制台")
	}
	want := dbTarget{"mongodb://" + loopback(mongoPort), "grasscutter"}
	if c.DatabaseInfo.Game != want || c.DatabaseInfo.Server != want {
		return errors.New("数据库未指向银狼独立的本机存档，请核对 config.json")
	}
	return nil
}

func (l Layout) genshinPlan() ([]command, error) {
	r, err := l.activeJar()
	if err != nil {
		return nil, err
	}
	data, err := readSmall(filepath.Join(l.ServerPath, "config.json"), 1<<20)
	if err != nil {
		return nil, errors.New("缺少 AstaPS config.json")
	}
	if err = checkAstaConfig(data); err != nil {
		return nil, err
	}
	for _, dir := range []string{"resources/BinOutput", "resources/ExcelBinOutput", "data"} {
		if !isDir(filepath.Join(l.ServerPath, dir)) {
			return nil, fmt.Errorf("缺少 AstaPS 资源目录 %s", dir)
		}
	}
	java := l.java()
	if java == "" {
		return nil, errors.New("未找到 Java 21，请检查本机 JDK 或 JAVA_HOME")
	}
	if !isFile(l.mongoExe()) {
		return nil, errors.New("缺少原生 MongoDB " + mongoVersion)
	}
	if !isFile(filepath.Join(l.mongoData(), "WiredTiger")) {
		return nil, errors.New("请先导入原神存档副本")
	}
	source := filepath.Join(l.Work, "mongodb-data")
	if sameFile(l.mongoData(), source) || sameFile(filepath.Join(l.mongoData(), "WiredTiger"), filepath.Join(source, "WiredTiger")) {
		return nil, errors.New("原生数据库不能直接使用原始存档")
	}
	for _, alt := range l.Editions() {
		if alt.Channel != l.Channel && (sameFile(l.mongoData(), alt.mongoData()) || sameFile(l.ServerPath, alt.ServerPath)) {
			return nil, errors.New("不同版本不能共享同一数据库或服务端目录")
		}
	}
	args := []string{"-Xms1G", "-Xmx4G", "-Djava.awt.headless=true", "-Dfile.encoding=UTF-8", "-Dstdout.encoding=UTF-8", "-Dstderr.encoding=UTF-8"}
	if file := filepath.Join(l.ServerPath, "logback.xml"); isFile(file) {
		args = append(args, "-Dlogback.configurationFile="+file)
	}
	args = append(args, "-jar", l.jar(r.Version))
	return []command{
		{"MongoDB", l.mongoExe(), l.ServerPath, []string{"--dbpath", l.mongoData(), "--bind_ip", "127.0.0.1", "--port", strconv.Itoa(mongoPort), "--wiredTigerCacheSizeGB", "0.5", "--quiet"}},
		{"AstaPS", java, l.ServerPath, args},
	}, nil
}

// Hash large binaries only at launch, never on a UI polling tick.
func (l Layout) verifyPlan(plans []command) error {
	if l.Key != Genshin {
		return nil
	}
	r, e := l.activeJar()
	if e != nil {
		return e
	}
	if len(plans) != 2 || len(plans[1].args) == 0 || plans[1].args[len(plans[1].args)-1] != l.jar(r.Version) ||
		!digestMatches(l.jar(r.Version), r.SHA256) || !digestMatches(l.mongoExe(), mongoSHA) {
		return errors.New("服务端 JAR 或 MongoDB 校验不通过，未启动")
	}
	return nil
}

var ceciliaTag = regexp.MustCompile(`(?m)^\s*\.tag\s*=\s*"(CN(?:PROD|Beta)Win[0-9.]+)"`)

func (l Layout) ceciliaVersion() string {
	cfg, err := readSmall(filepath.Join(l.ServerPath, "defaults", "cecilia.zon"), 1<<20)
	if err != nil {
		return ""
	}
	tag := ceciliaTag.FindSubmatch(cfg)
	if tag == nil {
		return ""
	}
	return string(tag[1])
}
func (l Layout) ceciliaPlan() ([]command, error) {
	exe := l.binary("cecilia.exe")
	if !isFile(exe) {
		return nil, errors.New("未找到已构建的 Cecilia")
	}
	want := "CNPRODWin" + l.Line + ".0"
	if l.Channel == "local" {
		want = "CNBetaWin" + l.Line
	}
	if l.ceciliaVersion() != want {
		return nil, errors.New("Cecilia 默认版本不符合所选客户端 " + want)
	}
	// Pin the reviewed channel config, not an override left by another checkout.
	args := []string{"serve", "--http-listen-address=" + loopback(12401), "--gate-listen-address=" + loopback(20501),
		"--public-url-prefix=http://" + loopback(12401), "--storage-path=cecilia-storage", "--config-path=defaults/cecilia.zon"}
	return []command{{"Cecilia", exe, l.ServerPath, args}}, nil
}
