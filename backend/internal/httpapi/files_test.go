package httpapi_test

import (
	"bytes"
	"fmt"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestUploadDeduplicatesAndDownloads(t *testing.T) {
	a := newApp(t)
	alice, bob := a.signup("alice"), a.signup("bob")
	content := []byte("the same bytes uploaded three times")

	id := a.upload(alice.Token, "report.txt", content)
	a.upload(alice.Token, "copy-of-report.txt", content)
	a.upload(bob.Token, "bobs.txt", content)
	a.upload(bob.Token, "other.txt", []byte("different"))

	eq(t, "blob rows", a.count(`SELECT COUNT(*) FROM file_blobs`), 2)
	eq(t, "ref_count of the shared blob", a.count(`SELECT MAX(ref_count) FROM file_blobs`), 3)
	eq(t, "blobs on disk", a.blobsOnDisk(), 2)
	eq(t, "temp files left behind", a.tempFilesOnDisk(), 0)

	// Alice stored the same 35 bytes twice: half her space is saved.
	var stats struct {
		FileCount     int   `json:"file_count"`
		LogicalBytes  int64 `json:"logical_bytes"`
		PhysicalBytes int64 `json:"physical_bytes"`
		SavedBytes    int64 `json:"saved_bytes"`
	}
	a.req("GET", "/me/stats").as(alice.Token).do().expect("stats", http.StatusOK).decode(&stats)
	eq(t, "file_count", stats.FileCount, 2)
	eq(t, "logical_bytes", stats.LogicalBytes, int64(2*len(content)))
	eq(t, "physical_bytes", stats.PhysicalBytes, int64(len(content)))
	eq(t, "saved_bytes", stats.SavedBytes, int64(len(content)))

	// The owner gets the exact bytes back, as an attachment.
	dl := a.req("GET", "/files/"+id+"/download").as(alice.Token).do().expect("owner download", http.StatusOK)
	if !bytes.Equal(dl.Body, content) {
		t.Errorf("downloaded %q, want %q", dl.Body, content)
	}
	eq(t, "Content-Disposition", dl.Header.Get("Content-Disposition"), "attachment; filename=report.txt")
	eq(t, "nosniff", dl.Header.Get("X-Content-Type-Options"), "nosniff")

	// Range requests work, so downloads can resume.
	part := a.req("GET", "/files/"+id+"/download").as(alice.Token).header("Range", "bytes=4-7").do().expect("range", http.StatusPartialContent)
	eq(t, "range body", string(part.Body), "same")

	a.req("GET", "/files/"+id+"/download").as(bob.Token).do().expect("another user's file", http.StatusNotFound)
	a.req("GET", "/files/not-a-uuid/download").as(alice.Token).do().expect("malformed id", http.StatusNotFound)
	a.req("GET", "/files/"+id+"/download").do().expect("no token", http.StatusUnauthorized)

	// The bytes stay until the last reference is deleted.
	for _, f := range a.files(alice.Token, "").Items {
		a.req("DELETE", "/files/"+f.ID).as(alice.Token).do().expect("delete", http.StatusNoContent)
	}
	eq(t, "blobs on disk after alice deletes", a.blobsOnDisk(), 2)
	for _, f := range a.files(bob.Token, "").Items {
		a.req("DELETE", "/files/"+f.ID).as(bob.Token).do().expect("delete", http.StatusNoContent)
	}
	eq(t, "blobs on disk after everyone deletes", a.blobsOnDisk(), 0)
	eq(t, "blob rows after everyone deletes", a.count(`SELECT COUNT(*) FROM file_blobs`), 0)
	a.req("DELETE", "/files/"+id).as(alice.Token).do().expect("delete twice", http.StatusNotFound)
}

func TestConcurrentUploadsOfSameContent(t *testing.T) {
	a := newApp(t)
	alice := a.signup("alice")
	content := []byte("uploaded by many requests at once")

	const n = 16
	var wg sync.WaitGroup
	statuses := make([]int, n)
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			statuses[i] = a.uploadRaw(alice.Token, fmt.Sprintf("f%d.txt", i), content).Status
		}()
	}
	wg.Wait()

	for i, status := range statuses {
		eq(t, fmt.Sprintf("upload %d", i), status, http.StatusCreated)
	}
	eq(t, "blob rows", a.count(`SELECT COUNT(*) FROM file_blobs`), 1)
	eq(t, "ref_count", a.count(`SELECT ref_count FROM file_blobs`), n)
	eq(t, "file rows", a.count(`SELECT COUNT(*) FROM files`), n)
	eq(t, "blobs on disk", a.blobsOnDisk(), 1)
	eq(t, "temp files left behind", a.tempFilesOnDisk(), 0)
}

