package collection

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	_ "image/png"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

const (
	MaxPhotoBytes  = 16 << 20
	MaxPhotoBatch  = 12
	maxPhotoPixels = 64_000_000
	photoDirectory = ".printshelf-images"
	thumbnailEdge  = 512
)

var (
	ErrPhotoModelChanged = errors.New("Das Modell wurde geändert oder verschoben. Bitte erneut öffnen.")
	photoPathPattern     = regexp.MustCompile(`^\.printshelf-images/[0-9a-f]{64}\.(jpg|png|webp)$`)
)

type Photo struct {
	Path string `json:"path"`
	Name string `json:"name"`
}

type PhotoInput struct {
	Name string
	Data []byte
}

func photoIndex(photos []Photo, ref string) int {
	return slices.IndexFunc(photos, func(p Photo) bool { return p.Path == ref })
}

// The first photo is the cover. Keep the target's cover and stable order when
// an STL and an existing 3MF are consolidated into one variant.
func mergePhotos(existing, added []Photo) []Photo {
	result := slices.Clone(existing)
	for _, photo := range added {
		if photoIndex(result, photo.Path) < 0 {
			result = append(result, photo)
		}
	}
	return result
}

func decodePhoto(data []byte) (image.Image, string, error) {
	if len(data) > MaxPhotoBytes {
		return nil, "", errors.New("Eine Bilddatei darf höchstens 16 MiB groß sein")
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || (format != "jpeg" && format != "png" && format != "webp") {
		return nil, "", errors.New("Bitte ein JPEG-, PNG- oder WebP-Bild auswählen")
	}
	if cfg.Width < 1 || cfg.Height < 1 || cfg.Width > maxPhotoPixels/cfg.Height {
		return nil, "", errors.New("Ein Bild darf höchstens 64 Megapixel haben")
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, "", errors.New("Die Bilddatei ist unvollständig oder beschädigt")
	}
	if format == "jpeg" {
		format = "jpg"
	}
	return img, format, nil
}

func thumbnailData(img image.Image, original []byte) ([]byte, error) {
	size := img.Bounds().Size()
	longest := max(size.X, size.Y)
	if longest > thumbnailEdge {
		size.X = max(1, size.X*thumbnailEdge/longest)
		size.Y = max(1, size.Y*thumbnailEdge/longest)
	}
	dst := image.NewRGBA(image.Rectangle{Max: size})
	draw.Draw(dst, dst.Bounds(), image.White, image.Point{}, draw.Src)
	draw.ApproxBiLinear.Scale(dst, dst.Bounds(), img, img.Bounds(), draw.Over, nil)
	var out bytes.Buffer
	err := jpeg.Encode(&out, orientedPhotoThumbnail(dst, original), &jpeg.Options{Quality: 86})
	return out.Bytes(), err
}

func (s *Store) photoThumbnailPath(ref string) string {
	return filepath.Join(s.Cache, "photo-v1-"+path.Base(ref)+".jpg")
}

func makePhoto(input PhotoInput, ext string) Photo {
	// Keep only the display name. It is never used as a path on disk.
	name := path.Base(strings.ReplaceAll(input.Name, "\\", "/"))
	name = strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, name))
	if !validName(name) || len(name) > 255 {
		name = "Bild." + ext
	}
	return Photo{Path: fmt.Sprintf("%s/%x.%s", photoDirectory, sha256.Sum256(input.Data), ext), Name: name}
}

func (s *Store) photoDirectory(create bool) (*os.Root, error) {
	root, err := os.OpenRoot(s.Root)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	if create {
		if err := root.Mkdir(photoDirectory, 0755); err != nil && !errors.Is(err, os.ErrExist) {
			return nil, err
		}
	}
	info, err := root.Lstat(photoDirectory)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, errors.New("Das Bildverzeichnis ist kein regulärer Ordner")
	}
	dir, err := root.OpenRoot(photoDirectory)
	if err != nil {
		return nil, err
	}
	current, err := dir.Stat(".")
	if err != nil || !os.SameFile(info, current) {
		dir.Close()
		return nil, errors.New("Das Bildverzeichnis wurde ausgetauscht")
	}
	return dir, nil
}

