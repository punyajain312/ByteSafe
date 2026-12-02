// Package storage keeps file contents on disk, named by their SHA-256 hash.
// Naming by content hash is what makes deduplication work: two uploads with
// identical bytes map to the same file on disk.
package storage

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
)

var hashPattern = regexp.MustCompile(`^[0-9a-f]{64}$`)

type Local struct {
	dir string
	// thumbSlots limits how many thumbnails are generated at the same time.
	thumbSlots chan struct{}
}

func NewLocal(dir string) (*Local, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	return &Local{dir: dir, thumbSlots: make(chan struct{}, 2)}, nil
}

// Staged is an upload that has been written to a temp file and hashed, but
// not yet made visible under its final name.
type Staged struct {
	Hash string
	Size int64
	// Head is the first bytes of the content, used to detect its real type.
	Head []byte
	tmp  string
}

// Stage streams r to a temp file while hashing it, so a large upload is never
// held in memory.
func (l *Local) Stage(r io.Reader) (*Staged, error) {
	tmp, err := os.CreateTemp(l.dir, "upload-*.tmp")
	if err != nil {
		return nil, err
	}
	defer tmp.Close()

	head := make([]byte, 512)
	n, err := io.ReadFull(r, head)
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		os.Remove(tmp.Name())
		return nil, err
	}
	head = head[:n]

	h := sha256.New()
	w := io.MultiWriter(tmp, h)
	if _, err := w.Write(head); err != nil {
		os.Remove(tmp.Name())
		return nil, err
	}
	rest, err := io.Copy(w, r)
	if err != nil {
		os.Remove(tmp.Name())
		return nil, err
	}
	return &Staged{Hash: hex.EncodeToString(h.Sum(nil)), Size: int64(n) + rest, Head: head, tmp: tmp.Name()}, nil
}

// Exists reports whether the bytes for hash are on disk.
func (l *Local) Exists(hash string) bool {
	_, err := os.Stat(filepath.Join(l.dir, hash))
	return err == nil && hashPattern.MatchString(hash)
}

// Commit moves a staged upload to its final, hash-named location.
// Rename is atomic on one filesystem, so readers never see a half-written file.
func (l *Local) Commit(s *Staged) error {
	return os.Rename(s.tmp, filepath.Join(l.dir, s.Hash))
}

// Discard throws away a staged upload (for example, a duplicate).
func (l *Local) Discard(s *Staged) {
	os.Remove(s.tmp)
}

func (l *Local) Open(hash string) (*os.File, error) {
	// The hash comes from our own database, but validate it anyway so this
	// can never be turned into a path-traversal read.
	if !hashPattern.MatchString(hash) {
		return nil, errors.New("invalid blob hash")
	}
	return os.Open(filepath.Join(l.dir, hash))
}

// Remove deletes stored bytes. A blob that is already gone is not an error.
func (l *Local) Remove(hash string) error {
	if !hashPattern.MatchString(hash) {
		return errors.New("invalid blob hash")
	}
	os.Remove(filepath.Join(l.dir, "thumbs", hash+".jpg")) // its preview, if any
	err := os.Remove(filepath.Join(l.dir, hash))
	if os.IsNotExist(err) {
		return nil
	}
	return err
}
