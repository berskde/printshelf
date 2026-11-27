package collection

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestPhotoThumbnailOrientation(t *testing.T) {
	pixels := image.NewRGBA(image.Rect(7, 9, 10, 11))
	for i := range 6 {
		pixels.SetRGBA(7+i%3, 9+i/3, color.RGBA{R: byte('A' + i), A: 255})
	}
	for orientation, rows := range []string{
		"ABC DEF", "CBA FED", "FED CBA", "DEF ABC",
		"AD BE CF", "DA EB FC", "FC EB DA", "CF BE AD",
	} {
		t.Run(strconv.Itoa(orientation+1), func(t *testing.T) {
			// Little-endian TIFF with a single IFD0 Orientation (SHORT) entry.
			tiff := []byte{'I', 'I', 42, 0, 8, 0, 0, 0, 1, 0, 0x12, 1, 3, 0,
				1, 0, 0, 0, byte(orientation + 1), 0, 0, 0, 0, 0, 0, 0}
			out := orientedPhotoThumbnail(pixels, tiff)
			want := strings.Fields(rows)
			bounds := out.Bounds()
			if bounds.Size() != image.Pt(len(want[0]), len(want)) {
				t.Fatalf("unexpected bounds %v", bounds)
			}
			for y, row := range want {
				for x := range len(row) {
					r, _, _, _ := out.At(bounds.Min.X+x, bounds.Min.Y+y).RGBA()
					if byte(r>>8) != row[x] {
						t.Errorf("pixel (%d,%d) = %c, want %c", x, y, byte(r>>8), row[x])
					}
				}
			}
		})
	}
	if orientedPhotoThumbnail(pixels, nil) != pixels || orientedPhotoThumbnail(pixels, []byte("bad metadata")) != pixels {
		t.Fatal("photos without readable orientation should keep their raster")
	}
}

func TestPhotoThumbnailMatchesOrientedOriginal(t *testing.T) {
	for _, ext := range []string{"jpg", "png", "webp"} {
		t.Run(ext, func(t *testing.T) {
			// Real 48 x 32 photos with a white upper half, tagged 90° clockwise.
			data, err := os.ReadFile(filepath.Join("testdata", "orientation-6."+ext))
			if err != nil {
				t.Fatal(err)
			}
			img, _, err := decodePhoto(data)
			if err != nil {
				t.Fatal(err)
			}
			thumb, err := thumbnailData(img, data)
			if err != nil {
				t.Fatal(err)
			}
			upright, err := jpeg.Decode(bytes.NewReader(thumb))
			if err != nil {
				t.Fatal(err)
			}
			if upright.Bounds().Size() != image.Pt(32, 48) {
				t.Fatal(upright.Bounds())
			}
			left, _, _, _ := upright.At(8, 24).RGBA()
			right, _, _, _ := upright.At(24, 24).RGBA()
			if left > 0x2020 || right < 0xe0e0 {
				t.Fatalf("expected a white right half after rotation, got %x on left, %x on right", left, right)
			}
		})
	}
}
