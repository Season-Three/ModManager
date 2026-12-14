package main

import (
	"embed"
	"fmt"
	"os"

	"github.com/pkg/browser"
	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	app := NewApp()
	if len(os.Args) > 1 && os.Args[1] == "--scan" {
		attachConsole()
		if err := app.scanMods(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}

	err := wails.Run(&options.App{
		Title:     "TownStory 整合包模组管理",
		Width:     720,
		Height:    520,
		MinWidth:  490,
		MinHeight: 420,
		AssetServer: &assetserver.Options{
			Assets: assets,
		},
		BackgroundColour: options.NewRGB(247, 248, 250),
		Bind:             []interface{}{app},
	})
	if err != nil {
		println("Error:", err.Error())
	}
}

// OpenModsFolder only opens the directory managed by this instance.
func (a *App) OpenModsFolder() error {
	info, err := os.Stat(a.dir)
	if err != nil || !info.IsDir() {
		return fmt.Errorf("无法访问模组文件夹，请检查路径 %s", a.dir)
	}
	if err := browser.OpenURL(a.dir); err != nil {
		return fmt.Errorf("无法打开模组文件夹 %s（%w）", a.dir, err)
	}
	return nil
}

func (a *App) scanMods() error {
	files, err := a.scan()
	if err != nil {
		return err
	}
	fmt.Print("\n===== MOD HASH LIST =====\n\n")
	for _, file := range files {
		fmt.Printf("FILE: %s\nSHA256: %s\n\n", file.name, file.hash)
	}
	return nil
}
