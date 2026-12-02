package server_test

// End-to-end tests: every test talks to the real HTTP handler backed by a real
// Postgres database. Set TEST_DB_DSN to a database that can be wiped, e.g.
//
//	TEST_DB_DSN='postgres://postgres:postgres@localhost:5432/bytesafe_test?sslmode=disable' go test ./...

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"balkanid-capstone/internal/config"
	"balkanid-capstone/internal/db"
	"balkanid-capstone/internal/server"
	"balkanid-capstone/migrations"

	"github.com/golang-jwt/jwt/v5"
)

const testSecret = "test-secret-that-is-at-least-32-bytes-long"

type app struct {
	t   *testing.T
	srv *httptest.Server
	db  *sql.DB
	dir string
}

func newApp(t *testing.T) *app {
	t.Helper()
	dsn := os.Getenv("TEST_DB_DSN")
	if dsn == "" {
		t.Skip("TEST_DB_DSN not set; skipping database tests")
	}
	database, err := db.Connect(dsn)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	// Start every test from an empty schema.
	if _, err := database.Exec(`DROP SCHEMA public CASCADE; CREATE SCHEMA public;`); err != nil {
		t.Fatalf("reset schema: %v", err)
	}
	if err := db.Migrate(database, migrations.FS); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	cfg := config.Config{
		JWTSecret:      []byte(testSecret),
		UploadDir:      t.TempDir(),
		PublicBaseURL:  "http://example.test",
		AllowedOrigins: []string{"http://localhost:5173"},
		MaxUploadBytes: 1 << 20,
		AdminEmail:     "root@example.com",
		AdminPassword:  "admin-password-1",
	}
	handler, err := server.New(cfg, database)
	if err != nil {
		t.Fatalf("server.New: %v", err)
	}
	srv := httptest.NewServer(handler)
	t.Cleanup(func() { srv.Close(); database.Close() })
	return &app{t: t, srv: srv, db: database, dir: cfg.UploadDir}
}

