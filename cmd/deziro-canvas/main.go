package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"sync"

	"github.com/egoist/mygo"
	"github.com/qiyuanhuakai/dezirocanvas/internal/ink"
)

type cliOptions struct {
	showVersion bool
	startDraw   bool
}

func parseFlags(args []string) (cliOptions, error) {
	var opts cliOptions
	fs := flag.NewFlagSet("deziro-canvas", flag.ContinueOnError)
	fs.BoolVar(&opts.showVersion, "version", false, "print DeziroCanvas version and exit")
	fs.BoolVar(&opts.startDraw, "draw", false, "start immediately in Pen Draw Mode instead of Pass-through Mode")
	if err := fs.Parse(args); err != nil {
		return opts, err
	}
	return opts, nil
}

// mygoHost adapts the live MyGo Native runtime to overlayHost.
type mygoHost struct {
	mu  sync.RWMutex
	win *mygo.Window
}

func (h *mygoHost) setWindow(w *mygo.Window) {
	h.mu.Lock()
	h.win = w
	h.mu.Unlock()
}

func (h *mygoHost) window() *mygo.Window {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.win
}

func (h *mygoHost) CursorScreenPoint() mygo.Point {
	return mygo.Screen.CursorScreenPoint()
}

func (h *mygoHost) DisplayNearestPoint(p mygo.Point) mygo.Display {
	return mygo.Screen.DisplayNearestPoint(p)
}

func (h *mygoHost) PrimaryDisplay() mygo.Display {
	return mygo.Screen.PrimaryDisplay()
}

func (h *mygoHost) SystemIsDark() bool {
	return mygo.Theme.IsDark()
}

func (h *mygoHost) SetThemeSource(src mygo.ThemeSource) {
	mygo.Theme.SetSource(src)
}

func (h *mygoHost) RegisterGlobalShortcut(acc string, fn func()) error {
	return mygo.GlobalShortcut.Register(acc, fn)
}

func (h *mygoHost) UnregisterAllShortcuts() {
	mygo.GlobalShortcut.UnregisterAll()
}

func (h *mygoHost) SetBounds(r mygo.Rectangle) {
	if w := h.window(); w != nil {
		w.SetBounds(r)
	}
}

func (h *mygoHost) SetIgnoreMouseEvents(ignore bool) {
	if w := h.window(); w != nil {
		w.SetIgnoreMouseEvents(ignore)
	}
}

func (h *mygoHost) ShowInactive() {
	if w := h.window(); w != nil {
		w.ShowInactive()
	}
}

func (h *mygoHost) Hide() {
	if w := h.window(); w != nil {
		w.Hide()
	}
}

func (h *mygoHost) Update(fn func()) {
	if w := h.window(); w != nil {
		w.Update(fn)
		return
	}
	if fn != nil {
		fn()
	}
}

func (h *mygoHost) Quit() {
	mygo.App.Quit()
}

func main() {
	opts, err := parseFlags(os.Args[1:])
	if err != nil {
		os.Exit(2)
	}
	if opts.showVersion {
		fmt.Printf("DeziroCanvas %s\n", Version)
		return
	}

	mygo.App.SetName("DeziroCanvas")
	mygo.App.SetVersion(Version)
	if !mygo.App.RequestSingleInstanceLock() {
		log.Println("deziro-canvas: another instance is already running")
		return
	}

	host := &mygoHost{}
	var appCtrl *AppController
	var offTheme, offDisplays func()

	mygo.App.WhenReady(func() {
		appCtrl = NewAppController(host)
		initialDisp := appCtrl.resolveCursorDisplay()

		win := mygo.NewWindow(BuildWindowOptions(initialDisp, appCtrl.View()))
		host.setWindow(win)
		appCtrl.canvasCtrl.SetDisplaySize(initialDisp.Bounds.Width, initialDisp.Bounds.Height, initialDisp.ScaleFactor)

		win.OnBlur(func() {
			appCtrl.OnWindowBlur()
		})
		win.OnClosed(func() {
			mygo.GlobalShortcut.UnregisterAll()
			if offTheme != nil {
				offTheme()
			}
			if offDisplays != nil {
				offDisplays()
			}
		})

		offTheme = mygo.Theme.OnUpdated(func() {
			appCtrl.OnSystemThemeUpdated(mygo.Theme.IsDark())
		})
		offDisplays = mygo.Screen.OnDisplaysChanged(func() {
			appCtrl.OnDisplaysChanged()
		})

		if _, err := appCtrl.RegisterGlobalShortcuts(); err != nil {
			log.Printf("deziro-canvas: warning: %v", err)
		}

		if opts.startDraw {
			appCtrl.SetMode(ink.ToolPen)
		} else {
			win.ShowInactive()
		}
	})

	mygo.App.OnSecondInstance(func(_ []string, _ string) {
		if appCtrl != nil {
			appCtrl.TogglePassThrough()
		}
	})

	mygo.App.OnQuit(func() {
		mygo.GlobalShortcut.UnregisterAll()
		if offTheme != nil {
			offTheme()
		}
		if offDisplays != nil {
			offDisplays()
		}
	})

	if err := mygo.App.Run(); err != nil {
		log.Fatalf("deziro-canvas: %v", err)
	}
}
