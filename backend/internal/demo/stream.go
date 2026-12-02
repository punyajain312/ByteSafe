package demo

import (
	"io"

	"github.com/punyajain312/bytesafe/backend/internal/storage"
)

// stream connects a generator (which writes) to storage (which reads) with
// an in-memory pipe, then hands the staged result to done.
func stream(write func(io.Writer) error, done func(*storage.Staged) error, blobs *storage.Local) error {
	pr, pw := io.Pipe()
	go func() {
		pw.CloseWithError(write(pw)) // a nil error closes the pipe normally
	}()
	staged, err := blobs.Stage(pr)
	if err != nil {
		pr.CloseWithError(err) // unblock the generator if staging failed
		return err
	}
	return done(staged)
}
