// Regenerate the desktop icons from assets/canvas.svg. Requires resvg.
// Run from the repository root with go -C tools/icons run .
package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/png"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"

	"github.com/tc-hib/winres"
	"github.com/tc-hib/winres/version"
)

func must(err error) {
	if err != nil {
		log.Fatal(err)
	}
}

func productInfo(cmd string) version.Info {
	src, err := os.ReadFile(filepath.Join(cmd, "app.go"))
	must(err)
	match := regexp.MustCompile(`(?m)^var Version = "([0-9]+)\.([0-9]+)\.([0-9]+)"`).FindSubmatch(src)
	if match == nil {
		log.Fatal("could not read the release version in app.go")
	}
	info := version.Info{}
	for i, v := range match[1:] {
		n, err := strconv.ParseUint(string(v), 10, 16)
		must(err)
		info.FileVersion[i] = uint16(n)
	}
	info.ProductVersion = info.FileVersion
	v := fmt.Sprintf("%d.%d.%d", info.FileVersion[0], info.FileVersion[1], info.FileVersion[2])
	for _, item := range [][2]string{
		{version.FileDescription, "DeziroCanvas"},
		{version.ProductName, "DeziroCanvas"},
		{version.InternalName, "deziro-canvas"},
		{version.OriginalFilename, "deziro-canvas.exe"},
		{version.FileVersion, v},
		{version.ProductVersion, v},
	} {
		must(info.Set(version.LangDefault, item[0], item[1]))
	}
	return info
}

func main() {
	dir := filepath.Join("..", "..", "assets")
	cmd := filepath.Join("..", "..", "cmd", "deziro-canvas")
	source := filepath.Join(dir, "canvas.svg")
	images := make(map[int][]byte)
	render := func(size int) []byte {
		if images[size] == nil {
			c := exec.Command("resvg", "--width", strconv.Itoa(size), source, "-c")
			c.Stderr = os.Stderr
			data, err := c.Output()
			must(err)
			images[size] = data
		}
		return images[size]
	}
	must(os.WriteFile(filepath.Join(dir, "canvas.png"), render(512), 0644))

	// Rasterize at each actual pixel size so small icon edges stay sharp.
	var frames []image.Image
	for _, sz := range []int{16, 20, 24, 32, 40, 48, 64, 96, 128, 256} {
		img, err := png.Decode(bytes.NewReader(render(sz)))
		must(err)
		frames = append(frames, img)
	}
	icon, err := winres.NewIconFromImages(frames)
	must(err)
	var ico bytes.Buffer
	must(icon.SaveICO(&ico))
	must(os.WriteFile(filepath.Join(dir, "canvas.ico"), ico.Bytes(), 0644))

	var res winres.ResourceSet
	must(res.SetIcon(winres.ID(1), icon))
	res.SetVersionInfo(productInfo(cmd))
	for _, arch := range []winres.Arch{winres.ArchAMD64, winres.ArchARM64} {
		var obj bytes.Buffer
		must(res.WriteObject(&obj, arch))
		must(os.WriteFile(filepath.Join(cmd, fmt.Sprintf("canvas_windows_%s.syso", arch)), obj.Bytes(), 0644))
	}

	// ICNS records carry PNG data for both standard and Retina sizes.
	var icns bytes.Buffer
	icns.WriteString("icns")
	icns.Write(make([]byte, 4))
	for _, entry := range []struct {
		id   string
		size int
	}{
		{"icp4", 16}, {"icp5", 32}, {"icp6", 64}, {"ic07", 128}, {"ic08", 256}, {"ic09", 512},
		{"ic11", 32}, {"ic12", 64}, {"ic13", 256}, {"ic14", 512}, {"ic10", 1024},
	} {
		data := render(entry.size)
		icns.WriteString(entry.id)
		must(binary.Write(&icns, binary.BigEndian, uint32(8+len(data))))
		icns.Write(data)
	}
	binary.BigEndian.PutUint32(icns.Bytes()[4:8], uint32(icns.Len()))
	must(os.WriteFile(filepath.Join(dir, "canvas.icns"), icns.Bytes(), 0644))
}