func TestConcurrentDeletesOfSharedBlob(t *testing.T) {
	a := newApp(t)
	alice := a.signup("alice")
	const n = 10
	ids := make([]string, n)
	for i := range n {
		ids[i] = a.upload(alice.Token, fmt.Sprintf("f%d.txt", i), []byte("identical"))
	}

	var wg sync.WaitGroup
	for _, id := range ids {
		wg.Add(1)
		go func() {
			defer wg.Done()
			a.req("DELETE", "/files/"+id).as(alice.Token).do().expect("delete", http.StatusNoContent)
		}()
	}
	wg.Wait()
	eq(t, "blob rows", a.count(`SELECT COUNT(*) FROM file_blobs`), 0)
	eq(t, "blobs on disk", a.blobsOnDisk(), 0)
}

func TestUploadRules(t *testing.T) {
	a := newApp(t)
	alice := a.signup("alice")

	big := a.uploadRaw(alice.Token, "big.bin", make([]byte, 2<<20)).expect("over the size limit", http.StatusRequestEntityTooLarge)
	eq(t, "code", big.errorCode(), "too_large")
	eq(t, "nothing stored", a.count(`SELECT COUNT(*) FROM files`), 0)
	eq(t, "no temp files left", a.tempFilesOnDisk(), 0)

	a.req("POST", "/files").as(alice.Token).json(map[string]string{"x": "y"}).do().expect("not multipart", http.StatusBadRequest)

	// A multipart body with no "files" part.
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	mw.WriteField("note", "hello")
	mw.Close()
	empty := a.req("POST", "/files").as(alice.Token)
	empty.body, empty.headers["Content-Type"] = &buf, mw.FormDataContentType()
	empty.do().expect("no file part", http.StatusBadRequest)

	// A path in the filename is reduced to its last element.
	a.upload(alice.Token, "../../etc/passwd", []byte("x"))
	a.upload(alice.Token, `C:\Users\alice\notes.md`, []byte("y"))
	a.upload(alice.Token, "empty.txt", nil)
	names := map[string]fileItem{}
	for _, f := range a.files(alice.Token, "").Items {
		names[f.Filename] = f
	}
	for _, want := range []string{"passwd", "notes.md", "empty.txt"} {
		if _, ok := names[want]; !ok {
			t.Errorf("expected a file named %q, have %v", want, names)
		}
	}
	eq(t, "empty file size", names["empty.txt"].Size, 0)
	eq(t, "type from extension", names["notes.md"].MimeType, "text/markdown")

	// The declared Content-Type is not trusted over the extension.
	var spoof bytes.Buffer
	mw = multipart.NewWriter(&spoof)
	hdr := make(map[string][]string)
	hdr["Content-Disposition"] = []string{`form-data; name="files"; filename="page.html"`}
	hdr["Content-Type"] = []string{"image/png"}
	part, _ := mw.CreatePart(hdr)
	part.Write([]byte("<script>alert(1)</script>"))
	mw.Close()
	sp := a.req("POST", "/files").as(alice.Token)
	sp.body, sp.headers["Content-Type"] = &spoof, mw.FormDataContentType()
	sp.do().expect("spoofed type upload", http.StatusCreated)
	for _, f := range a.files(alice.Token, "?q=page.html").Items {
		eq(t, "html stays html", f.MimeType, "text/html")
	}
}

func TestListSearchSortAndPaginate(t *testing.T) {
	a := newApp(t)
	alice, bob := a.signup("alice"), a.signup("bob")
	a.upload(alice.Token, "b-photo.png", bytes.Repeat([]byte("p"), 300))
	a.upload(alice.Token, "a-notes.txt", bytes.Repeat([]byte("n"), 100))
	a.upload(alice.Token, "c-archive.zip", bytes.Repeat([]byte("z"), 200))
	a.upload(alice.Token, "100%_done.txt", []byte("literal percent and underscore"))
	a.upload(bob.Token, "bobs-photo.png", []byte("not alice's"))

	names := func(query string) string {
		var out []string
		for _, f := range a.files(alice.Token, query).Items {
			out = append(out, f.Filename)
		}
		return strings.Join(out, ",")
	}

	eq(t, "only the caller's files", a.files(alice.Token, "").Total, 4)
	eq(t, "sort by name", names("?sort=name&order=asc"), "100%_done.txt,a-notes.txt,b-photo.png,c-archive.zip")
	eq(t, "sort by size desc", names("?sort=size&order=desc"), "b-photo.png,c-archive.zip,a-notes.txt,100%_done.txt")
	eq(t, "search is case-insensitive", names("?q=PHOTO"), "b-photo.png")
	eq(t, "kind=image", names("?kind=image"), "b-photo.png")
	eq(t, "kind=archive", names("?kind=archive"), "c-archive.zip")
	eq(t, "kind=document", names("?kind=document&sort=name&order=asc"), "100%_done.txt,a-notes.txt")
	// % and _ in a search are literal text, not wildcards.
	eq(t, "search for %", names("?q=%25"), "100%_done.txt")
	eq(t, "search for _", names("?q=_"), "100%_done.txt")
	// A sort key is never placed into SQL as text.
	eq(t, "unknown sort falls back to newest first", a.files(alice.Token, "?sort=size%3BDROP%20TABLE%20files").Total, 4)

	page := a.files(alice.Token, "?sort=name&order=asc&page=2&page_size=3")
	eq(t, "page 2 total", page.Total, 4)
	eq(t, "page 2 items", len(page.Items), 1)
	eq(t, "page 2 first", page.Items[0].Filename, "c-archive.zip")
	eq(t, "page size is capped", a.files(alice.Token, "?page_size=100000").PageSize, 100)
	eq(t, "page beyond the end is empty", len(a.files(alice.Token, "?page=99").Items), 0)

	a.req("GET", "/files?kind=virus").as(alice.Token).do().expect("unknown kind", http.StatusBadRequest)
	a.req("GET", "/files?visibility=everyone").as(alice.Token).do().expect("unknown visibility", http.StatusBadRequest)
}

