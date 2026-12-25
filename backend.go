package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode"

	"golang.org/x/net/html"
)

type himalaya struct {
	account, config string
	// pool keeps Himalaya sessions open. Without one, every command starts
	// a process.
	pool *pool
	lane lane
}

// on returns a copy that runs its commands in the given lane.
func (h himalaya) on(l lane) himalaya {
	h.lane = l
	return h
}
func (h himalaya) close() { h.pool.close() }

type group struct {
	ID, Name, Role string
	Unread, Total  *int
}

func (g *group) mailbox() string {
	if g.ID != "" {
		return g.ID
	}
	return g.Name
}

type address struct{ Name, Email string }
type envelope struct {
	ID, MessageID, Subject, Date string
	InReplyTo, References        []string
	From                         []address
	Flags                        []struct{ IANA string }
	Size                         int64
	seen, flagged                bool
}

func (r *envelope) title() string {
	if r.Subject == "" {
		return "(no subject)"
	}
	return r.Subject
}

type message struct {
	Headers struct {
		From, To, Cc  []address
		Date, Subject string
	}
	Text, HTML string
	Parts      []struct{ Filename string }
	// inline maps Content-IDs to data URIs for the HTML window.
	inline map[string]string
	// remote lets the HTML window load images from the web.
	remote bool
}

// Himalaya exits 3 when it acted on only part of a request. Its output is
// still valid and lists what failed.
type partial struct {
	Errors []struct{ Error string }
}

func (p *partial) Error() string {
	var problems []string
	for _, e := range p.Errors {
		problems = append(problems, e.Error)
	}
	return strings.Join(problems, " · ")
}

