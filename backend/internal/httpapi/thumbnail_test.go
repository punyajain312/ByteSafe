package httpapi_test

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"net/http"
	"os"
	"path/filepath"
	"testing"
)

func pngBytes(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.RGBA{uint8(x % 256), uint8(y % 256), 120, 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestThumbnails(t *testing.T) {
	a := newApp(t)
	alice, bob := a.signup("alice"), a.signup("bob")
	pic := a.upload(alice.Token, "wide.png", pngBytes(t, 1200, 600))
	doc := a.upload(alice.Token, "notes.txt", []byte("not a picture"))
	fake := a.upload(alice.Token, "broken.png", []byte("this is not really a PNG"))

	res := a.req("GET", "/files/"+pic+"/thumbnail").as(alice.Token).do().expect("thumbnail", http.StatusOK)
	eq(t, "content type", res.Header.Get("Content-Type"), "image/jpeg")
	thumb, err := jpeg.Decode(bytes.NewReader(res.Body))
	if err != nil {
		t.Fatalf("thumbnail is not a JPEG: %v", err)
	}
	// Scaled to fit 480 on the long side, keeping the 2:1 shape.
	eq(t, "width", thumb.Bounds().Dx(), 480)
	eq(t, "height", thumb.Bounds().Dy(), 240)

	// The second request is served from the cached file.
	cached, _ := filepath.Glob(filepath.Join(a.dir, "thumbs", "*.jpg"))
	eq(t, "cached previews", len(cached), 1)
	again := a.req("GET", "/files/"+pic+"/thumbnail").as(alice.Token).do().expect("thumbnail again", http.StatusOK)
	if !bytes.Equal(again.Body, res.Body) {
		t.Error("cached thumbnail differs from the first one")
	}

	a.req("GET", "/files/"+doc+"/thumbnail").as(alice.Token).do().expect("thumbnail of a text file", http.StatusNotFound)
	a.req("GET", "/files/"+fake+"/thumbnail").as(alice.Token).do().expect("thumbnail of a fake image", http.StatusNotFound)
	a.req("GET", "/files/"+pic+"/thumbnail").as(bob.Token).do().expect("another user's image", http.StatusNotFound)
	a.req("GET", "/files/"+pic+"/thumbnail").do().expect("no token", http.StatusUnauthorized)

	// Public previews need no sign-in and do not count as downloads.
	var link struct {
		ShareID string `json:"share_id"`
	}
	a.req("GET", "/public/files/"+pic+"/thumbnail").do().expect("private file via the public route", http.StatusNotFound)
	a.req("PUT", "/files/"+pic+"/public").as(alice.Token).do().expect("publish", http.StatusOK).decode(&link)
	a.req("GET", "/public/files/"+link.ShareID+"/thumbnail").do().expect("public thumbnail", http.StatusOK)
	eq(t, "download count", a.count(`SELECT download_count FROM public_files`), 0)

	// Deleting the last copy removes the preview with the bytes.
	a.req("DELETE", "/files/"+pic).as(alice.Token).do().expect("delete", http.StatusNoContent)
	if _, err := os.Stat(cached[0]); !os.IsNotExist(err) {
		t.Errorf("preview still on disk after its file was deleted")
	}
}

func TestMeta(t *testing.T) {
	a := newApp(t)
	var meta struct {
		MaxUploadBytes int64 `json:"max_upload_bytes"`
		Demo           any   `json:"demo"`
	}
	a.req("GET", "/meta").do().expect("meta", http.StatusOK).decode(&meta)
	eq(t, "max_upload_bytes", meta.MaxUploadBytes, int64(1<<20))
	if meta.Demo != nil {
		t.Errorf("demo credentials offered when demo data is off: %v", meta.Demo)
	}
}
