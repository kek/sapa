package main

import (
	"flag"
	"fmt"
	"os"
	"os/signal"
	"slices"
	"sort"
	"strings"
	"syscall"

	tea "github.com/charmbracelet/bubbletea"
)

type model struct {
	backend             himalaya
	size, width, height int
	groups              []*group
	counts              *countRequest
	cache               summaryCache
	active              *group
	archiveID           string
	picker              *folderPicker
	groupPos            int
	onlyUnread          bool

	summary
	origin   *origin
	entries  []entry
	pos      int
	threaded bool
	folded   map[string]bool
	marked   map[string]bool
	// gone holds messages moved out of a folder, to leave out of lists kept
	// from before the move.
	gone                map[goneKey]bool
	body, openID, title string
	opened              *message
	layout              layout
	raw                 string
	lines               []string
	offset              int

	help, prefix, busy bool
	// alert is a failed change, shown until Esc. alerts counts the others
	// since.
	alert  string
	alerts int
	// quitting waits for changes to reach the server. abandoned means the
	// user chose to quit without them.
	quitting, abandoned bool
	// splash covers the first mail check unless a key is pressed.
	splash  bool
	status  string
	prompt  *prompt
	draft   *draft
	pending []tea.KeyMsg

	bodies    map[bodyKey]*body
	bodyOrder []bodyKey
	// maxFetching is zero in tests that do not want prefetching.
	fetching, maxFetching int
	writes                writer
	// edits counts changes made on screen, so a quiet refresh that started
	// before one can tell that it is stale.
	edits      int
	background []tea.Cmd

	resuming, leaving *place
}

func newModel(h himalaya, size int) *model {
	return &model{backend: h, size: size, threaded: true, folded: map[string]bool{}, marked: map[string]bool{}, gone: map[goneKey]bool{}, busy: true, status: "Checking mail…"}
}
func (m *model) visible() []*group {
	if !m.onlyUnread {
		return m.groups
	}
	var groups []*group
	for _, g := range m.groups {
		if g.Unread == nil || *g.Unread != 0 {
			groups = append(groups, g)
		}
	}
	return groups
}
func (m *model) group() *group {
	if m.active != nil {
		return m.active
	}
	groups := m.visible()
	if len(groups) == 0 {
		return nil
	}
	return groups[m.groupPos]
}
func (m *model) current() *envelope {
	if len(m.entries) == 0 {
		return nil
	}
	return m.entries[m.pos].envelope
}

// Commands do I/O off the UI loop. Only Update applies results to the model.
type completed func() tea.Cmd
type failure struct{ error }

