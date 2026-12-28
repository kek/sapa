package main

import (
	"bufio"
	"errors"
	"fmt"
	"html"
	"io"
	"os"
	"os/exec"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	xhtml "golang.org/x/net/html"
)

// Use the displayed message in split view, even if the cursor moved.
// Only mark a newly opened message seen after the viewer has loaded it.
// Without remote, the window loads nothing from the network.
func (m *model) openHTML(show func(*message) error, remote bool) tea.Cmd {
	row, box := m.current(), m.active.mailbox()
	markSeen := m.body == "" && !row.seen
	id := row.ID
	var msg *message
	if m.body != "" {
		id, msg = m.openID, m.opened
	} else {
		msg = m.bodies[m.bodyKey(row)].loaded()
	}
	return m.change("Opening HTML", func() error {
		if msg == nil {
			fetched, err := m.backend.fetchMessage(box, id, false)
			if err != nil {
				return err
			}
			msg = fetched
		}
		// The cached message is shared with other goroutines.
		copied := *msg
		copied.remote = remote
		if hasInlineImages(msg.HTML) {
			raw, err := m.backend.fetchRaw(box, id)
			if err != nil {
				return err
			}
			copied.inline = inlineImages(raw)
		}
		msg = &copied
		if err := show(msg); err != nil {
			return err
		}
		if markSeen {
			if err := m.backend.flag(box, id, "seen", true); err != nil {
				return fmt.Errorf("HTML opened, could not mark read: %w", err)
			}
		}
		return nil
	}, func() tea.Cmd {
		if markSeen {
			m.seen(row, true)
		}
		m.status = "HTML window opened"
		return nil
	})
}

// Keep GTK's main loop in a child process. No message files, local HTTP
// server or message content in process arguments are needed.
func launchViewer(msg *message) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	cmd := exec.Command(exe, "--html-viewer")
	cmd.Env = viewerEnv(os.Environ())
	cmd.Stdin = strings.NewReader(msg.document())
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err = cmd.Start(); err != nil {
		return err
	}
	ready := make(chan string, 1)
	go func() {
		line, _ := bufio.NewReader(stdout).ReadString('\n')
		ready <- strings.TrimSpace(line)
		cmd.Wait()
	}()
	select {
	case line := <-ready:
		if line == "ready" {
			return nil
		}
		if line == "" {
			return errors.New("HTML viewer exited before loading")
		}
		return errors.New(line)
	case <-time.After(20 * time.Second):
		cmd.Process.Kill()
		return errors.New("HTML viewer timed out")
	}
}

// viewerEnv puts the build's GIO modules and GSettings schemas first in the
// viewer's search paths. Without the schemas WebKitGTK loads a page but
// never draws it, and only a shell set up by Nix tends to have them: started
// from a desktop launcher, the window stays blank.
func viewerEnv(env []string) []string {
	if gioModules == "" && schemaDirs == "" {
		return nil // inherit
	}
	get := func(key string) (string, bool) {
		for i := len(env) - 1; i >= 0; i-- {
			if k, v, ok := strings.Cut(env[i], "="); ok && k == key {
				return v, true
			}
		}
		return "", false
	}
	out := append([]string(nil), env...)
	if gioModules != "" {
		old, _ := get("GIO_EXTRA_MODULES")
		out = append(out, "GIO_EXTRA_MODULES="+strings.Trim(gioModules+":"+old, ":"))
	}
	if schemaDirs != "" {
		old, ok := get("XDG_DATA_DIRS")
		if !ok || old == "" {
			old = "/usr/local/share:/usr/share" // the spec's default when unset
		}
		out = append(out, "XDG_DATA_DIRS="+schemaDirs+":"+old)
	}
	return out
}

