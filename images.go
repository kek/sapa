package main

import (
	"bytes"
	"encoding/base64"
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net/mail"
	"net/textproto"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	xhtml "golang.org/x/net/html"
)

// The HTML window loads remote images. Images below this size in either
// direction only tell the sender that the mail was opened.
const pixelSize = 2

var (
	imageType = regexp.MustCompile(`^image/[a-z0-9.+-]+$`)
	styleSize = regexp.MustCompile(`(?i)(?:^|[;\s])(?:max-)?(width|height)\s*:\s*([0-9.]+)\s*(?:px)?\s*(?:!important)?\s*(?:;|$)`)
	hidden    = regexp.MustCompile(`(?i)display\s*:\s*none|visibility\s*:\s*hidden`)
)

func hasInlineImages(page string) bool {
	return strings.Contains(strings.ToLower(page), "cid:")
}

// imageSource returns what an img src may point to in the HTML window, or ""
// to drop it.
func imageSource(src string, inline map[string]string, remote bool) string {
	src = strings.TrimSpace(src)
	lower := strings.ToLower(src)
	switch {
	case strings.HasPrefix(lower, "data:image/"):
		return src
	case strings.HasPrefix(lower, "https://"), strings.HasPrefix(lower, "http://"):
		if remote {
			return src
		}
	case strings.HasPrefix(lower, "cid:"):
		id := src[4:]
		if unescaped, err := url.PathUnescape(id); err == nil {
			id = unescaped
		}
		return inline[id]
	}
	return ""
}

func trackingPixel(n *xhtml.Node) bool {
	for _, a := range n.Attr {
		switch a.Key {
		case "width", "height":
			if tiny(strings.TrimSuffix(strings.TrimSpace(a.Val), "px")) {
				return true
			}
		case "style":
			if hidden.MatchString(a.Val) {
				return true
			}
			for _, m := range styleSize.FindAllStringSubmatch(a.Val, -1) {
				if tiny(m[2]) {
					return true
				}
			}
		}
	}
	return false
}

func tiny(size string) bool {
	n, err := strconv.ParseFloat(size, 64)
	return err == nil && n <= pixelSize
}

// inlineImages collects the images a raw message carries for its own HTML,
// keyed by Content-ID without angle brackets.
func inlineImages(raw string) map[string]string {
	msg, err := mail.ReadMessage(strings.NewReader(raw))
	if err != nil {
		return nil
	}
	images := map[string]string{}
	collectImages(textproto.MIMEHeader(msg.Header), msg.Body, images)
	return images
}

func collectImages(h textproto.MIMEHeader, body io.Reader, images map[string]string) {
	kind, params, err := mime.ParseMediaType(h.Get("Content-Type"))
	if err != nil {
		return
	}
	if strings.HasPrefix(kind, "multipart/") {
		parts := multipart.NewReader(body, params["boundary"])
		for {
			// NextRawPart leaves quoted-printable alone; decode below.
			part, err := parts.NextRawPart()
			if err != nil {
				return
			}
			collectImages(part.Header, part, images)
		}
	}
	id := strings.Trim(strings.TrimSpace(h.Get("Content-Id")), "<>")
	if id == "" || !imageType.MatchString(kind) {
		return
	}
	data, err := io.ReadAll(body)
	if err != nil {
		return
	}
	switch strings.ToLower(strings.TrimSpace(h.Get("Content-Transfer-Encoding"))) {
	case "base64":
		clean := strings.Map(func(r rune) rune {
			if strings.ContainsRune(" \t\r\n", r) {
				return -1
			}
			return r
		}, string(data))
		if data, err = base64.StdEncoding.DecodeString(clean); err != nil {
			return
		}
	case "quoted-printable":
		if data, err = io.ReadAll(quotedprintable.NewReader(bytes.NewReader(data))); err != nil {
			return
		}
	}
	images[id] = "data:" + kind + ";base64," + base64.StdEncoding.EncodeToString(data)
}
