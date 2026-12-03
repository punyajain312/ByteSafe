package httpapi_test

import (
	"bytes"
	"net/http"
	"testing"
)

func TestUsersCannotTouchEachOthersFiles(t *testing.T) {
	a := newApp(t)
	alice, mallory := a.signup("alice"), a.signup("mallory")
	id := a.upload(alice.Token, "private.txt", []byte("alice's secret"))
	f := "/files/" + id

	attempts := []struct {
		name string
		req  *request
	}{
		{"download", a.req("GET", f+"/download")},
		{"rename", a.req("PATCH", f).json(map[string]string{"filename": "x"})},
		{"delete", a.req("DELETE", f)},
		{"publish", a.req("PUT", f+"/public")},
		{"unpublish", a.req("DELETE", f+"/public")},
		{"share with self", a.req("POST", f+"/shares").json(map[string]string{"email": "mallory@example.com"})},
		{"revoke a share", a.req("DELETE", f+"/shares?email=bob@example.com")},
	}
	for _, at := range attempts {
		at.req.as(mallory.Token).do().expect(at.name+" by another user", http.StatusNotFound)
	}

	var recipients struct{ Items []any }
	a.req("GET", f+"/shares").as(mallory.Token).do().expect("list recipients", http.StatusOK).decode(&recipients)
	eq(t, "recipients visible to another user", len(recipients.Items), 0)

	own := a.files(alice.Token, "").Items
	if len(own) != 1 || own[0].Visibility != "private" || own[0].Filename != "private.txt" {
		t.Errorf("alice's file was changed: %+v", own)
	}
	eq(t, "mallory's files", a.files(mallory.Token, "").Total, 0)
	eq(t, "public shares", a.count(`SELECT COUNT(*) FROM public_files`), 0)
}

func TestPublicLinks(t *testing.T) {
	a := newApp(t)
	alice := a.signup("alice")
	content := []byte("hello, world")
	id := a.upload(alice.Token, "hello.txt", content)

	var link struct {
		ShareID string `json:"share_id"`
		URL     string `json:"url"`
	}
	a.req("PUT", "/files/"+id+"/public").as(alice.Token).do().expect("publish", http.StatusOK).decode(&link)
	eq(t, "share url", link.URL, testAppURL+"/s/"+link.ShareID)

	// Publishing again is idempotent: same link, still one row.
	var again struct {
		ShareID string `json:"share_id"`
	}
	a.req("PUT", "/files/"+id+"/public").as(alice.Token).do().expect("publish again", http.StatusOK).decode(&again)
	eq(t, "same share id", again.ShareID, link.ShareID)
	eq(t, "public rows", a.count(`SELECT COUNT(*) FROM public_files`), 1)

	mine := a.files(alice.Token, "").Items[0]
	eq(t, "visibility", mine.Visibility, "public")
	if mine.ShareID == nil || *mine.ShareID != link.ShareID {
		t.Errorf("file list share_id = %v, want %s", mine.ShareID, link.ShareID)
	}

	// No token is needed to see or download a public file.
	var meta struct {
		Filename  string `json:"filename"`
		OwnerName string `json:"owner_name"`
		Size      int64  `json:"size"`
	}
	a.req("GET", "/public/files/"+link.ShareID).do().expect("public details", http.StatusOK).decode(&meta)
	eq(t, "public filename", meta.Filename, "hello.txt")
	eq(t, "public owner", meta.OwnerName, "alice")

	var listing struct {
		Total int
		Items []struct {
			ShareID string `json:"share_id"`
		}
	}
	a.req("GET", "/public/files?q=HELLO").do().expect("public list", http.StatusOK).decode(&listing)
	eq(t, "public list total", listing.Total, 1)
	a.req("GET", "/public/files?q=nothing-matches").do().decode(&listing)
	eq(t, "public list with no match", listing.Total, 0)

	for range 3 {
		dl := a.req("GET", "/public/files/"+link.ShareID+"/download").do().expect("public download", http.StatusOK)
		if !bytes.Equal(dl.Body, content) {
			t.Errorf("public download returned %q", dl.Body)
		}
	}
	eq(t, "download count", a.count(`SELECT download_count FROM public_files`), 3)
	eq(t, "download count in the owner's list", a.files(alice.Token, "").Items[0].DownloadCount, 3)

	a.req("GET", "/public/files/not-a-uuid").do().expect("malformed share id", http.StatusNotFound)
	// The file id is not the share id: knowing one must not give the other.
	a.req("GET", "/public/files/"+id+"/download").do().expect("file id used as share id", http.StatusNotFound)

	a.req("DELETE", "/files/"+id+"/public").as(alice.Token).do().expect("unpublish", http.StatusNoContent)
	a.req("GET", "/public/files/"+link.ShareID+"/download").do().expect("download after unpublish", http.StatusNotFound)
	a.req("GET", "/public/files/"+link.ShareID).do().expect("details after unpublish", http.StatusNotFound)
	eq(t, "visibility after unpublish", a.files(alice.Token, "").Items[0].Visibility, "private")

	// Deleting a public file removes its link too.
	a.req("PUT", "/files/"+id+"/public").as(alice.Token).do().expect("publish", http.StatusOK)
	a.req("DELETE", "/files/"+id).as(alice.Token).do().expect("delete", http.StatusNoContent)
	eq(t, "public rows after delete", a.count(`SELECT COUNT(*) FROM public_files`), 0)
}

