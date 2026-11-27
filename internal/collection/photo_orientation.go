package collection

import (
	"image"

	"github.com/jotadrilo/exif"
)

// JPEG thumbnails have no EXIF, so apply the camera orientation to their pixels.
func orientedPhotoThumbnail(img *image.RGBA, original []byte) image.Image {
	metadata, err := exif.Parse(original)
	if err != nil {
		return img
	}
	orientation := metadata.Orientation()
	if orientation == 1 {
		return img
	}
	bounds := img.Bounds()
	w, h := bounds.Dx(), bounds.Dy()
	size := bounds.Size()
	if orientation >= 5 {
		size.X, size.Y = size.Y, size.X
	}
	out := image.NewRGBA(image.Rectangle{Max: size})
	for y := range h {
		for x := range w {
			dx, dy := x, y
			switch orientation {
			case 2:
				dx = w - 1 - x
			case 3:
				dx, dy = w-1-x, h-1-y
			case 4:
				dy = h - 1 - y
			case 5:
				dx, dy = y, x
			case 6:
				dx, dy = h-1-y, x
			case 7:
				dx, dy = h-1-y, w-1-x
			case 8:
				dx, dy = y, w-1-x
			}
			out.SetRGBA(dx, dy, img.RGBAAt(bounds.Min.X+x, bounds.Min.Y+y))
		}
	}
	return out
}
