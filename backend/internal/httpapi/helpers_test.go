package httpapi_test

// End-to-end tests: every test talks to the real HTTP handler backed by a real
// Postgres database. Set TEST_DB_DSN to a database that can be wiped, e.g.
//
//	TEST_DB_DSN='postgres://postgres:postgres@localhost:5432/bytesafe_test?sslmode=disable' go test ./... -p 1

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/punyajain312/bytesafe/backend/internal/config"
	"github.com/punyajain312/bytesafe/backend/internal/db"
	"github.com/punyajain312/bytesafe/backend/internal/httpapi"
	"github.com/punyajain312/bytesafe/backend/migrations"
)

const (
	testSecret    = "test-secret-that-is-at-least-32-bytes-long"
	testAppURL    = "https://app.example.test"
	adminEmail    = "root@example.com"
	adminPassword = "admin-password-1"
	password      = "password-123"
	v1            = "/api/v1"
)

type app struct {
	t   *testing.T
	srv *httptest.Server
	db  *sql.DB
	dir string
}

type options struct {
	limits      *httpapi.Limits // nil = rate limiting off
	maxUpload   int64
	trustedHops int
	demo        bool
	maxAccount  int64 // 0 = no per-account limit
}

func newApp(t *testing.T, opts ...func(*options)) *app {
	t.Helper()
	dsn := os.Getenv("TEST_DB_DSN")
	if dsn == "" {
		t.Skip("TEST_DB_DSN not set; skipping database tests")
	}
	o := options{maxUpload: 1 << 20}
	for _, fn := range opts {
		fn(&o)
	}

	ctx, cancel := context.WithCancel(context.Background())
	database, err := db.Connect(ctx, dsn)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	// Start every test from an empty schema.
	if _, err := database.Exec(`DROP SCHEMA public CASCADE; CREATE SCHEMA public;`); err != nil {
		t.Fatalf("reset schema: %v", err)
	}
	if err := db.Migrate(ctx, database, migrations.FS); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	cfg := config.Config{
		JWTSecret:        []byte(testSecret),
		UploadDir:        t.TempDir(),
		AppURL:           testAppURL,
		AllowedOrigins:   []string{testAppURL},
		MaxUploadBytes:   o.maxUpload,
		MaxAccountBytes:  o.maxAccount,
		AccessTokenTTL:   15 * time.Minute,
		RefreshTokenTTL:  24 * time.Hour,
		AdminEmail:       adminEmail,
		AdminPassword:    adminPassword,
		TrustedProxies:   o.trustedHops,
		RateLimitEnabled: o.limits != nil,
		DemoData:         o.demo,
	}
	limits := httpapi.DefaultLimits()
	if o.limits != nil {
		limits = *o.limits
	}
	handler, err := httpapi.New(ctx, cfg, database, limits)
	if err != nil {
		t.Fatalf("httpapi.New: %v", err)
	}
	srv := httptest.NewServer(handler)
	t.Cleanup(func() { srv.Close(); cancel(); database.Close() })
	return &app{t: t, srv: srv, db: database, dir: cfg.UploadDir}
}

// result is one HTTP response, fully read.
type result struct {
	t      *testing.T
	Status int
	Body   []byte
	Header http.Header
	resp   *http.Response
}

func (r result) decode(dst any) {
	r.t.Helper()
	if err := json.Unmarshal(r.Body, dst); err != nil {
		r.t.Fatalf("decode %q: %v", r.Body, err)
	}
}

// errorCode returns the "error.code" field of an error response.
func (r result) errorCode() string {
	var body struct {
		Error struct{ Code string } `json:"error"`
	}
	json.Unmarshal(r.Body, &body)
	return body.Error.Code
}

func (r result) refreshCookie() *http.Cookie {
	for _, c := range r.resp.Cookies() {
		if c.Name == "bytesafe_refresh" {
			return c
		}
	}
	return nil
}

func (r result) expect(what string, status int) result {
	r.t.Helper()
	if r.Status != status {
		r.t.Errorf("%s: got %d %s, want %d", what, r.Status, r.Body, status)
	}
	return r
}

// request is a small builder so tests read as one line per call.
type request struct {
	a       *app
	method  string
	path    string
	token   string
	body    io.Reader
	headers map[string]string
	cookie  *http.Cookie
}

func (a *app) req(method, path string) *request {
	return &request{a: a, method: method, path: path, headers: map[string]string{}}
}

func (r *request) as(token string) *request { r.token = token; return r }

func (r *request) json(payload any) *request {
	b, _ := json.Marshal(payload)
	r.body = bytes.NewReader(b)
	r.headers["Content-Type"] = "application/json"
	return r
}

