// Package assets contains the DeziroCanvas desktop application icon.
package assets

import _ "embed"

//go:generate go -C ../tools/icons run .

// IconPNG is the square icon used by the application windows and Dock.
//
//go:embed canvas.png
var IconPNG []byte
