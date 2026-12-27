package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"runtime"
	"sync"

	"github.com/egoist/mygo"
	"github.com/qiyuanhuakai/dezirocanvas/assets"
	"github.com/qiyuanhuakai/dezirocanvas/internal/ink"
	"github.com/qiyuanhuakai/dezirocanvas/internal/touchpad"
)

type cliOptions struct {
	practice         bool
	showVersion      bool
	startDraw        bool
	startPassThrough bool
}

func parseFlags(args []string) (cliOptions, error) {
	var opts cliOptions
	fs := flag.NewFlagSet("deziro-canvas", flag.ContinueOnError)
	fs.BoolVar(&opts.practice, "practice", false, "open the local mouse handwriting comparison instead of the overlay")
	fs.BoolVar(&opts.showVersion, "version", false, "print DeziroCanvas version and exit")
	fs.BoolVar(&opts.startDraw, "draw", false, "start in Pen Draw Mode (default; kept for backwards compatibility)")
	fs.BoolVar(&opts.startPassThrough, "passthrough", false, "start in Pass-through Mode (mouse events pass through) instead of Draw Mode")
	if err := fs.Parse(args); err != nil {
		return opts, err
	}
	return opts, nil
}

// startInPassThrough returns true when CLI flags explicitly request starting in
// Pass-through Mode (default startup is Draw Mode; --draw takes precedence if both are passed).
func (o cliOptions) startInPassThrough() bool {
	return o.startPassThrough && !o.startDraw
}

// mygoHost adapts the live MyGo Native runtime to overlayHost.
type mygoHost struct {
	mu   sync.RWMutex
	win  *mygo.Window
	hwnd uintptr
}

func (h *mygoHost) setWindow(w *mygo.Window) {
	h.mu.Lock()
	h.win = w
	h.hwnd = 0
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

func (h *mygoHost) SetInputRegion(rects []mygo.Rectangle) {
	if w := h.window(); w != nil {
		w.SetInputRegion(rects)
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

func (h *mygoHost) WarpCursor(canvasX, canvasY, scale float64) bool {
	h.mu.RLock()
	hwnd := h.hwnd
	w := h.win
	h.mu.RUnlock()
	if hwnd == 0 && w != nil && !w.IsDestroyed() {
		hwnd = w.NativeHandle()
		if hwnd != 0 {
			h.mu.Lock()
			if h.win == w {
				h.hwnd = hwnd
			}
			h.mu.Unlock()
		}
	}
	return warpWindowCursor(hwnd, scale, canvasX, canvasY)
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

func applyWindowIcon(w *mygo.Window) {
	var err error
	if runtime.GOOS == "darwin" {
		err = mygo.App.Dock.SetIcon(assets.IconPNG)
	} else {
		err = w.SetIcon(assets.IconPNG)
	}
	if err != nil {
		log.Printf("deziro-canvas: could not set the window icon: %v", err)
	}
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
	if opts.practice {
		runPractice()
		return
	}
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

		winOpts := BuildWindowOptions(initialDisp, appCtrl.View())
		if opts.startInPassThrough() {
			winOpts.IgnoreMouseEvents = true
		}
		win := mygo.NewWindow(winOpts)
		applyWindowIcon(win)
		host.setWindow(win)
		appCtrl.attachMouse(newWindowMouse(win.NativeHandle()))
		appCtrl.canvasCtrl.SetDisplaySize(initialDisp.Bounds.Width, initialDisp.Bounds.Height, initialDisp.ScaleFactor)

		win.OnBlur(func() {
			appCtrl.OnWindowBlur()
		})
		win.OnClosed(func() {
			if appCtrl != nil {
				appCtrl.closeUpdates()
				appCtrl.CloseTouchpad()
			}
			host.setWindow(nil)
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

		tpCfg := touchpad.DefaultConfig()
		tpCfg.Enabled = false
		tpCfg.Target = touchpad.ParseMappingTarget(appCtrl.toolbarState.TouchpadTarget.Peek())
		tpCfg.SuppressMouseWhileContact = appCtrl.toolbarState.TouchpadSuppressMouse.Peek()
		if err := appCtrl.AttachTouchpad(touchpad.NewReader(tpCfg)); err != nil {
			log.Printf("deziro-canvas: precision touchpad unavailable: %v", err)
		}

		if _, err := appCtrl.RegisterGlobalShortcuts(); err != nil {
			log.Printf("deziro-canvas: warning: %v", err)
		}

		if opts.startInPassThrough() {
			appCtrl.SetMode(ink.ToolPassThrough)
			win.ShowInactive()
		} else {
			appCtrl.SetMode(ink.ToolPen)
		}
	})

	mygo.App.OnSecondInstance(func(_ []string, _ string) {
		if appCtrl != nil {
			appCtrl.TogglePassThrough()
		}
	})

	mygo.App.OnQuit(func() {
		if appCtrl != nil {
			appCtrl.closeUpdates()
			appCtrl.CloseTouchpad()
		}
		mygo.GlobalShortcut.UnregisterAll()
		if offTheme != nil {
			offTheme()
		}
		if offDisplays != nil {
			offDisplays()
		}
	})

	err = mygo.App.Run()
	if appCtrl != nil && appCtrl.updates != nil {
		appCtrl.closeUpdates()
		appCtrl.updates.Wait()
	}
	if err != nil {
		log.Fatalf("deziro-canvas: %v", err)
	}
}