// Files in the collection may also be edited in a file manager. Only expose
// regular files with the exact content identified in the model record.
func openPhotoFile(dir *os.Root, ref string) (*os.File, error) {
	name := path.Base(ref)
	info, err := dir.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > MaxPhotoBytes {
		return nil, errors.New("Ungültige Bilddatei in der Sammlung")
	}
	f, err := dir.Open(name)
	if err != nil {
		return nil, err
	}
	current, err := f.Stat()
	if err == nil && !os.SameFile(info, current) {
		err = errors.New("Die Bilddatei wurde ausgetauscht")
	}
	if err == nil {
		var h string
		h, err = digestReader(io.LimitReader(f, MaxPhotoBytes+1))
		if err == nil && h != strings.TrimSuffix(name, path.Ext(name)) {
			err = errors.New("Die gespeicherte Bilddatei wurde geändert")
		}
	}
	if err == nil {
		_, err = f.Seek(0, io.SeekStart)
	}
	if err != nil {
		f.Close()
		return nil, err
	}
	return f, nil
}

func (s *Store) OpenPhoto(ref string, thumbnail bool) (*os.File, error) {
	if !photoPathPattern.MatchString(ref) {
		return nil, errors.New("Ungültiger Bildpfad")
	}
	if thumbnail {
		if f, err := os.Open(s.photoThumbnailPath(ref)); !errors.Is(err, os.ErrNotExist) {
			return f, err
		}
		// Limit peak memory when a second computer builds many thumbnails at once.
		s.photoDecode.Lock()
		defer s.photoDecode.Unlock()
		if f, err := os.Open(s.photoThumbnailPath(ref)); !errors.Is(err, os.ErrNotExist) {
			return f, err
		}
	}
	if err := s.Available(); err != nil {
		return nil, err
	}
	dir, err := s.photoDirectory(false)
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	f, err := openPhotoFile(dir, ref)
	if err != nil || !thumbnail {
		return f, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, MaxPhotoBytes+1))
	if err != nil {
		return nil, err
	}
	img, ext, err := decodePhoto(data)
	if err != nil {
		return nil, err
	}
	if path.Ext(ref) != "."+ext {
		return nil, errors.New("Unpassendes Bildformat")
	}
	thumb, err := thumbnailData(img, data)
	if err != nil {
		return nil, err
	}
	target := s.photoThumbnailPath(ref)
	if err := atomicWrite(target, thumb); err != nil {
		return nil, err
	}
	return os.Open(target)
}

