//go:build !windows

package main

import "github.com/qiyuanhuakai/dezirocanvas/internal/ink"

func newWindowMouse(hwnd uintptr) ink.RelativeMouse { return nil }
