package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/naufalraism/aemeath-konten/handlers"
	"github.com/naufalraism/aemeath-konten/models"
)

var (
	pngFile = append([]byte("\x89PNG\r\n\x1a\n"), bytes.Repeat([]byte{0}, 600)...)
	mp4File = append([]byte("\x00\x00\x00\x18ftypmp42\x00\x00\x00\x00mp42isom"), bytes.Repeat([]byte{0}, 600)...)
)

// loggedIn starts a server with one user, logged in.
func loggedIn(t *testing.T) *browser {
	t.Helper()
	srv, addUser := newServer(t)
	addUser("Naufal", "naufal@example.com", "rahasia-sekali")
	b := login(t, srv.base, "naufal@example.com", "rahasia-sekali")
	b.uploads = srv.uploads
	return b
}

func (b *browser) detail(id uint) handlers.ContentDetail {
	b.t.Helper()
	code, body := b.do("GET", fmt.Sprintf("/api/contents/%d", id), "")
	var out handlers.ContentDetail
	if err := json.Unmarshal([]byte(body), &out); code != 200 || err != nil {
		b.t.Fatalf("GET content %d: %d %s", id, code, body)
	}
	return out
}

func (b *browser) upload(id uint, name string, data []byte) (int, string) {
	b.t.Helper()
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	part, _ := w.CreateFormFile("file", name)
	_, _ = part.Write(data)
	_ = w.Close()
	req, _ := http.NewRequest("POST", fmt.Sprintf("%s/api/contents/%d/attachments", b.base, id), &buf)
	req.Header.Set("Content-Type", w.FormDataContentType())
	req.Header.Set("X-CSRF-Token", b.token)
	res, err := b.client.Do(req)
	if err != nil {
		b.t.Fatal(err)
	}
	defer res.Body.Close()
	out, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(out)
}

func (b *browser) storedFiles() int {
	files, _ := filepath.Glob(filepath.Join(b.uploads, "*"))
	return len(files)
}

func TestDetailNeedsLogin(t *testing.T) {
	b, _ := newServer(t)
	b.refreshToken()
	for _, r := range [][3]string{
		{"GET", "/api/contents/1", ""},
		{"PATCH", "/api/contents/1", `{"title":"A"}`},
		{"DELETE", "/api/contents/1", ""},
		{"POST", "/api/contents/1/comments", `{"body":"A"}`},
		{"GET", "/api/attachments/1/file", ""},
		{"DELETE", "/api/attachments/1", ""},
	} {
		if code, _ := b.do(r[0], r[1], r[2]); code != 401 {
			t.Errorf("%s %s: %d, want 401", r[0], r[1], code)
		}
	}
	if code, _ := b.upload(1, "a.png", pngFile); code != 401 {
		t.Errorf("upload: %d, want 401", code)
	}
}

func TestChangeContent(t *testing.T) {
	b := loggedIn(t)
	id := b.add("A").ID
	path := fmt.Sprintf("/api/contents/%d", id)

	if code, body := b.do("PATCH", path, `{"title":" Baru ","caption":"Halo","kind":"post","publish_on":"2026-12-31"}`); code != 200 {
		t.Fatalf("change: %d %s", code, body)
	}
	c := b.detail(id).Content
	if c.Title != "Baru" || c.Caption != "Halo" || c.Kind != "post" || c.PublishOn == nil || *c.PublishOn != "2026-12-31" {
		t.Errorf("after the change: %+v", c)
	}
	// A key left out keeps its value; "" removes the date and the caption.
	b.do("PATCH", path, `{"title":"Lagi"}`)
	if c := b.detail(id).Content; c.Title != "Lagi" || c.Caption != "Halo" || c.PublishOn == nil {
		t.Errorf("after a title only: %+v", c)
	}
	b.do("PATCH", path, `{"publish_on":"","caption":""}`)
	if c := b.detail(id).Content; c.PublishOn != nil || c.Caption != "" || c.Title != "Lagi" {
		t.Errorf("after removing the date: %+v", c)
	}
	for _, bad := range []struct{ body, field, rule string }{
		{`{"title":""}`, "title", "min"},
		{`{"title":"  "}`, "title", "required"},
		{`{"caption":"` + strings.Repeat("a", 2201) + `"}`, "caption", "max"},
		{`{"kind":"foto"}`, "kind", "oneof"},
		{`{"publish_on":"besok"}`, "publish_on", "pattern"},
		{`{"publish_on":"2026-02-30"}`, "publish_on", "date"},
		{`{"pic_id":99}`, "pic_id", "exists"},
	} {
		if code, body := b.do("PATCH", path, bad.body); code != 422 || !strings.Contains(body, `"field":"`+bad.field+`","rule":"`+bad.rule+`"`) {
			t.Errorf("%.40s: %d %s", bad.body, code, body)
		}
	}
	if code, _ := b.do("PATCH", "/api/contents/99", `{"title":"A"}`); code != 404 {
		t.Errorf("no such content: %d", code)
	}
}

