package storage

import (
	"errors"
	"image"
	_ "image/gif" // register decoders
	"image/jpeg"
	_ "image/png"
	"os"
	"path/filepath"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

const (
	thumbnailMaxSide = 480
	// Decoding holds the whole picture in memory: about 4 bytes per pixel.
	// 24 megapixels is roughly 96 MB, which a small server can still afford.
	thumbnailMaxPixels = 24_000_000
)

// ErrNoThumbnail means the blob is not an image this server can shrink.
var ErrNoThumbnail = errors.New("no thumbnail for this file")

// Thumbnail opens a small JPEG preview of an image blob, creating it on first
// use. Previews are cached next to the blobs, named by the same content hash,
// so identical images share one preview just as they share one blob.
func (l *Local) Thumbnail(hash string) (*os.File, error) {
	if !hashPattern.MatchString(hash) {
		return nil, errors.New("invalid blob hash")
	}
	path := filepath.Join(l.dir, "thumbs", hash+".jpg")
	if f, err := os.Open(path); err == nil {
		return f, nil
	}

	// Only a couple of images are decoded at once, to bound memory use.
	l.thumbSlots <- struct{}{}
	defer func() { <-l.thumbSlots }()

	// Another request may have made it while this one waited for a slot.
	if f, err := os.Open(path); err == nil {
		return f, nil
	}
	if err := l.makeThumbnail(hash, path); err != nil {
		return nil, err
	}
	return os.Open(path)
}

func (l *Local) makeThumbnail(hash, path string) error {
	src, err := os.Open(filepath.Join(l.dir, hash))
	if err != nil {
		return err
	}
	defer src.Close()

	// Read just the header first: refuse huge images before decoding them.
	cfg, _, err := image.DecodeConfig(src)
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width*cfg.Height > thumbnailMaxPixels {
		return ErrNoThumbnail
	}
	if _, err := src.Seek(0, 0); err != nil {
		return err
	}
	img, _, err := image.Decode(src)
	if err != nil {
		return ErrNoThumbnail
	}

	// Fit inside a square of thumbnailMaxSide, never enlarging.
	w, h := cfg.Width, cfg.Height
	if longest := max(w, h); longest > thumbnailMaxSide {
		w, h = max(w*thumbnailMaxSide/longest, 1), max(h*thumbnailMaxSide/longest, 1)
	}
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	// Transparent areas would turn black in a JPEG; start from white.
	draw.Draw(dst, dst.Bounds(), image.White, image.Point{}, draw.Src)
	draw.ApproxBiLinear.Scale(dst, dst.Bounds(), img, img.Bounds(), draw.Over, nil)

	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	// Write to a temp file and rename, so a half-written preview is never served.
	tmp, err := os.CreateTemp(filepath.Dir(path), "thumb-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if err := jpeg.Encode(tmp, dst, &jpeg.Options{Quality: 82}); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
