package main

import (
	"errors"
	"log"
	"os"
	"path/filepath"
	"sync"

	"github.com/qiyuanhuakai/dezirocanvas/internal/ink"
)

// The optional medians live alongside the executable. A missing sidecar
// is a supported configuration. Never fall back to a file in the user's
// working directory or fetch one from the network.
var packagedReferences = sync.OnceValue(func() *ink.StrokeReferences {
	exe, err := os.Executable()
	if err != nil {
		return nil
	}
	refs, err := readPackagedReferences(filepath.Dir(exe))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		log.Printf("deziro-canvas: ignoring optional stroke references: %v", err)
	}
	return refs
})

func readPackagedReferences(dir string) (*ink.StrokeReferences, error) {
	f, err := os.Open(filepath.Join(dir, "hanzi", "medians.txt"))
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return ink.ReadStrokeReferences(f)
}
