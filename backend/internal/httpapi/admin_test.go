package httpapi_test

import (
	"net/http"
	"strings"
	"testing"
)

func TestAdminRoutesRequireAdmin(t *testing.T) {
	a := newApp(t)
	alice := a.signup("alice")
	id := a.upload(alice.Token, "a.txt", []byte("x"))

	routes := [][2]string{
		{"GET", "/admin/stats"}, {"GET", "/admin/users"}, {"GET", "/admin/files"},
		{"PATCH", "/admin/users/" + alice.UserID}, {"DELETE", "/admin/users/" + alice.UserID},
		{"DELETE", "/admin/files/" + id}, {"DELETE", "/admin/files/" + id + "/public"},
	}
	for _, r := range routes {
		a.req(r[0], r[1]).as(alice.Token).json(map[string]string{"role": "admin"}).do().expect(r[0]+" "+r[1]+" as a normal user", http.StatusForbidden)
		a.req(r[0], r[1]).do().expect(r[0]+" "+r[1]+" with no token", http.StatusUnauthorized)
	}
	eq(t, "alice is still a user", a.count(`SELECT COUNT(*) FROM users WHERE role = 'admin'`), 1)
	eq(t, "file untouched", a.files(alice.Token, "").Total, 1)

	// The default admin that an early migration created must not exist.
	a.req("POST", "/auth/login").json(map[string]string{"email": "admin@gmail.com", "password": "admin"}).do().
		expect("legacy default admin", http.StatusUnauthorized)
}

func TestAdminUsers(t *testing.T) {
	a := newApp(t)
	alice, bob := a.signup("alice"), a.signup("bob")
	a.upload(alice.Token, "a.txt", []byte("12345"))
	a.upload(alice.Token, "b.txt", []byte("123"))
	admin := a.admin()

	var page struct {
		Total int
		Items []struct {
			ID, Email, Role string
			FileCount       int   `json:"file_count"`
			StorageBytes    int64 `json:"storage_bytes"`
		}
	}
	res := a.req("GET", "/admin/users").as(admin.Token).do().expect("list users", http.StatusOK)
	if strings.Contains(string(res.Body), "password") || strings.Contains(string(res.Body), "$2a$") {
		t.Errorf("user list leaks password data: %s", res.Body)
	}
	res.decode(&page)
	eq(t, "total users", page.Total, 3)
	for _, u := range page.Items {
		if u.Email == "alice@example.com" {
			eq(t, "alice file_count", u.FileCount, 2)
			eq(t, "alice storage_bytes", u.StorageBytes, 8)
		}
	}
	a.req("GET", "/admin/users?q=BOB").as(admin.Token).do().decode(&page)
	eq(t, "search users", page.Total, 1)

	setRole := func(token, id, role string) result {
		return a.req("PATCH", "/admin/users/"+id).as(token).json(map[string]string{"role": role}).do()
	}
	setRole(admin.Token, bob.UserID, "owner").expect("unknown role", http.StatusBadRequest)
	setRole(admin.Token, admin.UserID, "user").expect("change own role", http.StatusBadRequest)
	setRole(admin.Token, "00000000-0000-0000-0000-000000000000", "admin").expect("unknown user", http.StatusNotFound)
	setRole(admin.Token, bob.UserID, "admin").expect("promote", http.StatusNoContent)

	// Bob's old token still says "user", but the role is read from the
	// database, so his new rights apply at once.
	a.req("GET", "/admin/stats").as(bob.Token).do().expect("promoted user", http.StatusOK)
	// ...and so does losing them.
	setRole(admin.Token, bob.UserID, "user").expect("demote", http.StatusNoContent)
	a.req("GET", "/admin/stats").as(bob.Token).do().expect("demoted user", http.StatusForbidden)
	a.req("POST", "/auth/refresh").withCookie(bob.Cookie).do().expect("role change ends the user's sessions", http.StatusUnauthorized)
}

func TestAdminDeleteUserReleasesStorage(t *testing.T) {
	a := newApp(t)
	alice, bob := a.signup("alice"), a.signup("bob")
	shared := a.upload(alice.Token, "both-have-this.txt", []byte("same content"))
	a.upload(bob.Token, "bob-also-has-it.txt", []byte("same content"))
	a.upload(alice.Token, "only-alice.txt", []byte("unique to alice"))
	a.req("PUT", "/files/"+shared+"/public").as(alice.Token).do().expect("publish", http.StatusOK)
	carol := a.signup("carol")
	only := a.files(alice.Token, "?q=only-alice").Items[0].ID
	a.req("POST", "/files/"+only+"/shares").as(alice.Token).json(map[string]string{"email": "carol@example.com"}).do().expect("share with carol", http.StatusNoContent)
	eq(t, "carol's files before", a.files(carol.Token, "").Total, 1)
	admin := a.admin()
	eq(t, "blobs before", a.blobsOnDisk(), 2)

	a.req("DELETE", "/admin/users/"+admin.UserID).as(admin.Token).do().expect("delete yourself", http.StatusBadRequest)
	a.req("DELETE", "/admin/users/"+alice.UserID).as(admin.Token).do().expect("delete user", http.StatusNoContent)
	a.req("DELETE", "/admin/users/"+alice.UserID).as(admin.Token).do().expect("delete twice", http.StatusNotFound)

	// Alice's unique blob is gone; the one bob also uploaded is kept.
	eq(t, "blobs after", a.blobsOnDisk(), 1)
	eq(t, "blob rows", a.count(`SELECT COUNT(*) FROM file_blobs`), 1)
	eq(t, "surviving ref_count", a.count(`SELECT ref_count FROM file_blobs`), 1)
	eq(t, "public rows", a.count(`SELECT COUNT(*) FROM public_files`), 0)
	eq(t, "bob keeps his file", a.files(bob.Token, "").Total, 1)
	eq(t, "copies alice shared go with her account", a.files(carol.Token, "").Total, 0)

	// Her access token is still within its lifetime but her account is gone.
	a.req("GET", "/me").as(alice.Token).do().expect("deleted user's token", http.StatusNotFound)
	a.req("POST", "/auth/refresh").withCookie(alice.Cookie).do().expect("deleted user's session", http.StatusUnauthorized)
}