func (h himalaya) run(raw bool, input []byte, args ...string) ([]byte, error) {
	if !raw && input == nil {
		if out, ok, err := h.runInSession(args); ok {
			return out, err
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	var opts []string
	if h.account != "" {
		opts = append(opts, "--account", h.account)
	}
	for _, path := range filepath.SplitList(h.config) {
		opts = append(opts, "--config", path)
	}
	if !raw {
		opts = append(opts, "--json")
	}
	cmd := exec.CommandContext(ctx, "himalaya", append(opts, args...)...)
	cmd.Stdin = bytes.NewReader(input)
	out, err := cmd.Output()
	if err == nil {
		return out, nil
	}
	if ctx.Err() != nil {
		return nil, errors.New("Himalaya timed out after 90 seconds")
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		var p partial
		if exit.ExitCode() == 3 && json.Unmarshal(out, &p) == nil && len(p.Errors) > 0 {
			return out, &p
		}
		if len(out) == 0 {
			out = exit.Stderr
		}
	}
	var info struct {
		Error   string
		Sources []string
	}
	if json.Unmarshal(out, &info) == nil && info.Error != "" {
		return nil, errors.New(strings.Join(append([]string{info.Error}, info.Sources...), " · "))
	}
	if len(out) > 0 {
		return nil, errors.New(strings.TrimSpace(string(out)))
	}
	return nil, err
}
func (h himalaya) get(dst any, args ...string) error {
	data, err := h.run(false, nil, args...)
	// One unreadable message should not hide the rest of a listing.
	var p *partial
	if err != nil && !errors.As(err, &p) {
		return err
	}
	return json.Unmarshal(data, dst)
}
func (h himalaya) groups() ([]*group, error) {
	return h.listGroups(false)
}
func (h himalaya) listGroups(counts bool) ([]*group, error) {
	var result struct {
		Mailboxes []*group
		Errors    *[]struct{}
	}
	args := []string{"mailbox", "list"}
	if counts {
		args = append(args, "--counts")
	}
	if err := h.get(&result, args...); err != nil {
		return nil, err
	}
	// Older versions omit this key and can return blank messages.
	if result.Errors == nil {
		return nil, errors.New("sapa needs Himalaya 3 or newer")
	}
	return result.Mailboxes, nil
}
func (h himalaya) list(box string, page, size int, query string) ([]*envelope, error) {
	args := []string{"envelope", "list", "--mailbox=" + box, "-p", strconv.Itoa(page), "-s", strconv.Itoa(size)}
	if query != "" {
		args[1] = "search"
		args = append(args, "--", query)
	}
	var result struct{ Envelopes []*envelope }
	if err := h.get(&result, args...); err != nil {
		return nil, err
	}
	for _, r := range result.Envelopes {
		for _, f := range r.Flags {
			switch f.IANA {
			case "seen":
				r.seen = true
			case "flagged":
				r.flagged = true
			}
		}
	}
	return result.Envelopes, nil
}
func (h himalaya) fetchMessage(box, id string, seen bool) (*message, error) {
	args := []string{"message", "read", "--mailbox=" + box}
	if seen {
		args = append(args, "--seen")
	}
	var msg message
	if err := h.get(&msg, append(args, "--", id)...); err != nil {
		return nil, err
	}
	return &msg, nil
}
func (h himalaya) flag(box, id, name string, on bool) error {
	return h.flagMany(box, []string{id}, name, on)
}
func (h himalaya) flagMany(box string, ids []string, name string, on bool) error {
	action := "remove"
	if on {
		action = "add"
	}
	_, err := h.run(false, nil, append([]string{"flag", action, "--mailbox=" + box, "--flag", name, "--"}, ids...)...)
	return err
}
func (h himalaya) move(box, id, target string) error {
	return h.moveMany(box, []string{id}, target)
}
func (h himalaya) moveMany(box string, ids []string, target string) error {
	_, err := h.run(false, nil, append([]string{"message", "move", "--from=" + box, "--to=" + target, "--"}, ids...)...)
	return err
}
func (h himalaya) template(box, id string, all bool) (*draft, error) {
	args := []string{"message", "compose", "--body", ""}
	if id != "" {
		args = []string{"message", "reply", "--mailbox=" + box, "--body", ""}
		if all {
			args = append(args, "--all")
		}
		args = append(args, "--", id)
	}
	data, err := h.run(true, nil, args...)
	if err != nil {
		return nil, err
	}
	return parseTemplate(data)
}

// send returns a warning when the message went out but a later step, such as
// saving a copy, failed. Treating that as an error would invite a second send.
func (h himalaya) send(data []byte) (warning string, err error) {
	_, err = h.run(false, data, "message", "send")
	var p *partial
	if errors.As(err, &p) {
		return p.Error(), nil
	}
	return "", err
}

func addresses(items []address, short bool) string {
	var names []string
	for _, a := range items {
		name := a.Email
		if a.Name != "" {
			name = a.Name
			if !short {
				name += " <" + a.Email + ">"
			}
		}
		names = append(names, name)
	}
	return strings.Join(names, ", ")
}

// htmlText collapses white space as a browser does, with at most one blank
// line between blocks.
type htmlText struct {
	strings.Builder
	space  bool
	breaks int
}

func (t *htmlText) newline(n int) { t.breaks = max(t.breaks, n) }
func (t *htmlText) write(s string, pre bool) {
	for _, r := range s {
		switch {
		case pre && r == '\n':
			t.breaks++
			t.space = false
			continue
		case unicode.IsSpace(r) && !pre:
			t.space = true
			continue
		case r == '\u034f' || r == '\u00ad' || r == '\u200b' || r == '\ufeff':
			// Invisible filler, common in newsletter previews.
			continue
		case r == '\u200c' && (t.space || t.breaks > 0):
			continue // filler here, but meaningful inside words
		}
		if t.Len() > 0 {
			if t.breaks > 0 {
				t.WriteString(strings.Repeat("\n", t.breaks))
			} else if t.space {
				t.WriteByte(' ')
			}
		}
		t.space, t.breaks = false, 0
		t.WriteRune(r)
	}
}
func plainHTML(src string) string {
	z := html.NewTokenizer(strings.NewReader(src))
	var out htmlText
	hidden, pre := 0, 0
	for {
		kind := z.Next()
		switch kind {
		case html.ErrorToken:
			return strings.TrimSpace(out.String())
		case html.TextToken:
			if hidden == 0 {
				out.write(string(z.Text()), pre > 0)
			}
		case html.StartTagToken, html.SelfClosingTagToken, html.EndTagToken:
			name, _ := z.TagName()
			step := 0
			switch kind {
			case html.StartTagToken:
				step = 1
			case html.EndTagToken:
				step = -1
			}
			switch string(name) {
			case "head", "script", "style", "title":
				hidden = max(0, hidden+step)
			case "pre":
				pre = max(0, pre+step)
				out.newline(2)
			case "br":
				out.breaks = min(2, out.breaks+1)
			case "p", "h1", "h2", "h3", "h4", "h5", "h6", "blockquote", "ul", "ol", "table":
				out.newline(2)
			case "div", "li", "tr", "hr":
				out.newline(1)
			case "td", "th":
				out.space = true
			}
		}
	}
}

// Some newsletters put their whole HTML page in the plain-text part.
func containsPage(text string) bool {
	text = strings.ToLower(text)
	start := strings.Index(text, "<html")
	return start >= 0 && strings.Contains(text[start:], "</html>")
}
func (msg message) article() string {
	h := msg.Headers
	var out strings.Builder
	fmt.Fprintf(&out, "From: %s\nTo: %s\n", addresses(h.From, false), addresses(h.To, false))
	if len(h.Cc) > 0 {
		fmt.Fprintf(&out, "Cc: %s\n", addresses(h.Cc, false))
	}
	fmt.Fprintf(&out, "Date: %s\nSubject: %s\n", h.Date, h.Subject)
	return out.String() + msg.content()
}

// content is what follows the headers: attachment names and the text.
func (msg message) content() string {
	var out strings.Builder
	for _, p := range msg.Parts {
		if p.Filename != "" {
			fmt.Fprintln(&out, "Attachment:", p.Filename)
		}
	}
	body := msg.Text
	if body == "" || msg.HTML != "" && containsPage(body) {
		if text := plainHTML(msg.HTML); text != "" {
			body = text
		}
	}
	if body == "" {
		body = "(no text)"
	}
	return out.String() + "\n" + body
}
