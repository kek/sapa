package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/mail"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"unicode/utf8"

	tea "github.com/charmbracelet/bubbletea"
	msgmail "github.com/emersion/go-message/mail"
	"github.com/google/shlex"
)

type prompt struct {
	label, value, recipients string
	accept                   func(string) tea.Cmd
}

func (m *model) ask(label, value string, accept func(string) tea.Cmd) {
	m.prompt = &prompt{label: label, value: value, accept: accept}
}
func (m *model) input(key tea.KeyMsg) tea.Cmd {
	p := m.prompt
	switch key.Type {
	case tea.KeyEsc, tea.KeyCtrlG:
		m.prompt = nil
	case tea.KeyEnter, tea.KeyCtrlJ:
		m.prompt = nil
		return p.accept(strings.TrimSpace(p.value))
	case tea.KeyCtrlU:
		p.value = ""
	case tea.KeyBackspace, tea.KeyCtrlH:
		_, n := utf8.DecodeLastRuneInString(p.value)
		p.value = p.value[:len(p.value)-n]
	case tea.KeySpace:
		p.value += " "
	case tea.KeyRunes:
		p.value += clean(string(key.Runes))
	}
	return nil
}

type draft struct {
	header msgmail.Header
	text   string
}

func parseTemplate(data []byte) (*draft, error) {
	r, err := msgmail.CreateReader(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	defer r.Close()
	var body string
	for {
		part, err := r.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, err
		}
		inline, ok := part.Header.(*msgmail.InlineHeader)
		if !ok {
			continue
		}
		kind, _, err := inline.ContentType()
		if err != nil {
			return nil, err
		}
		if kind == "text/plain" {
			b, err := io.ReadAll(part.Body)
			if err != nil {
				return nil, err
			}
			body = strings.ReplaceAll(string(b), "\r\n", "\n")
			break
		}
	}
	var d draft
	for _, key := range []string{"From", "Message-ID", "Date", "In-Reply-To", "References", "Reply-To"} {
		if v := r.Header.Get(key); v != "" {
			d.header.Set(key, v)
		}
	}
	for _, key := range []string{"To", "Cc", "Subject"} {
		v, err := r.Header.Text(key)
		if err != nil {
			return nil, err
		}
		if key != "Subject" && v != "" {
			if list, err := r.Header.AddressList(key); err == nil && len(list) > 0 {
				var values []string
				for _, a := range list {
					switch {
					case a.Name == "":
						values = append(values, a.Address)
					case strings.ContainsAny(a.Name, `"<>,;:()@[]\`):
						values = append(values, a.String())
					default:
						values = append(values, a.Name+" <"+a.Address+">")
					}
				}
				v = strings.Join(values, ", ")
			}
		}
		d.text += key + ": " + v + "\n"
	}
	d.text += "\n\n" + body
	return &d, nil
}
func (d *draft) build() ([]byte, string, error) {
	text := strings.ReplaceAll(d.text, "\r\n", "\n")
	_, body, ok := strings.Cut(text, "\n\n")
	parsed, err := mail.ReadMessage(strings.NewReader(text))
	invalid := errors.New("Use To, Cc and Subject, then a blank line before the body")
	if !ok || err != nil {
		return nil, "", invalid
	}
	h := d.header.Copy()
	for key, values := range parsed.Header {
		if key != "To" && key != "Cc" && key != "Subject" {
			return nil, "", invalid
		}
		if len(values) > 1 {
			return nil, "", fmt.Errorf("Duplicate %s", key)
		}
	}
	if parsed.Header.Get("To") == "" {
		return nil, "", errors.New("Enter a To address")
	}
	var recipients []string
	for _, key := range []string{"To", "Cc"} {
		if value := parsed.Header.Get(key); value != "" {
			addrs, err := mail.ParseAddressList(value)
			if err != nil || len(addrs) == 0 {
				return nil, "", fmt.Errorf("Invalid %s", key)
			}
			h.SetAddressList(key, addrs)
			recipients = append(recipients, value)
		}
	}
	if subject := parsed.Header.Get("Subject"); subject != "" {
		h.SetSubject(subject)
	}
	h.SetContentType("text/plain", map[string]string{"charset": "utf-8"})
	var data bytes.Buffer
	writer, err := msgmail.CreateSingleInlineWriter(&data, h)
	if err != nil {
		return nil, "", err
	}
	if !strings.HasSuffix(body, "\n") {
		body += "\n"
	}
	if _, err = io.WriteString(writer, body); err != nil {
		return nil, "", err
	}
	if err = writer.Close(); err != nil {
		return nil, "", err
	}
	return data.Bytes(), strings.Join(recipients, ", "), nil
}

func (m *model) compose(k string) tea.Cmd {
	if m.draft != nil {
		m.ask("Resume existing draft? [y/N] ", "", func(answer string) tea.Cmd {
			if answer == "y" {
				return m.edit()
			}
			return nil
		})
		return nil
	}
	var box, id string
	if k != "m" {
		box, id = m.active.mailbox(), m.current().ID
	}
	return request(m, "Preparing draft", func() (*draft, error) { return m.backend.template(box, id, k == "R") }, func(d *draft) tea.Cmd { m.draft = d; return m.edit() })
}
func (m *model) edit() tea.Cmd {
	editor := os.Getenv("VISUAL")
	if editor == "" {
		editor = os.Getenv("EDITOR")
	}
	if editor == "" {
		editor = "vi"
	}
	args, err := shlex.Split(editor)
	if err != nil || len(args) == 0 {
		m.status = "Invalid editor · m resumes draft"
		return nil
	}
	dir, err := os.MkdirTemp("", "sapa-")
	if err != nil {
		m.status = err.Error()
		return nil
	}
	path := filepath.Join(dir, "message.eml")
	if err = os.WriteFile(path, []byte(m.draft.text), 0600); err != nil {
		os.RemoveAll(dir)
		m.status = err.Error()
		return nil
	}
	m.busy = true
	return tea.ExecProcess(exec.Command(args[0], append(args[1:], path)...), func(editorErr error) tea.Msg {
		defer os.RemoveAll(dir)
		text, err := os.ReadFile(path)
		if err != nil {
			return failure{err}
		}
		return completed(func() tea.Cmd {
			m.draft.text = string(text)
			m.confirm(editorErr)
			return nil
		})
	})
}
func (m *model) confirm(editorErr error) {
	data, recipients, err := m.draft.build()
	if editorErr != nil {
		err = fmt.Errorf("Editor exited with %v", editorErr)
	}
	label := "Send? y/e edit/d drop/RET keep "
	if err != nil {
		label = err.Error() + " · [e]dit [d]iscard [RET] keep "
		recipients = ""
	}
	m.ask(label, "", func(action string) tea.Cmd {
		switch action {
		case "y":
			if err == nil {
				return request(m, "Sending", func() (string, error) { return m.backend.send(data) }, func(warning string) tea.Cmd {
					m.draft = nil
					m.cache = nil
					m.status = "Sent"
					if warning != "" {
						m.status = "Sent, do not resend · " + warning
					}
					return nil
				})
			}
		case "e":
			return m.edit()
		case "d":
			m.draft = nil
			m.status = "Draft discarded"
			return nil
		}
		m.status = "Draft kept in memory · m to resume"
		return nil
	})
	m.prompt.recipients = recipients
}