// do sends a request and returns status and body.
func (a *app) do(method, path, token string, body io.Reader, contentType string) (int, []byte) {
	a.t.Helper()
	req, err := http.NewRequest(method, a.srv.URL+path, body)
	if err != nil {
		a.t.Fatal(err)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		a.t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res.StatusCode, b
}

func (a *app) json(method, path, token string, payload interface{}) (int, []byte) {
	a.t.Helper()
	var body io.Reader
	if payload != nil {
		b, _ := json.Marshal(payload)
		body = bytes.NewReader(b)
	}
	return a.do(method, path, token, body, "application/json")
}

// user signs up and logs in, returning a token.
func (a *app) user(name string) string {
	a.t.Helper()
	email := name + "@example.com"
	if code, body := a.json("POST", "/signup", "", map[string]string{"name": name, "email": email, "password": "password-123"}); code != http.StatusCreated {
		a.t.Fatalf("signup %s: %d %s", name, code, body)
	}
	return a.login("/login", email, "password-123")
}

func (a *app) login(path, email, password string) string {
	a.t.Helper()
	code, body := a.json("POST", path, "", map[string]string{"email": email, "password": password})
	if code != http.StatusOK {
		a.t.Fatalf("login %s: %d %s", email, code, body)
	}
	var out struct{ Token string }
	json.Unmarshal(body, &out)
	return out.Token
}

func (a *app) upload(token, filename string, content []byte) int {
	a.t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	part, _ := mw.CreateFormFile("files", filename)
	part.Write(content)
	mw.Close()
	code, _ := a.do("POST", "/upload", token, &buf, mw.FormDataContentType())
	return code
}

type file struct {
	ID         string `json:"id"`
	Filename   string `json:"filename"`
	Visibility string `json:"visibility"`
	RefCount   int    `json:"ref_count"`
}

func (a *app) files(token string) []file {
	a.t.Helper()
	code, body := a.json("GET", "/files", token, nil)
	if code != http.StatusOK {
		a.t.Fatalf("list files: %d %s", code, body)
	}
	var out []file
	json.Unmarshal(body, &out)
	return out
}

func (a *app) count(query string, args ...interface{}) int {
	a.t.Helper()
	var n int
	if err := a.db.QueryRow(query, args...).Scan(&n); err != nil {
		a.t.Fatal(err)
	}
	return n
}

func (a *app) blobsOnDisk() int {
	a.t.Helper()
	entries, _ := os.ReadDir(a.dir)
	return len(entries)
}

func expect(t *testing.T, what string, got, want int) {
	t.Helper()
	if got != want {
		t.Errorf("%s: got %d, want %d", what, got, want)
	}
}

func TestSignupAndLogin(t *testing.T) {
	a := newApp(t)
	alice := map[string]string{"name": "alice", "email": "Alice@Example.com", "password": "password-123"}

	code, _ := a.json("POST", "/signup", "", alice)
	expect(t, "signup", code, http.StatusCreated)
	code, _ = a.json("POST", "/signup", "", alice)
	expect(t, "duplicate signup", code, http.StatusConflict)
	code, _ = a.json("POST", "/signup", "", map[string]string{"name": "bob", "email": "bob@example.com", "password": "short"})
	expect(t, "weak password", code, http.StatusBadRequest)
	code, _ = a.json("POST", "/signup", "", map[string]string{"name": "bob", "email": "not-an-email", "password": "password-123"})
	expect(t, "bad email", code, http.StatusBadRequest)

	// Email is case-insensitive at login.
	code, _ = a.json("POST", "/login", "", map[string]string{"email": "alice@example.com", "password": "password-123"})
	expect(t, "login", code, http.StatusOK)
	code, _ = a.json("POST", "/login", "", map[string]string{"email": "alice@example.com", "password": "wrong-password"})
	expect(t, "wrong password", code, http.StatusUnauthorized)
	code, _ = a.json("POST", "/login", "", map[string]string{"email": "nobody@example.com", "password": "password-123"})
	expect(t, "unknown user", code, http.StatusUnauthorized)
}

func TestForgedTokensAreRejected(t *testing.T) {
	a := newApp(t)
	claims := jwt.MapClaims{"user_id": "11111111-1111-1111-1111-111111111111", "role": "admin", "exp": time.Now().Add(time.Hour).Unix()}

	// The secret that used to be hardcoded in the source.
	oldSecret, _ := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte("supersecretkey"))
	// A token that claims to need no signature at all.
	unsigned, _ := jwt.NewWithClaims(jwt.SigningMethodNone, claims).SignedString(jwt.UnsafeAllowNoneSignatureType)
	// Right secret, wrong algorithm family.
	wrongAlg, _ := jwt.NewWithClaims(jwt.SigningMethodHS512, claims).SignedString([]byte(testSecret))
	// Right secret and algorithm, but already expired.
	expired, _ := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{"user_id": "x", "role": "admin", "exp": time.Now().Add(-time.Minute).Unix()}).SignedString([]byte(testSecret))

	for name, token := range map[string]string{"old hardcoded secret": oldSecret, "alg none": unsigned, "HS512": wrongAlg, "expired": expired, "garbage": "abc.def.ghi"} {
		code, _ := a.json("GET", "/admin/users", token, nil)
		expect(t, name, code, http.StatusUnauthorized)
	}
	code, _ := a.json("GET", "/files", "", nil)
	expect(t, "no token", code, http.StatusUnauthorized)
}

func TestAdminAccess(t *testing.T) {
	a := newApp(t)
	alice := a.user("alice")

	code, _ := a.json("GET", "/admin/users", alice, nil)
	expect(t, "normal user on admin route", code, http.StatusForbidden)
	code, _ = a.json("POST", "/admin/login", "", map[string]string{"email": "alice@example.com", "password": "password-123"})
	expect(t, "normal user on admin login", code, http.StatusUnauthorized)
	// The default admin that old migrations created must not exist.
	code, _ = a.json("POST", "/admin/login", "", map[string]string{"email": "admin@gmail.com", "password": "admin"})
	expect(t, "legacy default admin", code, http.StatusUnauthorized)

	admin := a.login("/admin/login", "root@example.com", "admin-password-1")
	code, body := a.json("GET", "/admin/users", admin, nil)
	expect(t, "admin lists users", code, http.StatusOK)
	if strings.Contains(string(body), "password") || strings.Contains(string(body), "$2a$") {
		t.Errorf("admin user list leaks password data: %s", body)
	}
}

