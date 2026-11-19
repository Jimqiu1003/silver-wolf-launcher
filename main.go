// Desktop bootstrap adapted from CyreneLauncher v1.2.6 (MIT).
package main

import (
	"embed"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"

	"github.com/wailsapp/wails/v3/pkg/application"
)

//go:embed ui
var assets embed.FS

func main() {
	ui, err := fs.Sub(assets, "ui")
	if err != nil {
		log.Fatal(err)
	}
	exe, err := os.Executable()
	if err != nil {
		log.Fatal(err)
	}
	config, err := os.UserConfigDir()
	if err != nil {
		log.Fatal(err)
	}
	service := &Launcher{
		configFile:   filepath.Join(config, "SilverWolfLauncher", "settings.json"),
		exeDir:       filepath.Dir(exe),
		fallbackRoot: filepath.VolumeName(exe) + `\06_Game-Lab`,
	}
	artDir := filepath.Join(filepath.Dir(service.exeDir), "art")
	icon, _ := os.ReadFile(filepath.Join(artDir, "appicon.png"))
	app := application.New(application.Options{
		Name:        "silver-wolf-launcher",
		Description: "银狼",
		Icon:        icon,
		Services:    []application.Service{application.NewService(service)},
		Assets:      application.AssetOptions{Handler: themedAssets(ui, artDir)},
	})
	app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title: "银狼", URL: "/", Width: 1050, Height: 770, MinWidth: 480, MinHeight: 520,
		BackgroundColour: application.NewRGB(14, 17, 28),
	})
	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}

func themedAssets(ui fs.FS, artDir string) http.Handler {
	base := application.AssetFileServerFS(ui)
	// Only the three bundled theme slots are readable through the webview.
	files := map[string]string{
		"/art/rail.jpg":    "bg-17.jpg",
		"/art/genshin.jpg": "bg-columbina.jpg",
		"/art/icon.png":    "appicon.png",
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if name, ok := files[r.URL.Path]; ok {
			http.ServeFile(w, r, filepath.Join(artDir, name))
			return
		}
		base.ServeHTTP(w, r)
	})
}
