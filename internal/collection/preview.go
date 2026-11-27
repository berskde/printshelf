package collection

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"io"
	"math"
	"os"
	"path/filepath"
	"printshelf/internal/mesh"
)

const previewWidth, previewHeight = 400, 280

// PreviewFormatVersion identifies the current thumbnail rendering in disk and WebView caches.
const PreviewFormatVersion = 6

// Tailwind orange-300 in sRGB, shared with the primary buttons and the 3D viewer.
var previewPigment = color.NRGBA{R: 255, G: 184, B: 106, A: 255}

func shaded(light float64) color.NRGBA {
	return color.NRGBA{
		R: uint8(math.Round(float64(previewPigment.R) * light)),
		G: uint8(math.Round(float64(previewPigment.G) * light)),
		B: uint8(math.Round(float64(previewPigment.B) * light)),
		A: 255,
	}
}

func (s *Store) PreviewPath(hash string) string {
	return filepath.Join(s.Cache, fmt.Sprintf("%s-v%d.png", hash, PreviewFormatVersion))
}

// Offline previews reconstructed from old pixels are provisional. A scan can
// recover the original lighting from the geometry when the share reconnects.
func (s *Store) CachedPreview(hash string) (string, error) {
	if decoded, err := hex.DecodeString(hash); err != nil || len(decoded) != sha256.Size {
		return "", errors.New("invalid thumbnail hash")
	}
	target := s.PreviewPath(hash)
	if _, err := os.Stat(target); !errors.Is(err, os.ErrNotExist) {
		return target, err
	}
	fallback := filepath.Join(s.Cache, fmt.Sprintf("%s-v%d-offline.png", hash, PreviewFormatVersion))
	if _, err := os.Stat(fallback); !errors.Is(err, os.ErrNotExist) {
		return fallback, err
	}
	// Prefer the matching orange original, then monochrome renders from geometry.
	stone := color.NRGBA{R: 166, G: 160, B: 155, A: 255}
	readErr := os.ErrNotExist
	for _, old := range []struct {
		suffix  string
		pigment color.NRGBA
	}{
		{"-v3.png", color.NRGBA{R: 255, G: 184, B: 106, A: 255}},
		{"-v5.png", stone},
		{".png", color.NRGBA{R: 174, G: 193, B: 204, A: 255}},
		{"-v2.png", color.NRGBA{R: 215, G: 140, B: 100, A: 255}},
		{"-v4-offline.png", stone},
		{"-v5-offline.png", stone},
		{"-v4.png", color.NRGBA{}}, // v4 stored the model's individual surface colors.
	} {
		file := filepath.Join(s.Cache, hash+old.suffix)
		preview, err := recolorPreview(file, fallback, old.pigment)
		if err == nil {
			return preview, nil
		}
		if !errors.Is(err, os.ErrNotExist) {
			readErr = err
		}
	}
	return "", readErr
}

func recolorPreview(file, fallback string, pigment color.NRGBA) (string, error) {
	legacy, err := os.Open(file)
	if err != nil {
		return "", err
	}
	defer legacy.Close()
	config, err := png.DecodeConfig(legacy)
	if err != nil {
		return "", err
	}
	if config.Width != previewWidth || config.Height != previewHeight {
		return "", fmt.Errorf("unexpected thumbnail dimensions %d × %d", config.Width, config.Height)
	}
	if _, err := legacy.Seek(0, io.SeekStart); err != nil {
		return "", err
	}
	source, err := png.Decode(legacy)
	if err != nil {
		return "", err
	}
	if pigment == previewPigment {
		return file, nil
	}
	img := image.NewNRGBA(source.Bounds())
	draw.Draw(img, img.Bounds(), source, source.Bounds().Min, draw.Src)
	for i := 0; i < len(img.Pix); i += 4 {
		if img.Pix[i+3] == 0 {
			continue
		}
		r, g, b := img.Pix[i], img.Pix[i+1], img.Pix[i+2]
		// Without the v4 source materials, approximate the shading within the
		// renderer's lighting range so even black surfaces stay visible.
		shade := .55 + .45*float64(max(r, g, b))/255
		if pigment.A != 0 {
			// Recover the shared light level from the quantized RGB channels.
			shade = min(1, max(float64(r)/float64(pigment.R), float64(g)/float64(pigment.G), float64(b)/float64(pigment.B)))
		}
		c := shaded(shade)
		img.Pix[i], img.Pix[i+1], img.Pix[i+2] = c.R, c.G, c.B
	}
	return fallback, writePreview(fallback, img)
}

type point struct{ x, y, z float64 }

func project(v [3]float32) point {
	x, y, z := float64(v[0]), float64(v[1]), float64(v[2])
	return point{.8*x + .6*y, .32*x - .427*y - .846*z, .508*x - .677*y + .534*z}
}
func edge(a, b point, x, y float64) float64 { return (b.x-a.x)*(y-a.y) - (b.y-a.y)*(x-a.x) }

// Orthographic triangle rasterization with a depth buffer preserves cavities and overhangs.
func preview(parts []mesh.Instance, file string) error {
	const w, h = previewWidth, previewHeight
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	depth := make([]float64, w*h)
	for i := range depth {
		depth[i] = math.Inf(-1)
	}
	x0, y0 := math.Inf(1), math.Inf(1)
	x1, y1 := -x0, -y0
	for _, p := range parts {
		for _, v := range p.Vertices {
			a := project(v)
			x0 = math.Min(x0, a.x)
			x1 = math.Max(x1, a.x)
			y0 = math.Min(y0, a.y)
			y1 = math.Max(y1, a.y)
		}
	}
	scale := math.Min((w-40)/math.Max(.001, x1-x0), (h-36)/math.Max(.001, y1-y0))
	for _, p := range parts {
		verts := make([]point, len(p.Vertices))
		for i, v := range p.Vertices {
			a := project(v)
			verts[i] = point{(a.x-(x0+x1)/2)*scale + w/2, (a.y-(y0+y1)/2)*scale + h/2, a.z * scale}
		}
		for _, t := range p.Triangles {
			a, b, c := verts[t[0]], verts[t[1]], verts[t[2]]
			area := edge(a, b, c.x, c.y)
			if math.Abs(area) < 1e-8 {
				continue
			}
			nx := (b.y-a.y)*(c.z-a.z) - (b.z-a.z)*(c.y-a.y)
			ny := (b.z-a.z)*(c.x-a.x) - (b.x-a.x)*(c.z-a.z)
			light := .55 + .45*math.Abs((-.38*nx-.71*ny+.59*area)/math.Sqrt(nx*nx+ny*ny+area*area))
			col := shaded(light)
			for y := max(0, int(math.Floor(min(a.y, b.y, c.y)))); y <= min(h-1, int(math.Ceil(max(a.y, b.y, c.y)))); y++ {
				for x := max(0, int(math.Floor(min(a.x, b.x, c.x)))); x <= min(w-1, int(math.Ceil(max(a.x, b.x, c.x)))); x++ {
					px, py := float64(x)+.5, float64(y)+.5
					u, v := edge(b, c, px, py)/area, edge(c, a, px, py)/area
					l := 1 - u - v
					if min(u, v, l) < 0 {
						continue
					}
					z := u*a.z + v*b.z + l*c.z
					if z >= depth[y*w+x] {
						depth[y*w+x] = z
						img.SetNRGBA(x, y, col)
					}
				}
			}
		}
	}
	return writePreview(file, img)
}

func writePreview(file string, img image.Image) error {
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return err
	}
	return atomicWrite(file, buf.Bytes())
}