func TestUploadDeduplicatesAndDownloads(t *testing.T) {
	a := newApp(t)
	alice, bob := a.user("alice"), a.user("bob")
	content := []byte("the same bytes uploaded three times")

	expect(t, "upload 1", a.upload(alice, "report.txt", content), http.StatusCreated)
	expect(t, "upload 2", a.upload(alice, "copy-of-report.txt", content), http.StatusCreated)
	expect(t, "upload 3", a.upload(bob, "bobs.txt", content), http.StatusCreated)
	expect(t, "upload other", a.upload(bob, "other.txt", []byte("different")), http.StatusCreated)

	expect(t, "blob rows", a.count(`SELECT COUNT(*) FROM file_blobs`), 2)
	expect(t, "ref_count of shared blob", a.count(`SELECT MAX(ref_count) FROM file_blobs`), 3)
	expect(t, "files on disk", a.blobsOnDisk(), 2)

	// Alice stored the same 35 bytes twice, so half her space is saved.
	_, body := a.json("GET", "/stats", alice, nil)
	var stats struct {
		TotalSize, UniqueSize int64
		SavingsPercent        float64 `json:"savings_percent"`
	}
	json.Unmarshal(body, &struct {
		TotalSize      *int64   `json:"total_size"`
		UniqueSize     *int64   `json:"unique_size"`
		SavingsPercent *float64 `json:"savings_percent"`
	}{&stats.TotalSize, &stats.UniqueSize, &stats.SavingsPercent})
	if stats.TotalSize != int64(2*len(content)) || stats.UniqueSize != int64(len(content)) || stats.SavingsPercent != 50 {
		t.Errorf("stats = %+v, want total=%d unique=%d savings=50", stats, 2*len(content), len(content))
	}

	// Owner gets the exact bytes back; anyone else gets 404.
	id := a.files(alice)[0].ID
	code, got := a.do("GET", "/files/download?id="+id, alice, nil, "")
	expect(t, "owner download", code, http.StatusOK)
	if !bytes.Equal(got, content) {
		t.Errorf("downloaded %q, want %q", got, content)
	}
	code, _ = a.do("GET", "/files/download?id="+id, bob, nil, "")
	expect(t, "other user download", code, http.StatusNotFound)
	code, _ = a.do("GET", "/files/download?id=not-a-uuid", alice, nil, "")
	expect(t, "malformed id", code, http.StatusBadRequest)

	// Deleting references one at a time removes the bytes only with the last.
	for _, f := range a.files(alice) {
		code, _ = a.do("DELETE", "/delete?id="+f.ID, alice, nil, "")
		expect(t, "delete", code, http.StatusNoContent)
	}
	expect(t, "files on disk after alice deletes", a.blobsOnDisk(), 2)
	for _, f := range a.files(bob) {
		a.do("DELETE", "/delete?id="+f.ID, bob, nil, "")
	}
	expect(t, "files on disk after everyone deletes", a.blobsOnDisk(), 0)
	expect(t, "blob rows after everyone deletes", a.count(`SELECT COUNT(*) FROM file_blobs`), 0)
}

func TestConcurrentUploadsOfSameContent(t *testing.T) {
	a := newApp(t)
	alice := a.user("alice")
	content := []byte("uploaded by many requests at once")

	const n = 12
	var wg sync.WaitGroup
	codes := make([]int, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			codes[i] = a.upload(alice, fmt.Sprintf("f%d.txt", i), content)
		}(i)
	}
	wg.Wait()

	for i, code := range codes {
		expect(t, fmt.Sprintf("upload %d", i), code, http.StatusCreated)
	}
	expect(t, "blob rows", a.count(`SELECT COUNT(*) FROM file_blobs`), 1)
	expect(t, "ref_count", a.count(`SELECT ref_count FROM file_blobs`), n)
	expect(t, "file rows", a.count(`SELECT COUNT(*) FROM files`), n)
	expect(t, "files on disk", a.blobsOnDisk(), 1)
}