func TestRename(t *testing.T) {
	a := newApp(t)
	alice, bob := a.signup("alice"), a.signup("bob")
	id := a.upload(alice.Token, "draft.txt", []byte("x"))
	rename := func(token, name string) result {
		return a.req("PATCH", "/files/"+id).as(token).json(map[string]string{"filename": name}).do()
	}

	rename(alice.Token, "  final.txt ").expect("rename", http.StatusNoContent)
	eq(t, "new name", a.files(alice.Token, "").Items[0].Filename, "final.txt")
	rename(alice.Token, "").expect("empty name", http.StatusBadRequest)
	rename(alice.Token, strings.Repeat("n", 256)).expect("name too long", http.StatusBadRequest)
	rename(bob.Token, "stolen.txt").expect("another user's file", http.StatusNotFound)
	eq(t, "name unchanged by others", a.files(alice.Token, "").Items[0].Filename, "final.txt")
}

func TestBulkActions(t *testing.T) {
	a := newApp(t)
	alice, bob := a.signup("alice"), a.signup("bob")
	a1 := a.upload(alice.Token, "one.txt", []byte("1"))
	a2 := a.upload(alice.Token, "two.txt", []byte("2"))
	b1 := a.upload(bob.Token, "bobs.txt", []byte("3"))
	bulk := func(token, action string, ids ...string) result {
		return a.req("POST", "/files/bulk").as(token).json(map[string]any{"ids": ids, "action": action}).do()
	}
	affected := func(r result) int {
		var body struct{ Affected int }
		r.decode(&body)
		return body.Affected
	}

	// Bob's id is mixed in: it must be silently skipped, not acted on.
	eq(t, "publish affected", affected(bulk(alice.Token, "publish", a1, a2, b1).expect("publish", http.StatusOK)), 2)
	eq(t, "public rows", a.count(`SELECT COUNT(*) FROM public_files`), 2)
	eq(t, "bob's file", a.files(bob.Token, "").Items[0].Visibility, "private")

	eq(t, "unpublish affected", affected(bulk(alice.Token, "unpublish", a1).expect("unpublish", http.StatusOK)), 1)
	eq(t, "public rows after unpublish", a.count(`SELECT COUNT(*) FROM public_files`), 1)

	eq(t, "delete affected", affected(bulk(alice.Token, "delete", a1, a2, b1, "not-a-uuid").expect("delete", http.StatusOK)), 2)
	eq(t, "alice's files", a.files(alice.Token, "").Total, 0)
	eq(t, "bob's files", a.files(bob.Token, "").Total, 1)

	bulk(alice.Token, "explode", a1).expect("unknown action", http.StatusBadRequest)
	bulk(alice.Token, "delete").expect("no ids", http.StatusBadRequest)
	bulk(alice.Token, "delete", make([]string, 201)...).expect("too many ids", http.StatusBadRequest)
}