// request first waits for changes on their way to the server, so that a
// listing cannot overtake them.
func request[T any](m *model, label string, work func() (T, error), apply func(T) tea.Cmd) tea.Cmd {
	return start(m, label, func() (T, error) {
		m.writes.wait()
		return work()
	}, apply)
}
func start[T any](m *model, label string, work func() (T, error), apply func(T) tea.Cmd) tea.Cmd {
	m.busy = true
	m.status = label + "…"
	return func() tea.Msg {
		value, err := work()
		if err != nil {
			return failure{err}
		}
		return completed(func() tea.Cmd { return apply(value) })
	}
}
func (m *model) change(label string, work func() error, apply func() tea.Cmd) tea.Cmd {
	return request(m, label, func() (struct{}, error) { return struct{}{}, work() }, func(struct{}) tea.Cmd { return apply() })
}
func (m *model) Init() tea.Cmd {
	return m.checkMail()
}
func (m *model) checkMail() tea.Cmd {
	old := m.group()
	m.counts = nil
	m.cache = nil
	return request(m, "Checking mail", m.backend.groups, func(groups []*group) tea.Cmd {
		counts := m.showGroups(groups, old)
		if p := m.resuming; p != nil {
			m.resuming = nil
			return tea.Batch(counts, m.resumePlace(p))
		}
		return counts
	})
}
func (m *model) showGroups(groups []*group, old *group) tea.Cmd {
	sort.SliceStable(groups, func(i, j int) bool {
		return strings.EqualFold(groups[i].Name, "inbox") && !strings.EqualFold(groups[j].Name, "inbox")
	})
	m.groups = groups
	var err error
	m.archiveID, err = m.backend.loadArchive()
	if err != nil {
		m.status = "Cannot load archive folder: " + err.Error()
	}
	m.selectGroup(old)
	return m.fetchCounts()
}
func (m *model) load(page int, query string, refresh bool) tea.Cmd {
	g := m.group()
	if g == nil {
		return nil
	}
	if refresh {
		m.cache = nil
	}
	switching := m.active != nil && query != m.query
	keep := ""
	if r := m.current(); r != nil && (refresh || switching) {
		keep = r.ID
	}
	if (m.active == nil || switching) && page == 1 && !refresh {
		if rows, fresh, ok := m.cache.lookup(g.mailbox(), query); ok {
			rows = m.present(g.mailbox(), rows)
			m.showSummary(g, summary{page: 1, query: query, rows: rows, pages: [][]*envelope{rows}}, keep)
			if fresh {
				return nil
			}
			return m.refreshQuietly(true)
		}
	}
	next := summary{page: page, query: query}
	if m.active != nil && !refresh && m.query == query {
		next.pages = slices.Clone(m.pages)
	}
	return request(m, "Fetching summary", func() (summary, error) {
		err := next.fetch(m.backend.list, g.mailbox(), m.size, refresh)
		return next, err
	}, func(s summary) tea.Cmd {
		if len(s.rows) == 0 && s.page > 1 && !refresh {
			m.status = "No older articles"
			return nil
		}
		if s.page == 1 && (query == "" || (query == unreadQuery && (refresh || m.active == nil || switching))) {
			m.remember(g.mailbox(), query, s.rows)
		}
		m.showSummary(g, s, keep)
		return nil
	})
}
func (m *model) showSummary(g *group, s summary, keep string) {
	m.noteOrigin(s)
	if g != m.active {
		clear(m.marked)
	}
	m.active = g
	m.summary = s
	clear(m.folded)
	m.hide()
	m.rebuild(keep)
}
func (m *model) hide() {
	m.body, m.openID, m.title = "", "", ""
	m.opened = nil
	m.layout, m.raw = article, ""
	m.lines = nil
	m.offset = 0
}
func (m *model) seen(r *envelope, on bool) { m.setSeen(m.active, r, on) }

// The user may have left the group when a background mark fails.
func (m *model) setSeen(g *group, r *envelope, on bool) {
	if r.seen == on {
		return
	}
	m.changed(g, r)
	r.seen = on
	if row := m.current(); row != nil && g == m.active && m.threaded && len(m.folded) > 0 {
		m.rebuild(row.ID)
	}
	if count := g.Unread; count != nil {
		if on {
			*count = max(0, *count-1)
		} else {
			*count++
		}
	}
}
func (m *model) read() tea.Cmd { return m.readAt(m.pos) }

// mark acts on the marked rows, if any, or else on the selected one. The
// screen changes at once, and back again if the server refuses.
func (m *model) mark(k string) tea.Cmd {
	rows := m.markedRows()
	batch := len(rows) > 0
	if !batch {
		rows = []*envelope{m.current()}
	}
	g, box, list := m.active, m.active.mailbox(), idsOf(rows)
	name, on := "seen", k == "d"
	if k == "!" {
		// Flag them all unless all are flagged already.
		name, on = "flagged", slices.ContainsFunc(rows, func(r *envelope) bool { return !r.flagged })
	}
	set := func(r *envelope, on bool) {
		if name == "seen" {
			m.setSeen(g, r, on)
		} else {
			m.changed(g, r)
			r.flagged = on
		}
	}
	var before []bool
	for _, r := range rows {
		before = append(before, r.seen)
		if name == "flagged" {
			before[len(before)-1] = r.flagged
		}
		set(r, on)
	}
	m.unmark(rows)
	if k == "d" && !batch {
		m.pos = min(m.pos+1, len(m.entries)-1)
	}
	label := map[string]string{"d": "Mark read", "u": "Mark unread", "!": "Unflag"}[k]
	if k == "!" && on {
		label = "Flag"
	}
	return m.write(label+": "+titles(rows), func() error { return m.backend.flagMany(box, list, name, on) }, func(err error) tea.Cmd {
		for i, r := range rows {
			set(r, before[i])
		}
		m.warn("Cannot update flags: " + err.Error())
		return nil
	})
}

