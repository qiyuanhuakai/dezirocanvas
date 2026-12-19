//go:build !windows

package main

// warpWindowCursor is a no-op stub on non-Windows platforms; returning false
// tells ink.InputController to retain its smooth non-jumping hover bleed-off.
func warpWindowCursor(_ uintptr, _ float64, _, _ float64) bool {
	return false
}
