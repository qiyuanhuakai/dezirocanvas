package main

import (
	"log"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/dezirocanvas/internal/practice"
)

// Practice is a regular, separate window. No overlay, global shortcuts,
// device registration or single-instance toggle is needed for these tests.
func runPractice() {
	mygo.App.WhenReady(func() {
		registerTextFallback()
		board := practice.New(func(s string) error { return mygo.Clipboard.Write(transfer.TextData(s)) })
		board.References = packagedReferences()
		win := mygo.NewWindow(mygo.WindowOptions{
			Title: "DeziroCanvas · 鼠标试写对照", Width: 1000, Height: 690, MinWidth: 810, MinHeight: 550, UseContentSize: true,
			Content: ui.View(func() { board.Mount(ui.Current()) }),
		})
		applyWindowIcon(win)
		win.OnBlur(board.Blur)
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatalf("deziro-canvas practice: %v", err)
	}
}