func TestLastAdminIsProtected(t *testing.T) {
	a := newApp(t)
	bob := a.signup("bob")
	admin := a.admin()
	a.req("PATCH", "/admin/users/"+bob.UserID).as(admin.Token).json(map[string]string{"role": "admin"}).do().expect("promote bob", http.StatusNoContent)

	// Bob (now an admin) may remove the original admin: one admin remains.
	a.req("DELETE", "/admin/users/"+admin.UserID).as(bob.Token).do().expect("delete the other admin", http.StatusNoContent)
	eq(t, "admins left", a.count(`SELECT COUNT(*) FROM users WHERE role = 'admin'`), 1)
}

func TestAdminFilesAndStats(t *testing.T) {
	a := newApp(t)
	alice, bob := a.signup("alice"), a.signup("bob")
	pic := a.upload(alice.Token, "holiday.png", []byte("png-bytes"))
	a.upload(alice.Token, "notes.txt", []byte("text"))
	a.upload(bob.Token, "copy.png", []byte("png-bytes")) // same content as alice's
	a.req("PUT", "/files/"+pic+"/public").as(alice.Token).do().expect("publish", http.StatusOK)
	var link struct {
		ShareID string `json:"share_id"`
	}
	a.req("PUT", "/files/"+pic+"/public").as(alice.Token).do().decode(&link)
	a.req("GET", "/public/files/"+link.ShareID+"/download").do().expect("download", http.StatusOK)
	admin := a.admin()

	var stats struct {
		UserCount      int   `json:"user_count"`
		FileCount      int   `json:"file_count"`
		BlobCount      int   `json:"blob_count"`
		LogicalBytes   int64 `json:"logical_bytes"`
		PhysicalBytes  int64 `json:"physical_bytes"`
		SavedBytes     int64 `json:"saved_bytes"`
		PublicCount    int   `json:"public_count"`
		TotalDownloads int   `json:"total_downloads"`
		UploadsByDay   []struct {
			Day   string
			Count int
		} `json:"uploads_by_day"`
		ByKind []struct {
			Kind  string
			Count int
		} `json:"by_kind"`
	}
	a.req("GET", "/admin/stats").as(admin.Token).do().expect("stats", http.StatusOK).decode(&stats)
	eq(t, "user_count", stats.UserCount, 3)
	eq(t, "file_count", stats.FileCount, 3)
	eq(t, "blob_count", stats.BlobCount, 2)
	eq(t, "logical_bytes", stats.LogicalBytes, 22)
	eq(t, "physical_bytes", stats.PhysicalBytes, 13)
	eq(t, "saved_bytes", stats.SavedBytes, 9)
	eq(t, "public_count", stats.PublicCount, 1)
	eq(t, "total_downloads", stats.TotalDownloads, 1)
	eq(t, "days in the chart", len(stats.UploadsByDay), 30)
	eq(t, "uploads today", stats.UploadsByDay[29].Count, 3)
	kinds := map[string]int{}
	for _, k := range stats.ByKind {
		kinds[k.Kind] = k.Count
	}
	eq(t, "images", kinds["image"], 2)
	eq(t, "documents", kinds["document"], 1)

	var page struct {
		Total int
		Items []struct {
			ID, Filename, Visibility string
			OwnerEmail               string `json:"owner_email"`
		}
	}
	a.req("GET", "/admin/files").as(admin.Token).do().expect("list files", http.StatusOK).decode(&page)
	eq(t, "all files", page.Total, 3)
	a.req("GET", "/admin/files?q=bob@").as(admin.Token).do().decode(&page)
	eq(t, "search by owner email", page.Total, 1)

	// Moderation: take a public file down, then remove a file entirely.
	a.req("DELETE", "/admin/files/"+pic+"/public").as(admin.Token).do().expect("take down", http.StatusNoContent)
	a.req("GET", "/public/files/"+link.ShareID).do().expect("taken-down file", http.StatusNotFound)
	eq(t, "owner still has the file, now private", a.files(alice.Token, "?q=holiday").Items[0].Visibility, "private")
	a.req("DELETE", "/admin/files/"+pic+"/public").as(admin.Token).do().expect("take down twice", http.StatusNotFound)

	a.req("DELETE", "/admin/files/"+pic).as(admin.Token).do().expect("admin deletes a file", http.StatusNoContent)
	eq(t, "alice's files", a.files(alice.Token, "").Total, 1)
	eq(t, "blob bob shares is kept", a.blobsOnDisk(), 2)
	a.req("DELETE", "/admin/files/"+pic).as(admin.Token).do().expect("delete twice", http.StatusNotFound)
}