func (r *request) header(k, v string) *request { r.headers[k] = v; return r }

func (r *request) withCookie(c *http.Cookie) *request { r.cookie = c; return r }

func (r *request) do() result {
	r.a.t.Helper()
	path := r.path
	if !strings.HasPrefix(path, "/healthz") && !strings.HasPrefix(path, "/api/") {
		path = v1 + path
	}
	req, err := http.NewRequest(r.method, r.a.srv.URL+path, r.body)
	if err != nil {
		r.a.t.Fatal(err)
	}
	if r.token != "" {
		req.Header.Set("Authorization", "Bearer "+r.token)
	}
	for k, v := range r.headers {
		req.Header.Set(k, v)
	}
	if r.cookie != nil {
		req.AddCookie(r.cookie)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		r.a.t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	return result{t: r.a.t, Status: resp.StatusCode, Body: body, Header: resp.Header, resp: resp}
}

type session struct {
	Token  string
	UserID string
	Cookie *http.Cookie
}

// signup creates name@example.com and returns their session.
func (a *app) signup(name string) session {
	a.t.Helper()
	res := a.req("POST", "/auth/signup").json(map[string]string{"name": name, "email": name + "@example.com", "password": password}).do()
	res.expect("signup "+name, http.StatusCreated)
	return toSession(res)
}

func (a *app) login(email, pass string) session {
	a.t.Helper()
	res := a.req("POST", "/auth/login").json(map[string]string{"email": email, "password": pass}).do()
	res.expect("login "+email, http.StatusOK)
	return toSession(res)
}

func (a *app) admin() session { return a.login(adminEmail, adminPassword) }

func toSession(res result) session {
	var body struct {
		AccessToken string `json:"access_token"`
		User        struct{ ID string }
	}
	res.decode(&body)
	return session{Token: body.AccessToken, UserID: body.User.ID, Cookie: res.refreshCookie()}
}

// upload sends one file and returns its id.
func (a *app) upload(token, filename string, content []byte) string {
	a.t.Helper()
	res := a.uploadRaw(token, filename, content)
	res.expect("upload "+filename, http.StatusCreated)
	var body struct {
		Files []struct{ ID string }
	}
	res.decode(&body)
	if len(body.Files) != 1 {
		a.t.Fatalf("upload %s: response %s", filename, res.Body)
	}
	return body.Files[0].ID
}

func (a *app) uploadRaw(token, filename string, content []byte) result {
	a.t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	part, _ := mw.CreateFormFile("files", filename)
	part.Write(content)
	mw.Close()
	r := a.req("POST", "/files").as(token)
	r.body = &buf
	r.headers["Content-Type"] = mw.FormDataContentType()
	return r.do()
}

type fileItem struct {
	ID              string  `json:"id"`
	Filename        string  `json:"filename"`
	MimeType        string  `json:"mime_type"`
	Size            int64   `json:"size"`
	Visibility      string  `json:"visibility"`
	ShareID         *string `json:"share_id"`
	SharedBy        *string `json:"shared_by"`
	SharedWithCount int     `json:"shared_with_count"`
	DownloadCount   int     `json:"download_count"`
}

type filePage struct {
	Items    []fileItem `json:"items"`
	Total    int        `json:"total"`
	Page     int        `json:"page"`
	PageSize int        `json:"page_size"`
}

func (a *app) files(token, query string) filePage {
	a.t.Helper()
	var page filePage
	a.req("GET", "/files"+query).as(token).do().expect("list files", http.StatusOK).decode(&page)
	return page
}

func (a *app) count(query string, args ...any) int {
	a.t.Helper()
	var n int
	if err := a.db.QueryRow(query, args...).Scan(&n); err != nil {
		a.t.Fatal(err)
	}
	return n
}

// blobsOnDisk counts stored blobs, ignoring any leftover temp files.
func (a *app) blobsOnDisk() int {
	a.t.Helper()
	entries, _ := os.ReadDir(a.dir)
	n := 0
	for _, e := range entries {
		// Skip the thumbs/ folder and any temp file.
		if !e.IsDir() && !strings.HasSuffix(e.Name(), ".tmp") {
			n++
		}
	}
	return n
}

func (a *app) tempFilesOnDisk() int {
	entries, _ := os.ReadDir(a.dir)
	n := 0
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".tmp") {
			n++
		}
	}
	return n
}

func eq[T comparable](t *testing.T, what string, got, want T) {
	t.Helper()
	if got != want {
		t.Errorf("%s: got %v, want %v", what, got, want)
	}
}
