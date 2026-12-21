package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRemoteImages(t *testing.T) {
	msg := message{remote: true, HTML: `<p>
<img src="https://cdn.example/photo.jpg" width="598" height="auto" alt="photo">
<img src="http://old.example/logo.gif" style="width:160px">
<img src="https://track.example/1.gif" width="1" height="1">
<img src="https://track.example/2.gif" style="height:1px !important;width:1px !important">
<img src="https://track.example/3.gif" style="display: none">
<img src="https://track.example/4.gif" width="0px">
<img src="file:///etc/passwd"><img src="cid:missing@x">
</p>`}
	out := msg.document()
	for _, s := range []string{`src="https://cdn.example/photo.jpg"`, `src="http://old.example/logo.gif"`, "img-src data: https: http:"} {
		if !strings.Contains(out, s) {
			t.Errorf("missing %s", s)
		}
	}
	for _, s := range []string{"track.example", "file:", "cid:"} {
		if strings.Contains(out, s) {
			t.Errorf("unexpected %s", s)
		}
	}
	msg.remote = false
	out = msg.document()
	if strings.Contains(out, "example/") || strings.Contains(out, "https:") || !strings.Contains(out, "img-src data:;") {
		t.Errorf("web images without remote: %s", out)
	}
}

const inlineMail = "From: Jo <jo@example.org>\r\nTo: me@example.org\r\nSubject: Photo\r\nMIME-Version: 1.0\r\nContent-Type: multipart/related; boundary=outer\r\n\r\n" +
	"--outer\r\nContent-Type: multipart/alternative; boundary=inner\r\n\r\n" +
	"--inner\r\nContent-Type: text/plain\r\n\r\nSee photo\r\n" +
	"--inner\r\nContent-Type: text/html\r\n\r\n<p>See <img src=\"cid:pic%40example.org\"> and <img src=\"cid:qp@example.org\"></p>\r\n--inner--\r\n" +
	"--outer\r\nContent-Type: image/png\r\nContent-Transfer-Encoding: base64\r\nContent-ID: <pic@example.org>\r\n\r\naGVs\r\nbG8=\r\n" +
	"--outer\r\nContent-Type: image/gif\r\nContent-Transfer-Encoding: quoted-printable\r\nContent-ID: <qp@example.org>\r\n\r\nGIF=3D\r\n" +
	"--outer\r\nContent-Type: text/html\r\nContent-ID: <page@example.org>\r\n\r\n<script>\r\n--outer--\r\n"

func TestInlineImages(t *testing.T) {
	images := inlineImages(inlineMail)
	want := map[string]string{"pic@example.org": "data:image/png;base64,aGVsbG8=", "qp@example.org": "data:image/gif;base64,R0lGPQ=="}
	if len(images) != len(want) {
		t.Fatalf("got %v", images)
	}
	for id, uri := range want {
		if images[id] != uri {
			t.Errorf("%s: got %q, want %q", id, images[id], uri)
		}
	}

	h, root := testMailbox(t)
	if err := os.WriteFile(filepath.Join(root, "inbox", "new", "77"), []byte(inlineMail), 0600); err != nil {
		t.Fatal(err)
	}
	m := newModel(h, 10)
	m.busy = false
	m.active = &group{Name: "inbox"}
	m.rows = []*envelope{{ID: "77"}}
	m.rebuild("")
	var page string
	show := func(msg *message) error { page = msg.document(); return errors.New("stop") }
	for cmd := m.openHTML(show, false); cmd != nil; {
		_, cmd = m.Update(cmd())
	}
	if !strings.Contains(page, `src="data:image/png;base64,aGVsbG8="`) || !strings.Contains(page, `src="data:image/gif;base64,R0lGPQ=="`) {
		t.Fatalf("inline images missing: %s", page)
	}
}
