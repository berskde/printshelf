package collection

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func photoPNG(t *testing.T, shade uint8) []byte {
	t.Helper()
	m := image.NewNRGBA(image.Rect(0, 0, 640, 320))
	m.Set(0, 0, color.NRGBA{R: shade, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, m); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func attach(t *testing.T, s *Store, rel string, images ...PhotoInput) []Photo {
	t.Helper()
	hash, err := digest(filepath.Join(s.Root, rel))
	if err != nil {
		t.Fatal(err)
	}
	photos, err := s.AddPhotos(rel, hash, images)
	if err != nil {
		t.Fatal(err)
	}
	return photos
}

func snapshotModel(t *testing.T, s *Store, rel string) Model {
	t.Helper()
	for _, model := range s.Snapshot().Models {
		if model.Path == rel {
			return model
		}
	}
	t.Fatalf("model %s missing from snapshot", rel)
	return Model{}
}

func TestSharedPhotoAlbum(t *testing.T) {
	s := store(t)
	const a, b = "drawer.3mf", "identical.3mf"
	for _, rel := range []string{a, b} {
		write(t, filepath.Join(s.Root, rel), fixture(t))
	}
	settled(s)
	hash := snapshotModel(t, s, a).Hash
	one := PhotoInput{Name: "C:\\Fotos\\Halter vorne.png", Data: photoPNG(t, 32)}
	two := PhotoInput{Name: "Detail.png", Data: photoPNG(t, 67)}
	photos := attach(t, s, a, one, two, one)
	if len(photos) != 2 || photos[0].Name != "Halter vorne.png" || photos[1].Name != two.Name {
		t.Fatal(photos)
	}
	if !slices.Equal(snapshotModel(t, s, a).Photos, photos) || len(snapshotModel(t, s, b).Photos) != 0 {
		t.Fatal("album leaked to identical variant")
	}
	if got := attach(t, s, b, one); len(got) != 1 || got[0].Path != photos[0].Path {
		t.Fatalf("expected shared resource, got %v", got)
	}

	client, err := New(s.Root, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	settled(client)
	if !slices.Equal(snapshotModel(t, client, a).Photos, photos) {
		t.Fatal("second client did not find portable album")
	}
	f, err := client.OpenPhoto(photos[0].Path, false)
	if err != nil {
		t.Fatal(err)
	}
	data, err := io.ReadAll(f)
	f.Close()
	if err != nil || !bytes.Equal(data, one.Data) {
		t.Fatalf("changed original: %v", err)
	}
	checkThumb := func() {
		t.Helper()
		f, err := client.OpenPhoto(photos[0].Path, true)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		im, err := jpeg.Decode(f)
		if err != nil || im.Bounds().Dx() != 512 || im.Bounds().Dy() != 256 {
			t.Fatalf("thumbnail: %v", err)
		}
		r, g, b, _ := im.At(32, 32).RGBA()
		if r < 0xf000 || g < 0xf000 || b < 0xf000 {
			t.Fatal("transparent image rendered with dark background")
		}
	}
	checkThumb()
	client.mountAvailable = func() error { return os.ErrNotExist }
	checkThumb()
	client.mountAvailable = nil
	previous := client.Snapshot()
	if _, err := client.SetCoverPhoto(a, hash, photos[1].Path); err != nil {
		t.Fatal(err)
	}
	if snapshotModel(t, client, a).Photos[0] != photos[1] || previous.Models[0].Photos[0] != photos[0] {
		t.Fatal("cover change did not preserve old snapshot")
	}
	// A different instance must merge against current metadata under the lock.
	got, err := s.RemovePhoto(a, hash, photos[0].Path)
	if err != nil || !slices.Equal(got, []Photo{photos[1]}) {
		t.Fatal(got, err)
	}
	change(t, s, "deleteModel", Request{Path: b, ExpectedHash: hash})
	if _, err := os.Stat(filepath.Join(s.Root, photos[0].Path)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("unreferenced image still in collection: %v", err)
	}
	if _, err := s.RemovePhoto(a, hash, photos[1].Path); err != nil {
		t.Fatal(err)
	}
	if len(snapshotModel(t, s, a).Photos) != 0 {
		t.Fatal("last photo still selected")
	}
	if _, err := os.Stat(s.PreviewPath(hash)); err != nil {
		t.Fatal("missing generated fallback", err)
	}
}

func TestPhotoAnnotationsFollowModelChanges(t *testing.T) {
	s := store(t)
	const source = "insert.3mf"
	write(t, filepath.Join(s.Root, source), fixture(t))
	photos := attach(t, s, source, PhotoInput{"insert.png", photoPNG(t, 128)})
	settled(s)
	change(t, s, "category", Request{Name: "Boxes"})
	change(t, s, "move", Request{Path: source, Folder: "Boxes"})
	change(t, s, "rename", Request{Path: "Boxes/" + source, Name: "tray.3mf"})
	if err := os.Rename(filepath.Join(s.Root, "Boxes/tray.3mf"), filepath.Join(s.Root, "holder.3mf")); err != nil {
		t.Fatal(err)
	}
	settled(s)
	if !slices.Equal(snapshotModel(t, s, "holder.3mf").Photos, photos) {
		t.Fatal("rename lost album")
	}
	replaced := filepath.Join(t.TempDir(), "updated.3mf")
	write(t, replaced, read(t, "../rebuilt/testdata/bin-false.3mf"))
	change(t, s, "import", Request{Source: replaced, Name: "holder.3mf", Replace: true})
	settled(s)
	if !slices.Equal(snapshotModel(t, s, "holder.3mf").Photos, photos) {
		t.Fatal("replacement lost album")
	}

	newBytes := read(t, replaced)
	if err := os.Rename(filepath.Join(s.Root, "holder.3mf"), filepath.Join(s.Root, "a.3mf")); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(s.Root, "b.3mf"), newBytes)
	settled(s)
	for _, m := range s.Snapshot().Models {
		if len(m.Photos) != 0 {
			t.Fatal("ambiguous external rename assigned album", m.Path)
		}
	}
}

func TestPhotoAnnotationsOnSTLConversion(t *testing.T) {
	s := store(t)
	stl := tetrahedronSTL()
	write(t, filepath.Join(s.Root, "holder.stl"), stl)
	photos := attach(t, s, "holder.stl", PhotoInput{"holder.png", photoPNG(t, 152)})
	change(t, s, "convert", Request{Path: "holder.stl", Name: "holder.3mf", Unit: "mm"})
	settled(s)
	if !slices.Equal(snapshotModel(t, s, "holder.3mf").Photos, photos) {
		t.Fatal("conversion lost the source album")
	}
	write(t, filepath.Join(s.Root, "duplicate.stl"), stl)
	extra := attach(t, s, "duplicate.stl", PhotoInput{"detail.png", photoPNG(t, 190)})
	if result := change(t, s, "convert", Request{Path: "duplicate.stl", Name: "holder.3mf", Unit: "mm"}).(Result); result.Status != "duplicate" {
		t.Fatal(result)
	}
	settled(s)
	if got := snapshotModel(t, s, "holder.3mf").Photos; !slices.Equal(got, []Photo{photos[0], extra[0]}) {
		t.Fatal("duplicate conversion lost source or target album", got)
	}
}

func TestPhotoValidationAndStaleSelection(t *testing.T) {
	s := store(t)
	const rel = "model.3mf"
	write(t, filepath.Join(s.Root, rel), fixture(t))
	hash, err := digest(filepath.Join(s.Root, rel))
	if err != nil {
		t.Fatal(err)
	}
	imageData := photoPNG(t, 128)
	for _, bad := range [][]byte{[]byte("<svg/>"), imageData[:len(imageData)/2], make([]byte, MaxPhotoBytes+1)} {
		if _, err := s.AddPhotos(rel, hash, []PhotoInput{{"good.png", imageData}, {"bad.png", bad}}); err == nil {
			t.Fatal("invalid batch admitted")
		}
	}
	if _, err := os.Stat(filepath.Join(s.Root, photoDirectory)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("invalid batch wrote an original: %v", err)
	}
	write(t, filepath.Join(s.Root, rel), read(t, "../rebuilt/testdata/bin-false.3mf"))
	if _, err := s.AddPhotos(rel, hash, []PhotoInput{{"good.png", imageData}}); !errors.Is(err, ErrPhotoModelChanged) {
		t.Fatal("accepted stale selection", err)
	}
	rs, err := s.records()
	if err != nil || len(rs) != 0 {
		t.Fatal(rs, err)
	}
	a := attach(t, s, rel, PhotoInput{"good.png", imageData})[0]
	currentHash, _ := digest(filepath.Join(s.Root, rel))
	if _, err := s.RemovePhoto(rel, hash, a.Path); !errors.Is(err, ErrPhotoModelChanged) {
		t.Fatal(err)
	}
	badRef := ".printshelf-images/" + strings.Repeat("a", 64) + ".png"
	if _, err := s.SetCoverPhoto(rel, currentHash, badRef); err == nil {
		t.Fatal("set an unrelated cover")
	}
	for _, ref := range []string{rel, "../model.3mf", ".printshelf-images/../../out.png", path.Base(a.Path)} {
		if _, err := s.OpenPhoto(ref, false); err == nil {
			t.Fatalf("accepted unrelated path %q", ref)
		}
	}
	p := filepath.Join(s.Root, a.Path)
	write(t, p, []byte("modified"))
	if _, err := s.OpenPhoto(a.Path, false); err == nil {
		t.Fatal("served substituted original")
	}
	if _, err := s.RemovePhoto(rel, currentHash, a.Path); err != nil {
		t.Fatal(err)
	}
	if got := string(read(t, p)); got != "modified" {
		t.Fatal("deleted another file")
	}
}

func TestPhotosRejectLinkedResources(t *testing.T) {
	s := store(t)
	write(t, filepath.Join(s.Root, "model.stl"), []byte("fixture"))
	hash, _ := digest(filepath.Join(s.Root, "model.stl"))
	external := t.TempDir()
	if err := os.Symlink(external, filepath.Join(s.Root, photoDirectory)); err != nil {
		t.Skip(err)
	}
	if _, err := s.AddPhotos("model.stl", hash, []PhotoInput{{"image.png", photoPNG(t, 88)}}); err == nil {
		t.Fatal("wrote into symlink directory")
	}
	files, err := os.ReadDir(external)
	if err != nil || len(files) != 0 {
		t.Fatal(files, err)
	}
}

func TestPhotoRenameOnReadOnlyCollection(t *testing.T) {
	s := store(t)
	const old, new = "model.3mf", "renamed.3mf"
	write(t, filepath.Join(s.Root, old), fixture(t))
	photos := attach(t, s, old, PhotoInput{"Front.png", photoPNG(t, 200)})
	settled(s)
	if err := os.Rename(filepath.Join(s.Root, old), filepath.Join(s.Root, new)); err != nil {
		t.Fatal(err)
	}
	// A directory in place of the writable lock file fails regardless of the
	// current user's filesystem privileges. Browsing must still be possible.
	lock := filepath.Join(s.Root, ".printshelf.lock")
	if err := os.Remove(lock); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(lock, 0755); err != nil {
		t.Fatal(err)
	}
	settled(s)
	s.Scan()
	if !slices.Equal(snapshotModel(t, s, new).Photos, photos) {
		t.Fatal("read-only rename lost visible photos")
	}
	records, err := s.records()
	if err != nil || len(records[old].Photos) != 1 {
		t.Fatal("read-only scan changed metadata", err)
	}
	// Restart while the read-only share is still mounted.
	s, err = New(s.Root, filepath.Dir(s.Cache))
	if err != nil {
		t.Fatal(err)
	}
	settled(s)
	if !slices.Equal(snapshotModel(t, s, new).Photos, photos) {
		t.Fatal("lost pending rename after restart")
	}
	if err := os.Remove(lock); err != nil {
		t.Fatal(err)
	}
	s.Scan()
	records, err = s.records()
	if err != nil || !slices.Equal(records[new].Photos, photos) {
		t.Fatal("writable scan did not persist pending rename", err)
	}
}
