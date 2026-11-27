package main

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
)

// trayIcon fabrique une icône ICO (PNG intégré, 32x32) : un écran partagé en deux.
func trayIcon() []byte {
	const n = 32
	img := image.NewNRGBA(image.Rect(0, 0, n, n))
	bg := color.NRGBA{0x1f, 0x6f, 0xeb, 0xff}
	left := color.NRGBA{0xff, 0xff, 0xff, 0xff}
	right := color.NRGBA{0xbd, 0xd7, 0xff, 0xff}
	for y := 3; y < 24; y++ {
		for x := 2; x < 30; x++ {
			img.SetNRGBA(x, y, bg)
		}
	}
	for y := 6; y < 21; y++ {
		for x := 5; x < 15; x++ {
			img.SetNRGBA(x, y, left)
		}
		for x := 17; x < 27; x++ {
			img.SetNRGBA(x, y, right)
		}
	}
	for y := 24; y < 28; y++ { // pied
		for x := 14; x < 18; x++ {
			img.SetNRGBA(x, y, bg)
		}
	}
	for x := 9; x < 23; x++ { // socle
		img.SetNRGBA(x, 28, bg)
		img.SetNRGBA(x, 29, bg)
	}

	var pngBuf bytes.Buffer
	_ = png.Encode(&pngBuf, img)

	var ico bytes.Buffer
	binary.Write(&ico, binary.LittleEndian, [3]uint16{0, 1, 1}) // ICONDIR
	ico.Write([]byte{n, n, 0, 0})                               // largeur, hauteur, palette, réservé
	binary.Write(&ico, binary.LittleEndian, [2]uint16{1, 32})   // plans, profondeur
	binary.Write(&ico, binary.LittleEndian, uint32(pngBuf.Len()))
	binary.Write(&ico, binary.LittleEndian, uint32(22)) // offset des données
	ico.Write(pngBuf.Bytes())
	return ico.Bytes()
}