func TestUploadSizeLimit(t *testing.T) {
	a := newApp(t)
	alice := a.user("alice")
	expect(t, "oversized upload", a.upload(alice, "big.bin", make([]byte, 2<<20)), http.StatusRequestEntityTooLarge)
	expect(t, "nothing stored", a.count(`SELECT COUNT(*) FROM files`), 0)
}

func TestUsersCannotTouchEachOthersFiles(t *testing.T) {
	a := newApp(t)
	alice, mallory := a.user("alice"), a.user("mallory")
	a.upload(alice, "private.txt", []byte("alice's secret"))
	id := a.files(alice)[0].ID

	attempts := []struct {
		name, method, path string
		payload            interface{}
	}{
		{"make public", "POST", "/share?id=" + id, nil},
		{"set visibility", "POST", "/files/visibility?id=" + id, map[string]string{"visibility": "public"}},
		{"bulk public", "POST", "/files/bulk", map[string]interface{}{"file_ids": []string{id}, "action": "public"}},
		{"bulk delete", "POST", "/files/bulk", map[string]interface{}{"file_ids": []string{id}, "action": "delete"}},
		{"delete", "DELETE", "/delete?id=" + id, nil},
		{"share with self", "POST", "/partial-public/share", map[string]string{"file_id": id, "email": "mallory@example.com"}},
		{"share via old route", "POST", "/share/user", map[string]string{"file_id": id, "email": "mallory@example.com"}},
		{"unshare", "DELETE", "/partial-public/unshare", map[string]string{"file_id": id, "email": "x@example.com"}},
	}
	for _, at := range attempts {
		code, body := a.json(at.method, at.path, mallory, at.payload)
		if code != http.StatusNotFound {
			t.Errorf("%s by another user: got %d %s, want 404", at.name, code, body)
		}
	}

	files := a.files(alice)
	if len(files) != 1 || files[0].Visibility != "private" {
		t.Errorf("alice's file changed: %+v", files)
	}
	expect(t, "mallory's files", len(a.files(mallory)), 0)
	expect(t, "public shares", a.count(`SELECT COUNT(*) FROM public_files`), 0)

	_, body := a.json("GET", "/partial-public/file?id="+id, mallory, nil)
	if strings.TrimSpace(string(body)) != "[]" {
		t.Errorf("another user can see share list: %s", body)
	}
}

func TestPublicSharing(t *testing.T) {
	a := newApp(t)
	alice := a.user("alice")
	content := []byte("hello, world")
	a.upload(alice, "hello.txt", content)
	id := a.files(alice)[0].ID

	code, body := a.json("POST", "/share?id="+id, alice, nil)
	expect(t, "share", code, http.StatusCreated)
	var share struct {
		ShareID string `json:"share_id"`
		Link    string `json:"link"`
	}
	json.Unmarshal(body, &share)
	if share.Link != "http://example.test/public/download?id="+share.ShareID {
		t.Errorf("share link = %q", share.Link)
	}
	// Sharing again is idempotent: same share id, still one row.
	_, body = a.json("POST", "/share?id="+id, alice, nil)
	var again struct {
		ShareID string `json:"share_id"`
	}
	json.Unmarshal(body, &again)
	if again.ShareID != share.ShareID {
		t.Errorf("second share gave a different id")
	}
	expect(t, "public rows", a.count(`SELECT COUNT(*) FROM public_files`), 1)

	// No token needed to list or download.
	_, body = a.json("GET", "/public/list", "", nil)
	if !strings.Contains(string(body), "hello.txt") {
		t.Errorf("public list missing file: %s", body)
	}
	for i := 0; i < 3; i++ {
		code, got := a.do("GET", "/public/download?id="+share.ShareID, "", nil, "")
		expect(t, "public download", code, http.StatusOK)
		if !bytes.Equal(got, content) {
			t.Errorf("public download returned %q", got)
		}
	}
	expect(t, "download count", a.count(`SELECT download_count FROM public_files`), 3)

	code, _ = a.json("POST", "/unshare?id="+id, alice, nil)
	expect(t, "unshare", code, http.StatusOK)
	code, _ = a.do("GET", "/public/download?id="+share.ShareID, "", nil, "")
	expect(t, "download after unshare", code, http.StatusNotFound)
	expect(t, "visibility after unshare", len(a.files(alice)), 1)
	if v := a.files(alice)[0].Visibility; v != "private" {
		t.Errorf("visibility after unshare = %q", v)
	}
}

