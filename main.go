package main

import (
	_ "embed"
	"log"
	"sync/atomic"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"tomato-clock-go/internal/app"
	"tomato-clock-go/internal/config"
	"tomato-clock-go/internal/db"
)

//go:embed resources/tray_light.png
var trayLightIcon []byte

//go:embed resources/tray_dark.png
var trayDarkIcon []byte

//go:embed resources/icon.png
var appLightIcon []byte

//go:embed resources/icon_deep.png
var appDeepIcon []byte

func main() {
	dir, err := config.AppDataDir()
	if err != nil {
		log.Fatalf("app data dir: %v", err)
	}
	cfg, err := config.NewStore(dir)
	if err != nil {
		log.Fatalf("load config: %v", err)
	}
	database, err := db.Open(dir)
	if err != nil {
		log.Fatalf("open db: %v", err)
	}
	defer database.Close()

	application := app.New(cfg, database)
	defer application.Stop()

	mygo.App.WhenReady(func() {
		win := mygo.NewWindow(mygo.WindowOptions{
			Title:         "微光番茄",
			Width:         440,
			Height:        600,
			MinWidth:      440,
			MinHeight:     600,
			MaxWidth:      440,
			MaxHeight:     600,
			DisableResize: true,
			Frameless:     true,
			StateKey:      "main",
			Content:       ui.View(application.View),
		})
		win.SetSize(440, 600)
		pickAppIcon := func() []byte {
			if mygo.Theme.IsDark() {
				return appDeepIcon
			}
			return appLightIcon
		}
		pickTrayIcon := func() []byte {
			if mygo.Theme.IsDark() {
				return trayLightIcon
			}
			return trayDarkIcon
		}
		showWin := func() {
			application.SetVisible(true)
			win.Show()
			win.Restore()
			win.Focus()
		}

		application.SetWindow(win)
		if err := win.SetIcon(pickAppIcon()); err != nil {
			log.Printf("window icon failed: %v", err)
		}

		var quitting atomic.Bool
		win.OnClose(func(e *mygo.CloseEvent) {
			if quitting.Load() {
				return
			}
			e.PreventDefault()
			application.SetVisible(false)
			win.Hide()
		})

		menu := mygo.NewMenu([]*mygo.MenuItem{
			{
				Label: "显示窗口",
				Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
					showWin()
				},
			},
			mygo.Separator(),
			{
				Label: "开始 / 暂停",
				Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
					application.SwitchClock()
				},
			},
			{
				Label: "跳过当前阶段",
				Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
					application.SkipStage()
				},
			},
			{
				Label: "重置本轮",
				Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
					application.RestartClock()
				},
			},
			mygo.Separator(),
			{
				Label: "退出程序",
				Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
					quitting.Store(true)
					application.Stop()
					mygo.App.Quit()
				},
			},
		})

		tray, err := mygo.NewTray(mygo.TrayOptions{
			Icon:    pickTrayIcon(),
			ToolTip: "微光番茄",
			Menu:    menu,
		})
		if err != nil {
			log.Printf("tray init failed: %v", err)
		} else {
			tray.OnClick(func() {
				showWin()
			})
			mygo.Theme.OnUpdated(func() {
				_ = win.SetIcon(pickAppIcon())
				_ = tray.SetIcon(pickTrayIcon(), false)
			})
		}
	})

	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
