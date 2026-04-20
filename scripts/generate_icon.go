//go:build ignore

package main

import (
	"bytes"
	"encoding/binary"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"

	"github.com/srwiley/oksvg"
	"github.com/srwiley/rasterx"
)

func main() {
	var (
		input  = flag.String("input", "assets/icon/source.svg", "source svg")
		pngOut = flag.String("png", "assets/icon/icon.png", "output png")
		icoOut = flag.String("ico", "assets/icon/icon.ico", "output ico")
		size   = flag.Int("size", 256, "raster size")
	)
	flag.Parse()

	iconData, err := os.ReadFile(*input)
	if err != nil {
		fail("read input", err)
	}

	icon, err := oksvg.ReadIconStream(bytes.NewReader(iconData))
	if err != nil {
		fail("parse svg", err)
	}

	img := image.NewNRGBA(image.Rect(0, 0, *size, *size))
	bg := color.NRGBA{R: 0xB8, G: 0xC9, B: 0xA1, A: 0xFF}
	draw.Draw(img, img.Bounds(), &image.Uniform{C: bg}, image.Point{}, draw.Src)

	icon.SetTarget(0, 0, float64(*size), float64(*size))
	scanner := rasterx.NewScannerGV(*size, *size, img, img.Bounds())
	raster := rasterx.NewDasher(*size, *size, scanner)
	icon.Draw(raster, 1)

	if err := writePNG(*pngOut, img); err != nil {
		fail("write png", err)
	}
	if err := writeICO(*icoOut, img); err != nil {
		fail("write ico", err)
	}
}

func writePNG(path string, img image.Image) error {
	file, err := os.Create(path)
	if err != nil {
		return err
	}
	defer file.Close()
	return png.Encode(file, img)
}

func writeICO(path string, img image.Image) error {
	var pngData bytes.Buffer
	if err := png.Encode(&pngData, img); err != nil {
		return err
	}

	width := img.Bounds().Dx()
	height := img.Bounds().Dy()
	if width > 256 || height > 256 {
		return fmt.Errorf("ico size must be <= 256px")
	}

	file, err := os.Create(path)
	if err != nil {
		return err
	}
	defer file.Close()

	if err := binary.Write(file, binary.LittleEndian, uint16(0)); err != nil {
		return err
	}
	if err := binary.Write(file, binary.LittleEndian, uint16(1)); err != nil {
		return err
	}
	if err := binary.Write(file, binary.LittleEndian, uint16(1)); err != nil {
		return err
	}

	widthByte := byte(width)
	heightByte := byte(height)
	if width == 256 {
		widthByte = 0
	}
	if height == 256 {
		heightByte = 0
	}

	entry := []byte{
		widthByte,
		heightByte,
		0,
		0,
		1, 0,
		32, 0,
	}
	if _, err := file.Write(entry); err != nil {
		return err
	}
	if err := binary.Write(file, binary.LittleEndian, uint32(pngData.Len())); err != nil {
		return err
	}
	if err := binary.Write(file, binary.LittleEndian, uint32(22)); err != nil {
		return err
	}
	_, err = file.Write(pngData.Bytes())
	return err
}

func fail(step string, err error) {
	fmt.Fprintf(os.Stderr, "%s: %v\n", step, err)
	os.Exit(1)
}