func TestShareWithSpecificUser(t *testing.T) {
	a := newApp(t)
	alice, bob, carol := a.user("alice"), a.user("bob"), a.user("carol")
	content := []byte("for bob only")
	a.upload(alice, "for-bob.txt", content)
	id := a.files(alice)[0].ID
	share := map[string]string{"file_id": id, "email": "Bob@example.com"}

	code, _ := a.json("POST", "/partial-public/share", alice, map[string]string{"file_id": id, "email": "ghost@example.com"})
	expect(t, "share with unknown email", code, http.StatusNotFound)
	code, _ = a.json("POST", "/partial-public/share", alice, map[string]string{"file_id": id, "email": "alice@example.com"})
	expect(t, "share with yourself", code, http.StatusBadRequest)

	code, _ = a.json("POST", "/partial-public/share", alice, share)
	expect(t, "share", code, http.StatusOK)
	code, _ = a.json("POST", "/partial-public/share", alice, share)
	expect(t, "share twice", code, http.StatusOK)

	// Bob has exactly one copy, backed by the same blob (stored once).
	bobFiles := a.files(bob)
	if len(bobFiles) != 1 || bobFiles[0].Visibility != "shared" {
		t.Fatalf("bob's files = %+v", bobFiles)
	}
	expect(t, "blob ref_count", a.count(`SELECT ref_count FROM file_blobs`), 2)
	expect(t, "files on disk", a.blobsOnDisk(), 1)
	code, got := a.do("GET", "/files/download?id="+bobFiles[0].ID, bob, nil, "")
	expect(t, "bob downloads", code, http.StatusOK)
	if !bytes.Equal(got, content) {
		t.Errorf("bob downloaded %q", got)
	}
	expect(t, "carol's files", len(a.files(carol)), 0)

	_, body := a.json("GET", "/partial-public/user?email=bob@example.com", carol, nil)
	if strings.TrimSpace(string(body)) != "[]" {
		t.Errorf("carol can read bob's shares by passing his email: %s", body)
	}
	_, body = a.json("GET", "/partial-public/user", bob, nil)
	if !strings.Contains(string(body), id) {
		t.Errorf("bob's shared-with-me list = %s", body)
	}

	// Revoking removes bob's copy and gives the blob reference back.
	code, _ = a.json("DELETE", "/partial-public/unshare", alice, share)
	expect(t, "unshare", code, http.StatusOK)
	expect(t, "bob's files after unshare", len(a.files(bob)), 0)
	expect(t, "blob ref_count after unshare", a.count(`SELECT ref_count FROM file_blobs`), 1)

	// If bob keeps a copy and alice deletes her original, bob's copy survives.
	a.json("POST", "/partial-public/share", alice, share)
	a.do("DELETE", "/delete?id="+id, alice, nil, "")
	expect(t, "files on disk while bob holds a copy", a.blobsOnDisk(), 1)
	a.do("DELETE", "/delete?id="+a.files(bob)[0].ID, bob, nil, "")
	expect(t, "files on disk after last copy is deleted", a.blobsOnDisk(), 0)
}

func TestMigrationsAreIdempotent(t *testing.T) {
	a := newApp(t)
	if err := db.Migrate(a.db, migrations.FS); err != nil {
		t.Fatalf("second migrate run: %v", err)
	}
	expect(t, "recorded migrations", a.count(`SELECT COUNT(*) FROM schema_migrations`), 6)
}

func TestWrongMethodAndHealth(t *testing.T) {
	a := newApp(t)
	code, _ := a.do("GET", "/login", "", nil, "")
	expect(t, "GET /login", code, http.StatusMethodNotAllowed)
	code, _ = a.do("GET", "/healthz", "", nil, "")
	expect(t, "healthz", code, http.StatusOK)
}
