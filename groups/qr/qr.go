// Package qr reads the QR code of a card image, for example the link on a
// Community card. It is apart from package groups, so a site that reads the
// groups file does not need the QR reader.
package qr

import (
	"errors"
	"image"

	"github.com/makiuchi-d/gozxing"
	"github.com/makiuchi-d/gozxing/qrcode"
)

// ErrNoQR is the error of an image without a QR code that the reader finds.
var ErrNoQR = errors.New("qr: no QR code found")

// Read returns the text of the QR code in img, for example the URL on a
// Community card. It tries hard, because a card image is small and the
// code is only a part of it.
func Read(img image.Image) (string, error) {
	bmp, err := gozxing.NewBinaryBitmapFromImage(img)
	if err != nil {
		return "", err
	}

	res, err := qrcode.NewQRCodeReader().Decode(bmp, map[gozxing.DecodeHintType]any{
		gozxing.DecodeHintType_TRY_HARDER: true,
	})
	if err != nil {
		return "", errors.Join(ErrNoQR, err)
	}

	return res.GetText(), nil
}
