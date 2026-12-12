package desktop

import (
	"context"
	"fmt"
	"os"
	"runtime"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"plainmark/internal/settings"
)

func Run(path string) error {
	mygo.App.SetName("Plainmark")
	mygo.App.SetLanguages("en", "ru")
	// Keep receiving OS appearance changes even while the window uses a local palette.
	mygo.Theme.SetSource(mygo.ThemeSystem)
	a, err := New()
	if err != nil {
		return err
	}
	configPath, configErr := settings.ConfigPath()
	writable := configErr == nil
	if configErr == nil {
		configErr = a.readState(configPath)
		writable = configErr == nil
	}
	if configErr != nil {
		a.settingsStatus(configErr.Error())
	}
	if path == "" {
		path = os.Getenv("NOTES_ROOT")
	}
	if path == "" {
		path = a.persist.state.Root
	}
	if path != "" {
		if err = a.load(path); err != nil {
			a.plainStatus(err.Error())
		}
	}
	locale := a.preferences.Language
	if locale == "system" {
		locale = ""
	}
	mygo.App.SetLocale(locale)
	mygo.App.SetWindowStateStore(a)
	a.appearance.nativeLocale = a.preferences.Language
	mygo.App.OnOpenFile(func(path string) {
		a.update(func() {
			if a.win != nil && !a.win.IsVisible() {
				a.win.Show()
			}
			a.pendingFiles = append(a.pendingFiles, path)
			a.pumpFiles()
		})
	})
	if runtime.GOOS == "darwin" {
		mygo.App.OnActivate(func(hasVisibleWindows bool) {
			if !hasVisibleWindows && a.win != nil && !a.closeAllowed {
				a.win.Show()
			}
		})
	}
	var removeModeShortcuts func()
	mygo.App.WhenReady(func() {
		if writable {
			a.persist.writer = settings.NewWriter(configPath)
		}
		options := a.windowOptions()
		options.Content = ui.View(a.view)
		a.win = mygo.NewWindow(options)
		a.installMenu()
		removeModeShortcuts = a.installModeShortcuts()
		a.watchStateWrites()
		if a.store != nil {
			w := a.store
			a.async(func() (func(), error) {
				watch, err := w.Watch(context.Background())
				return func() { a.attachWatch(w, watch) }, err
			})
		}
		a.win.OnClose(func(e *mygo.CloseEvent) {
			if a.closeAllowed {
				return
			}
			e.PreventDefault()
			if runtime.GOOS == "darwin" {
				// Retain the single window and its editing session for Dock reopen.
				a.closePopup()
				a.win.Hide()
				return
			}
			a.requestQuit()
		})
		mygo.App.OnBeforeQuit(func(e *mygo.QuitEvent) {
			if a.closeAllowed {
				return
			}
			e.PreventDefault()
			a.requestQuit()
		})
		a.pumpFiles()
	})
	mygo.App.OnQuit(func() {
		if removeModeShortcuts != nil {
			removeModeShortcuts()
		}
		if a.watcher != nil {
			a.watcher.Close()
		}
		if a.persist.writer != nil {
			if err := a.persist.writer.Close(); err != nil {
				fmt.Fprintln(os.Stderr, "Settings:", err)
			}
		}
	})
	return mygo.App.Run()
}