// moveMessage moves the marked messages, or else the selected one. Archiving
// or reporting spam with the reading pane open moves the displayed message and
// opens the next. action names the move ("Archive", "Spam"); empty means a
// plain move to the target. The list changes at once while the move reaches
// the server.
func (m *model) moveMessage(target, action string) tea.Cmd {
	if target == "" {
		return nil
	}
	rows := m.markedRows()
	batch := len(rows) > 0
	reading := !batch && action != "" && m.body != ""
	pos := m.pos
	if reading {
		pos = m.openPosition()
		if pos < 0 && len(m.folded) > 0 {
			// The cursor may have folded a branch containing the open mail.
			clear(m.folded)
			m.rebuild(m.openID)
			pos = m.openPosition()
		}
		if pos < 0 {
			m.status = "Displayed message is no longer in the summary"
			return nil
		}
	}
	if !batch {
		if len(m.entries) == 0 {
			return nil
		}
		rows = []*envelope{m.entries[pos].envelope}
	}
	box, list := m.active.mailbox(), idsOf(rows)
	work := func() error { return m.backend.moveMany(box, list, target) }
	var sources []*group
	if m.allMail() {
		sources = m.sources()
		var boxes []string
		for _, g := range sources {
			boxes = append(boxes, g.mailbox())
		}
		work = func() error {
			for _, r := range rows {
				if err := m.backend.moveCopies(box, r, boxes, target); err != nil {
					return err
				}
			}
			return nil
		}
	}
	m.movedOut(target, sources)
	m.unmark(rows)
	for _, id := range list {
		m.gone[goneKey{box, id}] = true
	}
	g, query := m.active, m.query
	label, verb := action, "move"
	switch action {
	case "":
		label = "Move to " + target
		if f := m.folder(target); f != nil {
			label = "Move to " + f.Name
		}
	case "Archive":
		verb = "archive"
	case "Spam":
		verb = "move to spam"
	}
	done := m.write(label+": "+titles(rows), work, func(err error) tea.Cmd {
		m.warn("Cannot " + verb + ": " + err.Error())
		for _, id := range list {
			delete(m.gone, goneKey{box, id})
		}
		// Refreshes started before the failure would hide the mail again.
		m.edits++
		if m.active != g || m.query != query {
			return nil
		}
		// Show what is really there. Moves that worked stay moved.
		return m.load(m.page, m.query, true)
	})
	if reading {
		return tea.Batch(done, m.afterArchive(pos))
	}
	moved := func(id string) bool { return slices.Contains(list, id) }
	if moved(m.openID) {
		m.hide()
	}
	keep := ""
	if r := m.current(); r != nil && !moved(r.ID) {
		keep = r.ID
	}
	// A message in a folder of all mail stays there, so a fresh list would
	// bring it back. forget drops it from every loaded page.
	for _, id := range list {
		m.forget(id)
	}
	m.rebuild(keep)
	if keep == "" {
		m.pos = min(pos, max(0, len(m.entries)-1))
	}
	return tea.Batch(done, m.refreshQuietly(false))
}
func (m *model) navigate(delta int, key string) tea.Cmd {
	unread := key == "n" || key == "p"
	if m.active != nil {
		// Arrow and control keys move just the summary cursor. Letter
		// navigation follows the displayed message when the pane is open.
		follow := m.body != "" && (unread || key == "N" || key == "P")
		start := m.pos
		if follow {
			if open := m.openPosition(); open >= 0 {
				start = open
			}
		}
		for i := start + delta; i >= 0 && i < len(m.entries); i += delta {
			if unread && m.entries[i].seen {
				continue
			}
			if follow {
				return m.readAt(i)
			}
			m.pos = i
			return nil
		}
		m.status = "No more matching rows on this page"
	} else {
		groups := m.visible()
		for i := m.groupPos + delta; i >= 0 && i < len(groups); i += delta {
			if n := groups[i].Unread; unread && n != nil && *n == 0 {
				continue
			}
			m.groupPos = i
			return nil
		}
		m.status = "No more matching rows"
	}
	return nil
}
func (m *model) update(msg tea.Msg) tea.Cmd {
	var background tea.Cmd
	switch msg := msg.(type) {
	case countsReady:
		m.applyCounts(msg)
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.reflow()
	case tea.KeyMsg:
		m.splash = false
		// A terminal read can contain several rapid keystrokes, e.g. B m.
		if msg.Type == tea.KeyRunes && !msg.Paste && !msg.Alt && len(msg.Runes) > 1 {
			for _, r := range msg.Runes {
				m.pending = append(m.pending, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
			}
		} else {
			m.pending = append(m.pending, msg)
		}
	case completed:
		splash := m.splash
		m.busy = false
		m.splash = false
		m.status = ""
		if cmd := msg(); cmd != nil {
			if m.busy {
				// Go straight to the saved place, not by way of the folders.
				m.splash = splash && m.active == nil
				return cmd
			}
			background = cmd
		}
	case written:
		if msg.err != nil {
			background = msg.fail(msg.err)
		}
	case quietly:
		background = msg()
	case quitReady:
		background = m.quitWhenReady(msg)
	case failure:
		m.splash = false
		if m.body != "" && m.openID == "" {
			// The archive succeeded, but fetching its successor failed.
			m.hide()
		}
		m.busy = false
		m.status = msg.Error()
		if m.draft != nil {
			m.status += " · m resumes draft"
		}
		m.pending = nil
	}
	for !m.busy && len(m.pending) > 0 {
		key := m.pending[0]
		m.pending = m.pending[1:]
		m.status = ""
		if cmd := m.key(key); cmd != nil {
			return tea.Batch(background, cmd)
		}
	}
	return background
}
func (m *model) key(key tea.KeyMsg) tea.Cmd {
	k := key.String()
	if m.picker != nil {
		return m.pickFolder(key)
	}
	if m.prompt != nil {
		return m.input(key)
	}
	if m.prefix {
		m.prefix = false
		if k == "m" {
			m.openPicker(moveTo)
		}
		return nil
	}
	if m.quitting {
		// Pressing q again quits without waiting. Any other key stays.
		m.quitting = false
		m.status = ""
		if k == "q" || k == "ctrl+c" {
			m.abandoned = true
			return tea.Quit
		}
	}
	if k == "esc" && m.alert != "" {
		m.alert, m.alerts = "", 0
		return nil
	}
	m.noteLeaving(k)
	if m.help && (k == "esc" || k == "ctrl+g") {
		m.help = false
		m.reflow()
		return nil
	}
	if m.body != "" && (k == "q" || k == "esc") {
		m.hide()
		return nil
	}
	if k == "esc" && m.active != nil && m.origin != nil {
		return m.leaveSearch()
	}
	switch k {
	case "?":
		m.help = !m.help
		m.reflow()
	case "q", "ctrl+c":
		if m.active != nil {
			m.active = nil
			m.summary = summary{}
			m.entries = nil
			m.hide()
			m.groupPos = min(m.groupPos, max(0, len(m.visible())-1))
		} else if m.draft == nil {
			return m.quit()
		} else {
			m.ask("Discard unsent draft and quit? [y/N] ", "", func(s string) tea.Cmd {
				if s == "y" {
					return m.quit()
				}
				return nil
			})
		}
	case "A":
		m.openPicker(chooseArchive)
	case "s":
		return m.chooseAccount()
	case "m":
		return m.compose(k)
	case "n", "N", "down", "ctrl+n":
		return m.navigate(1, k)
	case "p", "P", "up", "ctrl+p":
		return m.navigate(-1, k)
	case "<", "home", ">", "end":
		last := k == ">" || k == "end"
		if m.active != nil {
			m.pos = 0
			if last {
				m.pos = max(0, len(m.entries)-1)
			}
		} else {
			m.groupPos = 0
			if last {
				m.groupPos = max(0, len(m.visible())-1)
			}
		}
	default:
		if m.active != nil {
			return m.summaryKey(k)
		}
		switch k {
		case "g":
			return m.checkMail()
		case "l", "L":
			m.onlyUnread = k == "l"
			m.groupPos = 0
		case "enter", "ctrl+j":
			return m.load(1, "", false)
		case " ":
			return m.load(1, unreadQuery, false)
		}
	}
	return nil
}
func (m *model) summaryKey(k string) tea.Cmd {
	switch k {
	case "l", "L":
		search, unread := splitUnread(m.query)
		if query := joinUnread(search, k == "l" && !unread); query != m.query {
			return m.load(1, query, false)
		}
		return nil
	case "g":
		return m.load(m.page, m.query, true)
	case "/":
		search, unread := splitUnread(m.query)
		label := "Search: "
		if unread {
			label = "Search unread: "
		}
		m.ask(label, search, func(q string) tea.Cmd { return m.load(1, joinUnread(q, unread), true) })
	case "]":
		return m.load(m.page+1, m.query, false)
	case "[":
		if m.page > 1 {
			return m.load(m.page-1, m.query, false)
		}
	}
	r := m.current()
	if r == nil {
		return nil
	}
	step := max(1, m.bodyHeight()-1)
	if m.body == "" && (k == "pgdown" || k == "pgup") {
		rows := max(1, m.count()-1)
		if k == "pgup" {
			rows = -rows
		}
		m.pos = max(0, min(m.pos+rows, len(m.entries)-1))
		return nil
	}
	switch k {
	case "enter", "ctrl+j":
		return m.read()
	case " ", "pgdown":
		// Only Space moves on to another message.
		if m.body == "" || k == " " && r.ID != m.openID {
			return m.read()
		}
		if k == " " && m.offset >= m.bottom() {
			return m.navigate(1, "n")
		}
		m.offset = min(m.bottom(), m.offset+step)
	case "b", "backspace", "ctrl+h", "pgup":
		m.offset = max(0, m.offset-step)
	case "h", "H":
		return m.openHTML(launchViewer, k == "h")
	case "f":
		return m.findSender()
	case "v":
		return m.toggleLayout(allHeaders)
	case "V":
		return m.toggleLayout(rawSource)
	case "d", "u", "!":
		return m.mark(k)
	case ".":
		m.toggleMark()
	case ":":
		m.markAll()
	case "t", "tab":
		if k == "t" {
			m.threaded = !m.threaded
			// A selected ancestor can belong to a different loaded page.
			// Keep the selection on the same message when leaving thread view.
			if !m.threaded && !slices.Contains(m.rows, r) {
				for i, page := range m.pages {
					if slices.Contains(page, r) {
						m.page, m.rows = i+1, page
						break
					}
				}
			}
			clear(m.folded)
		} else if m.entries[m.pos].branch {
			if m.folded[r.ID] {
				delete(m.folded, r.ID)
			} else {
				m.folded[r.ID] = true
			}
		}
		m.rebuild(r.ID)
	case "a":
		return m.archive()
	case "X":
		return m.spam()
	case "B":
		m.prefix = true
		m.status = "B-   m move to mailbox"
	case "r", "R":
		return m.compose(k)
	}
	return nil
}

func main() {
	if len(os.Args) == 2 && os.Args[1] == "--html-viewer" {
		if err := runViewer(); err != nil {
			fmt.Println(err)
			os.Exit(1)
		}
		return
	}
	var h himalaya
	var size int
	flag.StringVar(&h.account, "a", "", "Himalaya account")
	flag.StringVar(&h.account, "account", "", "Himalaya account")
	flag.StringVar(&h.config, "c", "", "Himalaya config file")
	flag.StringVar(&h.config, "config", "", "Himalaya config file")
	flag.IntVar(&size, "s", 100, "Maximum messages per page")
	flag.IntVar(&size, "page-size", 100, "Maximum messages per page")
	flag.Parse()
	if size < 1 || flag.NArg() != 0 {
		flag.Usage()
		os.Exit(2)
	}
	h.pool = newPool()
	m := newModel(h, size)
	m.splash = true
	m.maxFetching = parallelFetches
	saved, err := loadPlace(h.config)
	if err != nil {
		fmt.Fprintln(os.Stderr, "Cannot load your last place:", err)
	}
	m.resume(saved)
	program := tea.NewProgram(m, tea.WithAltScreen())
	// Closing the terminal window should keep the place too.
	hangup := make(chan os.Signal, 1)
	signal.Notify(hangup, syscall.SIGHUP)
	go func() {
		<-hangup
		program.Quit()
	}()
	_, err = program.Run()
	if p := m.exitPlace(); p != nil {
		if err := savePlace(h.config, p); err != nil {
			fmt.Fprintln(os.Stderr, "Cannot save your place:", err)
		}
	}
	// The screen already waited if the user chose to quit without them.
	if !m.abandoned {
		m.writes.finish(quitWait)
	}
	reportUnsent(os.Stderr, m.writes.unsent())
	m.backend.close()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
