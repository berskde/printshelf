package collection

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func readPreview(t *testing.T, file string) *image.NRGBA {
	t.Helper()
	img, err := png.Decode(bytes.NewReader(read(t, file)))
	if err != nil {
		t.Fatal(err)
	}
	return img.(*image.NRGBA)
}

func TestOrangePreviewAndOfflineCacheUpgrade(t *testing.T) {
	s := store(t)
	// This OpenSCAD export assigns six different materials to the insert.
	write(t, filepath.Join(s.Root, "insert.3mf"), read(t, "../rebuilt/testdata/bin-true.3mf"))
	settled(s)
	state := s.Snapshot()
	m := state.Models[0]
	target, err := s.CachedPreview(m.Hash)
	if err != nil || m.PreviewVersion != PreviewFormatVersion {
		t.Fatal("missing orange preview", err)
	}
	img := readPreview(t, target)
	shades := map[uint8]bool{}
	for i := 0; i < len(img.Pix); i += 4 {
		r, g, b, a := img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3]
		if a == 0 {
			continue
		}
		shade := float64(r) / 255
		if r < 140 || math.Abs(float64(g)-184*shade) > 1 || math.Abs(float64(b)-106*shade) > 1 {
			t.Fatalf("expected shaded button orange, got RGB %d %d %d", r, g, b)
		}
		shades[r] = true
	}
	if len(shades) < 10 {
		t.Fatalf("missing surface shading: got %d tones", len(shades))
	}

	// Start the upgraded app with the previous grey index while disconnected.
	state.Models[0].PreviewVersion = 5
	if err := s.saveIndex(state); err != nil {
		t.Fatal(err)
	}
	original := read(t, target)
	if err := os.Remove(target); err != nil {
		t.Fatal(err)
	}
	disconnected := filepath.Join(t.TempDir(), "disconnected")
	if err := os.Rename(s.Root, disconnected); err != nil {
		t.Fatal(err)
	}
	reopened, err := New(s.Root, filepath.Dir(s.Cache))
	if err != nil {
		t.Fatal(err)
	}
	reopened.Scan()
	state = reopened.Snapshot()
	if state.Online || len(state.Models) != 1 || state.Models[0].Hash != m.Hash {
		t.Fatal("missing offline model", state)
	}
	for _, old := range []struct {
		name, suffix             string
		full, second, wantSecond color.NRGBA
	}{
		{"blue", ".png", color.NRGBA{174, 193, 204, 255}, color.NRGBA{87, 96, 102, 128}, color.NRGBA{128, 92, 53, 128}},
		{"copper", "-v2.png", color.NRGBA{215, 140, 100, 255}, color.NRGBA{107, 70, 50, 128}, color.NRGBA{128, 92, 53, 128}},
		{"orange", "-v3.png", color.NRGBA{255, 184, 106, 255}, color.NRGBA{127, 92, 53, 128}, color.NRGBA{127, 92, 53, 128}},
		{"v4 offline", "-v4-offline.png", color.NRGBA{166, 160, 155, 255}, color.NRGBA{145, 140, 135, 128}, color.NRGBA{223, 161, 93, 128}},
		{"v4 materials", "-v4.png", color.NRGBA{0, 255, 0, 255}, color.NRGBA{0, 0, 0, 128}, color.NRGBA{140, 101, 58, 128}},
		{"v5 offline", "-v5-offline.png", color.NRGBA{166, 160, 155, 255}, color.NRGBA{145, 140, 135, 128}, color.NRGBA{223, 161, 93, 128}},
		{"v5 grey", "-v5.png", color.NRGBA{166, 160, 155, 255}, color.NRGBA{145, 140, 135, 128}, color.NRGBA{223, 161, 93, 128}},
	} {
		t.Run(old.name, func(t *testing.T) {
			legacy := image.NewNRGBA(image.Rect(0, 0, previewWidth, previewHeight))
			legacy.SetNRGBA(1, 0, old.full)
			legacy.SetNRGBA(2, 0, old.second)
			oldPath := filepath.Join(s.Cache, m.Hash+old.suffix)
			if err := writePreview(oldPath, legacy); err != nil {
				t.Fatal(err)
			}
			fallback, err := reopened.CachedPreview(m.Hash)
			if err != nil || fallback == target {
				t.Fatal("missing provisional preview", fallback, err)
			}
			result := readPreview(t, fallback)
			want := []color.NRGBA{{}, {255, 184, 106, 255}, old.wantSecond}
			for x, col := range want {
				if got := result.NRGBAAt(x, 0); got != col {
					t.Errorf("pixel %d: got %v, want %v", x, got, col)
				}
			}
			if old.suffix == "-v3.png" && fallback != oldPath {
				t.Fatal("already orange preview was re-encoded")
			}
			if cached, err := reopened.CachedPreview(m.Hash); err != nil || cached != fallback {
				t.Fatal("failed to reuse offline thumbnail", cached, err)
			}
			if err := os.Remove(oldPath); err != nil {
				t.Fatal(err)
			}
			if fallback != oldPath && old.suffix != "-v5.png" {
				if err := os.Remove(fallback); err != nil {
					t.Fatal(err)
				}
			}
		})
	}

	if err := os.Rename(disconnected, s.Root); err != nil {
		t.Fatal(err)
	}
	settled(reopened)
	state = reopened.Snapshot()
	if !state.Online || state.Models[0].Hash != m.Hash || state.Models[0].PreviewVersion != PreviewFormatVersion {
		t.Fatal("same model did not acquire a fresh preview URL", state)
	}
	final, err := reopened.CachedPreview(m.Hash)
	if err != nil || final != target || !bytes.Equal(original, read(t, final)) {
		t.Fatal("fresh orange rendering did not replace the provisional preview", err)
	}
	// Another startup and periodic scan must reuse the final preview.
	cacheTime := time.Unix(5000, 0)
	if err := os.Chtimes(target, cacheTime, cacheTime); err != nil {
		t.Fatal(err)
	}
	reopened, err = New(s.Root, filepath.Dir(s.Cache))
	if err != nil || reopened.Snapshot().Models[0].PreviewVersion != PreviewFormatVersion {
		t.Fatal("missing cached preview version", err)
	}
	settled(reopened)
	if fi, err := os.Stat(target); err != nil || !fi.ModTime().Equal(cacheTime) {
		t.Fatal("replaced unchanged thumbnail", err)
	}
}