func TestComments(t *testing.T) {
	b := loggedIn(t)
	id := b.add("A").ID
	path := fmt.Sprintf("/api/contents/%d/comments", id)
	if code, body := b.do("POST", path, `{"body":" Bagus "}`); code != 201 {
		t.Fatalf("comment: %d %s", code, body)
	}
	if got := b.detail(id).Comments; len(got) != 1 || got[0].Body != "Bagus" || got[0].UserID != 1 {
		t.Errorf("comments: %+v", got)
	}
	for _, body := range []string{`{"body":""}`, `{"body":"  "}`, `{"body":"` + strings.Repeat("a", 1001) + `"}`} {
		if code, _ := b.do("POST", path, body); code != 422 {
			t.Errorf("%.20s: %d, want 422", body, code)
		}
	}
	if code, _ := b.do("POST", "/api/contents/99/comments", `{"body":"A"}`); code != 404 {
		t.Errorf("comment on nothing: %d, want 404", code)
	}
}

func TestAttachments(t *testing.T) {
	b := loggedIn(t)
	id := b.add("A").ID
	var a models.Attachment
	code, body := b.upload(id, "foto liburan.png", pngFile)
	if err := json.Unmarshal([]byte(body), &a); code != 201 || err != nil || a.Name != "foto liburan.png" || a.Type != "image/png" || a.Size != int64(len(pngFile)) {
		t.Fatalf("upload: %d %s", code, body)
	}
	if code, body := b.upload(id, "ep1.mp4", mp4File); code != 201 || !strings.Contains(body, `"type":"video/mp4"`) {
		t.Fatalf("upload mp4: %d %s", code, body)
	}
	if n := len(b.detail(id).Attachments); n != 2 || b.storedFiles() != 2 {
		t.Fatalf("%d attachments, %d files, want 2 and 2", n, b.storedFiles())
	}

	res, err := b.client.Get(fmt.Sprintf("%s/api/attachments/%d/file", b.base, a.ID))
	if err != nil {
		t.Fatal(err)
	}
	got, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if !bytes.Equal(got, pngFile) || res.Header.Get("Content-Type") != "image/png" || !strings.Contains(res.Header.Get("Content-Disposition"), "foto liburan.png") {
		t.Errorf("download: %d bytes, %v", len(got), res.Header)
	}

	// The type comes from the bytes: a page renamed to .png is refused, and
	// so is a file for a content that does not exist. Neither stays on disk.
	if code, body := b.upload(id, "a.png", []byte("<html><script>alert(1)</script></html>")); code != 422 || !strings.Contains(body, `"rule":"accept"`) {
		t.Errorf("html as png: %d %s", code, body)
	}
	if code, _ := b.upload(99, "a.png", pngFile); code != 404 {
		t.Errorf("upload to nothing: %d", code)
	}
	if code, body := b.upload(id, "besar.png", append(bytes.Clone(pngFile), make([]byte, 50<<20)...)); code != 422 || !strings.Contains(body, `"rule":"maxsize","param":"50MB"`) {
		t.Errorf("50 MB and a bit: %d %.200s", code, body)
	}
	if n := b.storedFiles(); n != 2 {
		t.Errorf("%d files after the refused uploads, want 2", n)
	}

	if code, _ := b.do("DELETE", fmt.Sprintf("/api/attachments/%d", a.ID), ""); code != 204 || b.storedFiles() != 1 {
		t.Errorf("delete attachment: %d, %d files left", code, b.storedFiles())
	}
	b.do("POST", fmt.Sprintf("/api/contents/%d/comments", id), `{"body":"A"}`)
	if code, _ := b.do("DELETE", fmt.Sprintf("/api/contents/%d", id), ""); code != 204 || b.storedFiles() != 0 {
		t.Errorf("delete content: %d, %d files left", code, b.storedFiles())
	}
	if code, _ := b.do("GET", fmt.Sprintf("/api/contents/%d", id), ""); code != 404 {
		t.Errorf("deleted content: %d, want 404", code)
	}
	if code, _ := b.do("DELETE", fmt.Sprintf("/api/contents/%d", id), ""); code != 404 {
		t.Errorf("delete twice: %d, want 404", code)
	}
	if _, err := os.Stat(b.uploads); err != nil {
		t.Error(err)
	}
}