// Some hosts wipe the disk on every restart while the database survives.
// The app must say so clearly, and uploading the file again must repair it.
func TestMissingContentIsReportedAndRepairedByReupload(t *testing.T) {
	a := newApp(t)
	alice, bob := a.signup("alice"), a.signup("bob")
	content := []byte("bytes that the disk is about to lose")
	aliceFile := a.upload(alice.Token, "notes.txt", content)
	bobFile := a.upload(bob.Token, "same-notes.txt", content)

	entries, _ := os.ReadDir(a.dir)
	for _, e := range entries {
		os.RemoveAll(filepath.Join(a.dir, e.Name()))
	}

	gone := a.req("GET", "/files/"+aliceFile+"/download").as(alice.Token).do().expect("download after the disk was wiped", http.StatusNotFound)
	eq(t, "code", gone.errorCode(), "content_missing")

	// Bob uploads the same content again. The database already knows it, but
	// the bytes must be kept this time, which fixes alice's copy too.
	a.upload(bob.Token, "notes-again.txt", content)
	eq(t, "blob rows", a.count(`SELECT COUNT(*) FROM file_blobs`), 1)
	eq(t, "ref_count", a.count(`SELECT ref_count FROM file_blobs`), 3)
	eq(t, "blobs on disk", a.blobsOnDisk(), 1)
	for name, f := range map[string][2]string{"alice": {aliceFile, alice.Token}, "bob": {bobFile, bob.Token}} {
		res := a.req("GET", "/files/"+f[0]+"/download").as(f[1]).do().expect(name+" downloads after the repair", http.StatusOK)
		if !bytes.Equal(res.Body, content) {
			t.Errorf("%s got %q", name, res.Body)
		}
	}
}

func TestUploadAsPublic(t *testing.T) {
	a := newApp(t)
	alice := a.signup("alice")
	send := func(query, name string) result {
		var buf bytes.Buffer
		mw := multipart.NewWriter(&buf)
		part, _ := mw.CreateFormFile("files", name)
		part.Write([]byte("contents of " + name))
		mw.Close()
		r := a.req("POST", "/files"+query).as(alice.Token)
		r.body, r.headers["Content-Type"] = &buf, mw.FormDataContentType()
		return r.do()
	}
	type uploaded struct {
		Files []struct {
			ID, Visibility string
			ShareID        *string `json:"share_id"`
			URL            *string `json:"url"`
		}
	}

	var pub uploaded
	send("?visibility=public", "flyer.txt").expect("public upload", http.StatusCreated).decode(&pub)
	f := pub.Files[0]
	if f.Visibility != "public" || f.ShareID == nil || f.URL == nil || *f.URL != testAppURL+"/s/"+*f.ShareID {
		t.Fatalf("public upload result = %+v", f)
	}
	// The link works at once, with no second request needed.
	dl := a.req("GET", "/public/files/"+*f.ShareID+"/download").do().expect("download by the new link", http.StatusOK)
	eq(t, "public content", string(dl.Body), "contents of flyer.txt")

	var priv uploaded
	send("?visibility=private", "diary.txt").expect("private upload", http.StatusCreated).decode(&priv)
	send("", "notes.txt").expect("upload with no choice", http.StatusCreated).decode(&priv)
	if priv.Files[0].Visibility != "private" || priv.Files[0].ShareID != nil {
		t.Errorf("default upload result = %+v, want private with no link", priv.Files[0])
	}
	eq(t, "public rows", a.count(`SELECT COUNT(*) FROM public_files`), 1)

	send("?visibility=everyone", "x.txt").expect("unknown visibility", http.StatusBadRequest)
	eq(t, "nothing stored for a bad request", a.files(alice.Token, "").Total, 3)
}

func TestAccountStorageLimit(t *testing.T) {
	a := newApp(t, func(o *options) { o.maxAccount = 1000 })
	alice, bob := a.signup("alice"), a.signup("bob")
	a.upload(alice.Token, "a.bin", bytes.Repeat([]byte("a"), 600))

	full := a.uploadRaw(alice.Token, "b.bin", bytes.Repeat([]byte("b"), 500)).expect("upload past the limit", http.StatusRequestEntityTooLarge)
	eq(t, "code", full.errorCode(), "storage_full")
	eq(t, "alice's files", a.files(alice.Token, "").Total, 1)
	eq(t, "nothing left on disk for the refused upload", a.blobsOnDisk(), 1)
	eq(t, "no temp files", a.tempFilesOnDisk(), 0)

	// A copy of something already stored still counts against the account:
	// the limit is on what an account holds, not on what the disk gained.
	a.uploadRaw(alice.Token, "a-again.bin", bytes.Repeat([]byte("a"), 600)).expect("duplicate past the limit", http.StatusRequestEntityTooLarge)

	a.upload(alice.Token, "small.bin", bytes.Repeat([]byte("c"), 400)) // exactly reaches 1000
	a.upload(bob.Token, "bobs.bin", bytes.Repeat([]byte("d"), 900))    // other accounts have their own limit

	// Deleting makes room again.
	for _, f := range a.files(alice.Token, "?q=a.bin").Items {
		a.req("DELETE", "/files/"+f.ID).as(alice.Token).do().expect("delete", http.StatusNoContent)
	}
	a.upload(alice.Token, "b.bin", bytes.Repeat([]byte("b"), 500))
}
