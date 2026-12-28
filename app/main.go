// Command homelab-wizard is the desktop app for the homelab: pick stacks,
// watch them install, and see their status. It drives the same engine as
// the homelab CLI (internal/api, internal/install).
package main

import (
	_ "embed"
	"io/fs"
	"log"
	"net/http"
	"os"

	"github.com/Snooper42/homelab-wizard/internal/core"
	"github.com/Snooper42/homelab-wizard/web"
	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/mac"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
)

// icon is the app's icon, for the Mac's About panel.
//
//go:embed build/appicon.png
var icon []byte

func main() {
	core.FixPath()
	if runTrayIfAsked() {
		return
	}
	if movesLoginItem(os.Args[1:]) {
		return
	}
	app := &App{}
	if staysOpen(os.Args[1:]) {
		app.row = startRow()
		app.row.waitTurn()
	} else {
		// Taken over, wails.Run's single instance says this one was opened, and ends it.
		handOver()
	}
	opts := &options.App{
		Title: "Homelab Wizard",
		// A mirror of another computer's homelab (mirror.go) opens its page marked so.
		AssetServer: &assetserver.Options{Assets: web.Files(), Middleware: func(next http.Handler) http.Handler {
			return app.emptyWhileAway(coverFiles(app, mirrorPage(func() ([]byte, error) { return fs.ReadFile(web.Files(), "index.html") })(next)))
		}},
		OnStartup:     app.startup,
		OnDomReady:    app.domReady,
		OnBeforeClose: app.beforeClose,
		OnShutdown:    app.shutdown,
		Bind:          []interface{}{app},
		// Files dropped on Library's drop zone (style.css: --wails-drop-target: drop) come as their paths, to be
		// organized; nowhere else does a drop open a file in the window.
		DragAndDrop: &options.DragAndDrop{EnableFileDrop: true, DisableWebViewDrop: true},
		Menu:        appMenu(app),
		// The Mac: the window buttons inside the sidebar, which shows the
		// desktop through it (style.css, html.os-mac), as in Finder and Mail.
		Mac: &mac.Options{
			TitleBar:             mac.TitleBarHiddenInset(),
			WebviewIsTransparent: true,
			WindowIsTranslucent:  true,
			About:                &mac.AboutInfo{Title: "Homelab Wizard", Message: "Version " + version + "\nYour apps, at home.", Icon: icon},
		},
		// Windows 11: the navigation pane on Mica, as in Settings and File
		// Explorer (style.css, html.os-windows.backdrop), where Windows draws it.
		Windows: &windows.Options{
			WebviewIsTransparent: micaSupported(),
			WindowIsTranslucent:  micaSupported(),
			BackdropType:         windows.Mica,
			Theme:                windows.SystemDefault,
		},
		SingleInstanceLock: &options.SingleInstanceLock{
			UniqueId:               "com.snooper42.homelab-wizard",
			OnSecondInstanceLaunch: app.onSecondInstance,
		},
	}
	windowOptions(opts)
	zoomHooks()
	if app.row != nil {
		opts.StartHidden, opts.WindowStartState = true, options.Normal
		rowWindow(app)
	}
	err := wails.Run(opts)
	if err != nil {
		log.Fatal(err)
	}
	if app.row != nil {
		app.row.end()
	}
}
