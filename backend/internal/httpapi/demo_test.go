package httpapi_test

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/punyajain312/bytesafe/backend/internal/demo"
	"github.com/punyajain312/bytesafe/backend/internal/storage"
)

func TestDemoData(t *testing.T) {
	a := newApp(t, func(o *options) { o.demo = true; o.maxUpload = 30 << 20 })
	blobs, err := storage.NewLocal(a.dir)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := demo.Ensure(ctx, a.db, blobs); err != nil {
		t.Fatalf("seed: %v", err)
	}

	people := a.count(`SELECT COUNT(*) FROM users WHERE email LIKE '%@demo.bytesafe.app'`)
	files := a.count(`SELECT COUNT(*) FROM files`)
	distinct := a.count(`SELECT COUNT(*) FROM file_blobs`)
	eq(t, "sample people", people, 15)
	if files < 150 || distinct < 100 || distinct >= files {
		t.Errorf("files = %d, distinct = %d; want over 150 files backed by 100 or more distinct contents", files, distinct)
	}
	// Believable savings: a real shared drive is neither all duplicates nor none.
	saved := a.count(`SELECT (100 * (1 - (SELECT SUM(size) FROM file_blobs)::float / (SELECT SUM(size) FROM files)))::int`)
	if saved < 25 || saved > 60 {
		t.Errorf("deduplication saves %d%%, want between 25%% and 60%%", saved)
	}
	eq(t, "blobs on disk", a.blobsOnDisk(), distinct)

	// The invariants the rest of the app relies on must hold for seeded rows.
	eq(t, "blobs whose ref_count is wrong",
		a.count(`SELECT COUNT(*) FROM file_blobs b WHERE ref_count <> (SELECT COUNT(*) FROM files f WHERE f.blob_id = b.id)`), 0)
	eq(t, "public files without a link row",
		a.count(`SELECT COUNT(*) FROM files f WHERE visibility = 'public' AND NOT EXISTS (SELECT 1 FROM public_files p WHERE p.file_id = f.id)`), 0)
	eq(t, "shared copies without an origin",
		a.count(`SELECT COUNT(*) FROM files WHERE visibility = 'shared' AND shared_from IS NULL`), 0)
	eq(t, "files dated in the future", a.count(`SELECT COUNT(*) FROM files WHERE created_at > NOW()`), 0)

	// Running it again changes nothing.
	if err := demo.Ensure(ctx, a.db, blobs); err != nil {
		t.Fatalf("second run: %v", err)
	}
	eq(t, "files after a second run", a.count(`SELECT COUNT(*) FROM files`), files)

	// A wiped disk (what a restart does on some hosts) is repaired.
	entries, _ := os.ReadDir(a.dir)
	for _, e := range entries {
		os.RemoveAll(filepath.Join(a.dir, e.Name()))
	}
	eq(t, "blobs after wiping the disk", a.blobsOnDisk(), 0)
	if err := demo.Ensure(ctx, a.db, blobs); err != nil {
		t.Fatalf("run after wipe: %v", err)
	}
	eq(t, "blobs restored", a.blobsOnDisk(), distinct)

	// The demo account works like any other user, except it is locked.
	var meta struct {
		Demo struct{ Email, Password string } `json:"demo"`
	}
	a.req("GET", "/meta").do().expect("meta", http.StatusOK).decode(&meta)
	visitor := a.login(meta.Demo.Email, meta.Demo.Password)
	mine := a.files(visitor.Token, "?owned=true")
	if mine.Total < 20 {
		t.Errorf("demo account has %d files, want at least 20", mine.Total)
	}
	if pictures := a.files(visitor.Token, "?owned=true&kind=image").Total; pictures < 6 {
		t.Errorf("demo account has %d pictures, want at least 6", pictures)
	}
	var own struct {
		SavedBytes int64 `json:"saved_bytes"`
	}
	a.req("GET", "/me/stats").as(visitor.Token).do().expect("demo account stats", http.StatusOK).decode(&own)
	if own.SavedBytes <= 0 {
		t.Error("demo account's own storage shows no deduplication")
	}
	if a.files(visitor.Token, "?visibility=shared").Total == 0 {
		t.Error("demo account has nothing under Shared with me")
	}
	a.req("GET", "/files/"+mine.Items[0].ID+"/download").as(visitor.Token).do().expect("download a sample file", http.StatusOK)
	for _, f := range a.files(visitor.Token, "?kind=image").Items[:1] {
		a.req("GET", "/files/"+f.ID+"/thumbnail").as(visitor.Token).do().expect("thumbnail of a sample image", http.StatusOK)
	}
	// Its password is public, so it may look but not change anything.
	target := mine.Items[0].ID
	changes := []struct {
		name string
		req  *request
	}{
		{"change password", a.req("POST", "/me/password").json(map[string]string{"current_password": meta.Demo.Password, "new_password": "something-else-1"})},
		{"rename account", a.req("PATCH", "/me").json(map[string]string{"name": "Hacked"})},
		{"rename file", a.req("PATCH", "/files/"+target).json(map[string]string{"filename": "x"})},
		{"delete file", a.req("DELETE", "/files/"+target)},
		{"bulk delete", a.req("POST", "/files/bulk").json(map[string]any{"ids": []string{target}, "action": "delete"})},
		{"publish", a.req("PUT", "/files/"+target+"/public")},
		{"unpublish", a.req("DELETE", "/files/"+target+"/public")},
		{"share", a.req("POST", "/files/"+target+"/shares").json(map[string]string{"email": "aarav.mehta@demo.bytesafe.app"})},
		{"revoke share", a.req("DELETE", "/files/"+target+"/shares?email=aarav.mehta@demo.bytesafe.app")},
	}
	for _, c := range changes {
		res := c.req.as(visitor.Token).do().expect("demo account: "+c.name, http.StatusForbidden)
		eq(t, c.name+" code", res.errorCode(), "demo_account")
	}
	a.uploadRaw(visitor.Token, "mine.txt", []byte("uploaded to the shared account")).expect("demo account: upload", http.StatusForbidden)
	eq(t, "demo files unchanged", a.files(visitor.Token, "?owned=true").Total, mine.Total)
	a.req("GET", "/admin/stats").as(visitor.Token).do().expect("demo account is not an admin", http.StatusForbidden)

	// Other sample people cannot be signed in to at all.
	a.req("POST", "/auth/login").json(map[string]string{"email": "aarav.mehta@demo.bytesafe.app", "password": "!"}).do().
		expect("sign in as another sample person", http.StatusUnauthorized)

	// The admin overview has something to show.
	var stats struct {
		SavedBytes   int64                 `json:"saved_bytes"`
		PublicCount  int                   `json:"public_count"`
		TopUsers     []any                 `json:"top_users"`
		RecentFiles  []any                 `json:"recent_files"`
		UploadsByDay []struct{ Count int } `json:"uploads_by_day"`
	}
	a.req("GET", "/admin/stats").as(a.admin().Token).do().expect("admin stats", http.StatusOK).decode(&stats)
	activeDays := 0
	for _, d := range stats.UploadsByDay {
		if d.Count > 0 {
			activeDays++
		}
	}
	if stats.SavedBytes <= 0 || stats.PublicCount != 16 || len(stats.TopUsers) != 5 || len(stats.RecentFiles) != 8 || activeDays < 15 {
		t.Errorf("thin admin stats: saved=%d public=%d top=%d recent=%d active_days=%d",
			stats.SavedBytes, stats.PublicCount, len(stats.TopUsers), len(stats.RecentFiles), activeDays)
	}
}
