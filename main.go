package main

import (
	"context"
	"embed"
	"log"
	"runtime/debug"

	"os"
	"os/exec"
	"strings"

	"github.com/tiredbooy/Rum/backend/cmd/server"
	"github.com/tiredbooy/Rum/backend/internal/pkg/api/handlers"
	"github.com/wailsapp/wails/v2/pkg/application"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

type ConfirmDialogConfig struct {
	Title        string
	Message      string
	ConfirmLabel string
	CancelLabel  string
}

var DefaultConfirmConfig = ConfirmDialogConfig{
	Title:        "Exit Rum",
	Message:      "Are you sure you want to quit?",
	ConfirmLabel: "Yes",
	CancelLabel:  "No",
}

//go:embed all:frontend/dist
var assets embed.FS

// rollbackWrongVersion starts the previous AppImage when this build is not the
// version the updater just installed.
func rollbackWrongVersion() {
	if os.Getenv("RUM_SKIP_ROLLBACK") == "1" {
		return
	}
	app := os.Getenv("APPIMAGE")
	if app == "" {
		return
	}
	b, err := os.ReadFile(app + ".expected")
	if err != nil {
		return
	}
	want := strings.TrimSpace(string(b))
	if want == "" || want == handlers.AppVersion {
		return
	}
	prev := app + ".old"
	if _, err := os.Stat(prev); err != nil {
		return
	}
	cmd := exec.Command(prev)
	cmd.Env = append(os.Environ(), "RUM_SKIP_ROLLBACK=1")
	_ = cmd.Start()
	os.Exit(0)
}

var wailsApp *application.Application
var isQuitting bool // guard to prevent recursion

func main() {
	rollbackWrongVersion()
	debug.SetGCPercent(50) // collect more often; trade a little CPU for lower RSS

	// Send logs to a rotating file under the user config dir (in addition to
	// stderr). In a packaged GUI build stderr is discarded, so this is the only
	// way a user can retrieve logs for a bug report.
	server.InitLogging()

	app := NewApp()

	// Touch the engine's settings accessor early so a corrupt/missing settings
	// file is repaired (it rewrites defaults) before the UI loads. The desktop
	// layer reads the tray/window/autostart prefs from settings.json directly
	// (see settings.go) because PublicSettings only exposes ConfirmOnExit.
	if _, err := server.LoadSettings(); err != nil {
		log.Println("Error loading settings:", err)
	}

	opts := &options.App{
		Title:            "Rum",
		Width:            1024,
		Height:           700,
		MinWidth:         800,
		MinHeight:        600,
		WindowStartState: options.Normal,
		BackgroundColour: &options.RGBA{R: 27, G: 38, B: 54, A: 1},
		OnStartup:        app.startup,
		OnShutdown:       app.shutdown,
		OnBeforeClose: func(ctx context.Context) bool {
			if isQuitting {
				return false // already quitting, do nothing
			}

			// Re-read the desktop settings on every close attempt so a runtime
			// toggle of close-to-tray is honored without a restart. (server.LoadSettings
			// only exposes ConfirmOnExit; the tray/window prefs come from settings.json
			// directly — see settings.go.)
			ds := loadDesktopSettings()

			// Persist the current window geometry before any hide/quit so the next
			// launch restores it.
			persistWindowState(ctx, ds)

			// Close-to-tray: hide instead of quitting, and cancel the close. The app
			// keeps running in the tray; the user quits from the tray menu.
			//
			// Only honored where a tray icon actually exists to restore the window
			// from (Windows). On builds without a tray (Linux/macOS — see
			// trayAvailable / tray_others.go) fall through to the normal
			// confirm/quit path so the window can never vanish with no way to bring
			// it back.
			if shouldHideOnClose(ds.CloseToTray, trayAvailable()) {
				runtime.WindowHide(ctx)
				windowVis.SetHidden(true)
				return true // prevent close
			}

			// Downloads running: one combined prompt (replaces the generic confirm).
			if n := server.ActiveDownloads(); n > 0 {
				if !confirmQuitWithDownloads(ctx, n) {
					return true // user cancelled: keep the window open
				}
				isQuitting = true
				runtime.Quit(ctx)
				return false
			}

			if !ds.ConfirmOnExit {
				// No confirmation needed – quit the app directly
				isQuitting = true
				runtime.Quit(ctx)
				return false
			}

			cfg := DefaultConfirmConfig
			result, err := runtime.MessageDialog(ctx, runtime.MessageDialogOptions{
				Type:    runtime.QuestionDialog,
				Title:   cfg.Title,
				Message: cfg.Message,
				Buttons: []string{cfg.ConfirmLabel, cfg.CancelLabel},
			})
			if err != nil {
				log.Println("Confirm dialog failed:", err)
				return false // on error, prevent close
			}

			if result == cfg.ConfirmLabel {
				// User confirmed exit
				isQuitting = true
				runtime.Quit(ctx)
				return false
			}
			// User clicked Cancel – keep the window open
			return true
		},
		SingleInstanceLock: &options.SingleInstanceLock{
			UniqueId: "com.tiredbooy.rum",
			OnSecondInstanceLaunch: func(data options.SecondInstanceData) {
				if app.ctx != nil {
					app.showWindow()
				}
			},
		},
		Bind: []interface{}{app},
		AssetServer: &assetserver.Options{
			Assets: assets,
		},
	}

	wailsApp = application.NewWithOptions(opts)
	server.SetQuitFunc(wailsApp.Quit)

	// Safe-port handshake: bind the loopback API (preferring :8080, falling back
	// to a dynamic port) BEFORE serving, so the resolved base URL is known and can
	// be handed to the frontend via App.GetApiBase(). Then serve in the background.
	base, err := server.Listen()
	if err != nil {
		log.Println("Error binding API server:", err)
	} else {
		app.apiBase = base
	}
	go server.Serve()

	if err := wailsApp.Run(); err != nil {
		println("Error:", err.Error())
	}
}
