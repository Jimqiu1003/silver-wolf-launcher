// 银狼 · Silver Wolf Launcher 桌面入口。
//
// 同一个可执行文件有两种运行方式：
//
//	silverwolf.exe              打开界面
//	silverwolf.exe --private    无界面跑一次私服会话（由界面拉起，也会被提权再拉起一次）
//
// 之所以让 GUI 通过自身子进程跑会话，而不是在 Wails 进程里直接跑：会话需要管理员
// 权限，提权只能来自新进程；把同一份逻辑放在 --private 分支里，就不必再依赖一个
// 额外的命令行二进制。
package main

import (
	"embed"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"

	"github.com/wailsapp/wails/v3/pkg/application"

	"silver-wolf-launcher/internal/app"
	"silver-wolf-launcher/internal/config"
	"silver-wolf-launcher/internal/platform/win"
	"silver-wolf-launcher/internal/session"
)

// frontend/dist 由 `npm run build` 生成。仓库里只保留一个占位文件，
// 让没有构建前端的情况下 `go build` 仍然可用（运行时退化为提示页）。
//
//go:embed all:frontend/dist
var assets embed.FS

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "--apply-update":
			runApplyUpdate(os.Args[2:])
			return
		case "--rollback":
			runRollback(os.Args[2:])
			return
		case "--private":
			os.Exit(runPrivate())
		case "--official":
			os.Exit(runOfficial())
		default:
			// 未知参数不能静默落到「打开界面」：那样一个拼错的开关会
			// 变成一个正常运行的窗口，没有任何提示，极难排查。
			fmt.Fprintf(os.Stderr, "未知参数：%s\n\n", os.Args[1])
			printUsage()
			os.Exit(2)
		}
	}
	// 上次更新若中断（替换到一半、或新版本没确认启动），在这里处置。
	// 判定依据是「当前 exe 是哪一版」，见 win.CommitOnStart。
	if dir, err := win.DirOfExe(); err == nil {
		if msg, err := win.CommitOnStart(dir); err != nil {
			log.Printf("更新状态检查失败: %v", err)
		} else if msg != "" {
			log.Print(msg)
		}
	}

	if err := runGUI(); err != nil {
		log.Fatal(err)
	}
}

func printUsage() {
	fmt.Fprint(os.Stderr, `用法：
  SilverWolf.exe                          打开界面
  SilverWolf.exe --private                无界面跑一次私服会话
  SilverWolf.exe --official               无界面跑一次官方服会话
  SilverWolf.exe --apply-update <新exe> <目标exe> <父PID>   应用更新（由更新流程调用）
  SilverWolf.exe --rollback <目标exe> <父PID>              回退上一版
`)
}

// runOfficial 以会话进程形式跑官方模式，返回进程退出码。
//
// 与 --private 一样，界面通过拉起子进程来跑会话：会话要持有跨进程锁并写共享状态，
// 而界面本身不能持有锁（界面一关锁就没了，游戏还在跑却能再启动一次）。
func runOfficial() int {
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintln(os.Stderr, "读取配置失败:", err)
		return 1
	}
	if err := session.StartOfficial(session.OfficialOptions{Cfg: cfg, Out: io.Discard}); err != nil {
		fmt.Fprintln(os.Stderr, "官方模式失败:", err)
		return 1
	}
	return 0
}

// runPrivate 执行一次私服会话，返回进程退出码。
func runPrivate() int {
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintln(os.Stderr, "读取配置失败:", err)
		return 1
	}
	err = session.StartPrivate(session.PrivateOptions{Cfg: cfg, Out: io.Discard})
	if errors.Is(err, session.ErrRelaunching) {
		// 已把工作交给提权进程，本次正常退出。
		return 0
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "私服会话失败:", err)
		return 1
	}
	return 0
}

func runGUI() error {
	ui, err := fs.Sub(assets, "frontend/dist")
	if err != nil {
		return err
	}

	icon := []byte(nil)
	if exe, err := os.Executable(); err == nil {
		// 主题图是可选的：art/ 被 gitignore，缺了就退回纯色标题栏。
		icon, _ = os.ReadFile(filepath.Join(filepath.Dir(exe), "art", "appicon.png"))
	}

	svc := &app.Launcher{}
	app := application.New(application.Options{
		Name:        "silver-wolf-launcher",
		Description: "银狼 · 星穹铁道私服启动器",
		Icon:        icon,
		Services:    []application.Service{application.NewService(svc)},
		Assets:      application.AssetOptions{Handler: assetHandler(ui)},
	})

	app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:            "银狼 · Silver Wolf",
		URL:              "/",
		Width:            1180,
		Height:           760,
		MinWidth:         900,
		MinHeight:        600,
		BackgroundColour: application.NewRGB(11, 13, 18),
	})

	return app.Run()
}

// assetHandler 在 dist 里没有 index.html 时给出可读的提示页，
// 而不是让用户面对一个白窗口。
func assetHandler(ui fs.FS) http.Handler {
	if _, err := fs.Stat(ui, "index.html"); err != nil {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = io.WriteString(w, placeholderPage)
		})
	}
	return application.AssetFileServerFS(ui)
}

const placeholderPage = `<!doctype html>
<html lang="zh-CN"><head><meta charset="utf-8"><title>银狼</title>
<style>
 body{margin:0;height:100vh;display:grid;place-items:center;background:#0b0d12;color:#e6e8ee;
      font:15px/1.7 -apple-system,"Segoe UI","Microsoft YaHei",sans-serif}
 main{max-width:520px;padding:0 32px}
 h1{font-size:19px;font-weight:600;letter-spacing:.02em;margin:0 0 12px}
 p{color:#8b93a7;margin:0 0 10px}
 code{background:#12151d;border:1px solid #1e2330;border-radius:4px;padding:2px 6px;font-size:13px}
</style></head><body><main>
<h1>前端尚未构建</h1>
<p>资源未被嵌入。先在 <code>frontend/</code> 下执行：</p>
<p><code>npm install &amp;&amp; npm run build</code></p>
<p>然后重新构建本程序。命令行版本不受影响，可直接使用 <code>silverwolf-cli</code>。</p>
</main></body></html>`