func TestShareWithSpecificUser(t *testing.T) {
	a := newApp(t)
	alice, bob, carol := a.signup("alice"), a.signup("bob"), a.signup("carol")
	content := []byte("for bob only")
	id := a.upload(alice.Token, "for-bob.txt", content)
	share := func(token, fileID, email string) result {
		return a.req("POST", "/files/"+fileID+"/shares").as(token).json(map[string]string{"email": email}).do()
	}

	eq(t, "unknown email code", share(alice.Token, id, "ghost@example.com").expect("unknown email", http.StatusNotFound).errorCode(), "recipient_not_found")
	share(alice.Token, id, "alice@example.com").expect("share with yourself", http.StatusBadRequest)
	share(alice.Token, id, "not-an-email").expect("invalid email", http.StatusBadRequest)

	share(alice.Token, id, "Bob@Example.com").expect("share", http.StatusNoContent)
	share(alice.Token, id, "bob@example.com").expect("share twice", http.StatusNoContent)

	// Bob has exactly one copy, backed by the same blob (stored once).
	bobs := a.files(bob.Token, "").Items
	if len(bobs) != 1 || bobs[0].Visibility != "shared" || bobs[0].SharedBy == nil || *bobs[0].SharedBy != "alice" {
		t.Fatalf("bob's files = %+v", bobs)
	}
	eq(t, "blob ref_count", a.count(`SELECT ref_count FROM file_blobs`), 2)
	eq(t, "blobs on disk", a.blobsOnDisk(), 1)
	eq(t, "shared filter", a.files(bob.Token, "?visibility=shared").Total, 1)
	eq(t, "owned filter hides shared copies", a.files(bob.Token, "?owned=true").Total, 0)
	eq(t, "owned filter keeps originals", a.files(alice.Token, "?owned=true").Total, 1)
	eq(t, "owner sees how many people have it", a.files(alice.Token, "").Items[0].SharedWithCount, 1)
	eq(t, "carol's files", a.files(carol.Token, "").Total, 0)

	dl := a.req("GET", "/files/"+bobs[0].ID+"/download").as(bob.Token).do().expect("recipient downloads", http.StatusOK)
	if !bytes.Equal(dl.Body, content) {
		t.Errorf("recipient downloaded %q", dl.Body)
	}

	// A recipient cannot publish or re-share a file that is not theirs.
	a.req("PUT", "/files/"+bobs[0].ID+"/public").as(bob.Token).do().expect("recipient publishes", http.StatusNotFound)
	share(bob.Token, bobs[0].ID, "carol@example.com").expect("recipient re-shares", http.StatusNotFound)
	eq(t, "public rows", a.count(`SELECT COUNT(*) FROM public_files`), 0)

	var recipients struct {
		Items []struct{ Email, Name string }
	}
	a.req("GET", "/files/"+id+"/shares").as(alice.Token).do().expect("recipients", http.StatusOK).decode(&recipients)
	if len(recipients.Items) != 1 || recipients.Items[0].Email != "bob@example.com" || recipients.Items[0].Name != "bob" {
		t.Errorf("recipients = %+v", recipients.Items)
	}

	// Revoking removes bob's copy and gives the blob reference back.
	a.req("DELETE", "/files/"+id+"/shares?email=BOB@example.com").as(alice.Token).do().expect("revoke", http.StatusNoContent)
	eq(t, "bob's files after revoke", a.files(bob.Token, "").Total, 0)
	eq(t, "blob ref_count after revoke", a.count(`SELECT ref_count FROM file_blobs`), 1)
	a.req("DELETE", "/files/"+id+"/shares").as(alice.Token).do().expect("revoke without email", http.StatusBadRequest)

	// Deleting the original ends access for everyone it was shared with, and
	// the bytes go once nobody holds them.
	share(alice.Token, id, "bob@example.com").expect("share again", http.StatusNoContent)
	share(alice.Token, id, "carol@example.com").expect("share with a second person", http.StatusNoContent)
	a.req("PUT", "/files/"+id+"/public").as(alice.Token).do().expect("publish", http.StatusOK)
	eq(t, "blob ref_count with two copies out", a.count(`SELECT ref_count FROM file_blobs`), 3)
	bobsCopy := a.files(bob.Token, "").Items[0].ID

	a.req("DELETE", "/files/"+id).as(alice.Token).do().expect("owner deletes the original", http.StatusNoContent)
	eq(t, "bob's files after the original is deleted", a.files(bob.Token, "").Total, 0)
	eq(t, "carol's files after the original is deleted", a.files(carol.Token, "").Total, 0)
	a.req("GET", "/files/"+bobsCopy+"/download").as(bob.Token).do().expect("recipient's old copy", http.StatusNotFound)
	eq(t, "share records", a.count(`SELECT COUNT(*) FROM file_shares`), 0)
	eq(t, "public links", a.count(`SELECT COUNT(*) FROM public_files`), 0)
	eq(t, "blob rows", a.count(`SELECT COUNT(*) FROM file_blobs`), 0)
	eq(t, "blobs on disk", a.blobsOnDisk(), 0)

	// A recipient removing their own copy does not touch the owner's file.
	id2 := a.upload(alice.Token, "second.txt", content)
	share(alice.Token, id2, "bob@example.com").expect("share", http.StatusNoContent)
	a.req("DELETE", "/files/"+a.files(bob.Token, "").Items[0].ID).as(bob.Token).do().expect("recipient removes their copy", http.StatusNoContent)
	eq(t, "owner still has the file", a.files(alice.Token, "").Total, 1)
	eq(t, "blob ref_count after the copy is removed", a.count(`SELECT ref_count FROM file_blobs`), 1)
	a.req("GET", "/files/"+id2+"/download").as(alice.Token).do().expect("owner can still download", http.StatusOK)
}