const pageStart = `<!doctype html><html><head><meta charset="utf-8">
<meta http-equiv="Content-Security-Policy" content="default-src 'none'; style-src 'unsafe-inline'; img-src {images}; base-uri 'none'; form-action 'none'">
<meta name="referrer" content="no-referrer">
<style>
body{margin:0;background:#f4f4fa;color:#242337;font:16px/1.55 system-ui,sans-serif}
main{max-width:860px;margin:24px auto;background:white;border-radius:12px;overflow:hidden}
header{padding:22px 28px;border-top:5px solid #8061df;border-bottom:1px solid #e6e5ef;font-size:14px;overflow-wrap:anywhere}
h1{font-size:21px;line-height:1.3;margin:0 0 10px}
header div{color:#605e77}
article{padding:24px;contain:paint;overflow:auto;overflow-wrap:anywhere}
img{max-width:100%}pre{white-space:pre-wrap} a{color:#5444c8}
</style></head><body><main><header>`

func (msg message) document() string {
	var out strings.Builder
	sources := "data:"
	if msg.remote {
		sources += " https: http:"
	}
	out.WriteString(strings.Replace(pageStart, "{images}", sources, 1))
	h := msg.Headers
	fmt.Fprintf(&out, "<h1>%s</h1><strong>%s</strong><div>%s</div>", html.EscapeString(h.Subject), html.EscapeString(addresses(h.From, false)), html.EscapeString(h.Date))
	out.WriteString("</header><article>")
	if strings.TrimSpace(msg.HTML) == "" {
		out.WriteString("<pre>" + html.EscapeString(msg.Text) + "</pre>")
	} else {
		renderMail(&out, strings.NewReader(msg.HTML), msg.inline, msg.remote)
	}
	out.WriteString("</article></main></body></html>")
	return out.String()
}

// Rebuild passive markup only. CSP also blocks external CSS resources.
// With remote, images on the web load, except tracking pixels; inline holds
// the message's own images by Content-ID.
func renderMail(out io.Writer, src io.Reader, inline map[string]string, remote bool) {
	doc, err := xhtml.Parse(src)
	if err != nil {
		return
	}
	var render func(*xhtml.Node)
	render = func(n *xhtml.Node) {
		if n.Type == xhtml.TextNode {
			io.WriteString(out, html.EscapeString(n.Data))
			return
		}
		if n.Namespace != "" {
			return
		}
		tag := ""
		if n.Type == xhtml.ElementNode {
			switch n.Data {
			case "head", "script", "style", "iframe", "object", "embed", "template", "noscript", "textarea", "select", "button", "audio", "video":
				return
			case "img":
				if trackingPixel(n) {
					return
				}
				fallthrough
			case "p", "br", "hr", "a", "div", "section", "span", "b", "strong", "em", "i", "u", "s", "del", "pre", "code", "blockquote", "ol", "ul", "li", "dl", "dt", "dd", "h1", "h2", "h3", "h4", "h5", "h6", "small", "sub", "sup", "center", "font", "table", "thead", "tbody", "tfoot", "tr", "th", "td", "caption", "address", "figure", "figcaption":
				tag = n.Data
				fmt.Fprint(out, "<", tag)
				for _, a := range n.Attr {
					if a.Namespace != "" {
						continue
					}
					switch a.Key {
					case "style", "dir", "lang", "alt", "title", "align", "valign", "width", "height", "bgcolor", "color", "face", "size", "colspan", "rowspan", "border", "cellspacing", "cellpadding":
					case "src":
						if tag != "img" {
							continue
						}
						if a.Val = imageSource(a.Val, inline, remote); a.Val == "" {
							continue
						}
					case "href":
						if tag != "a" || (!strings.HasPrefix(a.Val, "https://") && !strings.HasPrefix(a.Val, "http://")) {
							continue
						}
					default:
						continue
					}
					fmt.Fprintf(out, ` %s="%s"`, a.Key, html.EscapeString(a.Val))
				}
				fmt.Fprint(out, ">")
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			render(c)
		}
		if tag != "" && tag != "img" && tag != "br" && tag != "hr" {
			fmt.Fprint(out, "</", tag, ">")
		}
	}
	render(doc)
}