// Install via a temporary file in the same directory. A second instance holds
// the same collection write lock, and readers only see complete originals.
func storePhotoFile(dir *os.Root, ref string, data []byte) (bool, error) {
	f, err := openPhotoFile(dir, ref)
	if err == nil {
		return false, f.Close()
	}
	if !errors.Is(err, os.ErrNotExist) {
		return false, err
	}
	temp := ".upload-" + rand.Text()
	f, err = dir.OpenFile(temp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
	if err != nil {
		return false, err
	}
	defer dir.Remove(temp)
	_, err = f.Write(data)
	if err = errors.Join(err, f.Sync(), f.Close()); err != nil {
		return false, err
	}
	if err := dir.Rename(temp, path.Base(ref)); err != nil {
		return false, err
	}
	return true, nil
}

// Called under both write locks, after committing the last reference removal.
// A modified or substituted file is left for its owner.
func (s *Store) discardUnusedPhotos(records map[string]Record, candidates []Photo) {
	if len(candidates) == 0 {
		return
	}
	dir, err := s.photoDirectory(false)
	if err != nil {
		return
	}
	defer dir.Close()
	for _, p := range candidates {
		if !photoPathPattern.MatchString(p.Path) {
			continue
		}
		used := false
		for _, r := range records {
			if photoIndex(r.Photos, p.Path) >= 0 {
				used = true
				break
			}
		}
		if used {
			continue
		}
		f, err := openPhotoFile(dir, p.Path)
		if err != nil {
			continue
		}
		f.Close()
		_ = dir.Remove(path.Base(p.Path))
	}
}

func (s *Store) preparePhoto(input PhotoInput) (Photo, []byte, error) {
	s.photoDecode.Lock()
	defer s.photoDecode.Unlock()
	img, ext, err := decodePhoto(input.Data)
	if err != nil {
		return Photo{}, nil, err
	}
	thumb, err := thumbnailData(img, input.Data)
	return makePhoto(input, ext), thumb, err
}

func (s *Store) AddPhotos(rel, expectedHash string, images []PhotoInput) ([]Photo, error) {
	if len(images) == 0 || len(images) > MaxPhotoBatch {
		return nil, errors.New("Bitte ein bis zwölf Bilder auf einmal auswählen")
	}
	photos := make([]Photo, 0, len(images))
	thumbs := make(map[string][]byte)
	for _, input := range images {
		p, thumb, err := s.preparePhoto(input)
		if err != nil {
			return nil, err
		}
		photos = append(photos, p)
		thumbs[p.Path] = thumb
	}
	updated, err := s.editPhotos(rel, expectedHash, func(existing []Photo) ([]Photo, []Photo, error) {
		dir, err := s.photoDirectory(true)
		if err != nil {
			return nil, nil, err
		}
		defer dir.Close()
		var created []Photo
		for i, p := range photos {
			added, err := storePhotoFile(dir, p.Path, images[i].Data)
			if err != nil {
				return nil, created, err
			}
			if added {
				created = append(created, p)
			}
		}
		return mergePhotos(existing, photos), created, nil
	})
	if err == nil {
		for ref, thumb := range thumbs {
			// Another computer can also rebuild this local cache from the original.
			_ = atomicWrite(s.photoThumbnailPath(ref), thumb)
		}
	}
	return updated, err
}

func (s *Store) SetCoverPhoto(rel, expectedHash, ref string) ([]Photo, error) {
	return s.editPhotos(rel, expectedHash, func(existing []Photo) ([]Photo, []Photo, error) {
		i := photoIndex(existing, ref)
		if i < 0 || !photoPathPattern.MatchString(ref) {
			return nil, nil, errors.New("Das Bild gehört nicht zu diesem Modell")
		}
		cover := existing[i]
		copy(existing[1:i+1], existing[:i])
		existing[0] = cover
		return existing, nil, nil
	})
}

func (s *Store) RemovePhoto(rel, expectedHash, ref string) ([]Photo, error) {
	return s.editPhotos(rel, expectedHash, func(existing []Photo) ([]Photo, []Photo, error) {
		i := photoIndex(existing, ref)
		if i < 0 {
			return nil, nil, errors.New("Das Bild gehört nicht zu diesem Modell")
		}
		return slices.Delete(existing, i, i+1), nil, nil
	})
}

func (s *Store) editPhotos(rel, expectedHash string, edit func([]Photo) (updated, created []Photo, err error)) ([]Photo, error) {
	s.disk.Lock()
	defer s.disk.Unlock()
	defer s.Wake()
	lock, err := s.writeLock()
	if err != nil {
		return nil, err
	}
	defer lock.Close()
	if err := s.checkProjectFiles(rel); err != nil {
		return nil, err
	}
	file, err := s.modelFile(rel)
	if err != nil {
		return nil, err
	}
	info, err := os.Lstat(file)
	if errors.Is(err, os.ErrNotExist) {
		return nil, ErrPhotoModelChanged
	}
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || expectedHash == "" {
		return nil, ErrPhotoModelChanged
	}
	records, err := s.records()
	if err != nil {
		return nil, err
	}
	record := records[rel]
	updated, created, err := edit(slices.Clone(record.Photos))
	if err == nil {
		var h string
		h, err = digest(file)
		if errors.Is(err, os.ErrNotExist) || err == nil && h != expectedHash {
			err = ErrPhotoModelChanged
		}
	}
	if err != nil {
		s.discardUnusedPhotos(records, created)
		return nil, err
	}
	previous := record.Photos
	record.Photos = updated
	if record.Hash != expectedHash {
		record.Source = ""
	}
	record.Hash = expectedHash
	if !slices.Equal(previous, updated) || len(created) != 0 {
		records[rel] = record
		if err := s.saveRecords(records); err != nil {
			record.Photos = previous
			records[rel] = record
			s.discardUnusedPhotos(records, created)
			return nil, err
		}
		s.discardUnusedPhotos(records, previous)
	}
	state := s.Snapshot()
	state.Models = slices.Clone(state.Models)
	for i, m := range state.Models {
		if m.Path == rel && m.Hash == expectedHash {
			state.Models[i].Photos = slices.Clone(updated)
			s.mu.Lock()
			s.state = state
			s.mu.Unlock()
			_ = s.saveIndex(state)
			break
		}
	}
	return updated, nil
}
