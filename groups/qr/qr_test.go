package qr

import (
	"image"
	"image/color"
	"image/draw"
	"testing"

	"github.com/makiuchi-d/gozxing"
	"github.com/makiuchi-d/gozxing/qrcode"
)

func TestRead(t *testing.T) {
	const want = "https://discord.gg/example"

	m, err := qrcode.NewQRCodeWriter().Encode(want, gozxing.BarcodeFormat_QR_CODE, 120, 120, nil)
	if err != nil {
		t.Fatal(err)
	}

	// Put the code in a corner of a larger card-like image.
	card := image.NewRGBA(image.Rect(0, 0, 400, 560))
	draw.Draw(
		card,
		card.Bounds(),
		&image.Uniform{color.RGBA{200, 180, 150, 255}},
		image.Point{},
		draw.Src,
	)
	draw.Draw(card, image.Rect(260, 420, 380, 540), m, image.Point{}, draw.Src)

	got, err := Read(card)
	if err != nil || got != want {
		t.Fatalf("Read = %q, %v, want %q", got, err, want)
	}

	if _, err := Read(image.NewGray(image.Rect(0, 0, 50, 50))); err == nil {
		t.Error("a blank image must give an error")
	}
}
