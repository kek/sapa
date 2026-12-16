package main

import (
	"regexp"
	"slices"
	"strings"
)

type entry struct {
	*envelope
	depth               int
	branch              bool
	descendants, unread int
	connector           string
}

var replyPrefix = regexp.MustCompile(`(?i)^(?:(?:re|aw|sv)(?:\[\d+\])?\s*:\s*)+`)

func threadSubject(subject string) (string, bool) {
	subject = strings.Join(strings.Fields(strings.ToLower(subject)), " ")
	base := replyPrefix.ReplaceAllString(subject, "")
	return base, base != subject
}

func messageID(s string) string {
	return strings.Trim(strings.TrimSpace(s), "<> \t\r\n")
}

// Prefer explicit parent links, then the nearest available ancestor. For
// missing parents, keep siblings together under the oldest visible reply.
func threadParents(rows []*envelope) map[*envelope]*envelope {
	byID := map[string]*envelope{}
	for _, r := range rows {
		if id := messageID(r.MessageID); id != "" {
			byID[id] = r
		}
	}
	parents := map[*envelope]*envelope{}
	missing := map[string]*envelope{}
	for _, r := range slices.Backward(rows) {
		var absent string
		for _, ids := range [][]string{r.InReplyTo, r.References} {
			for _, raw := range slices.Backward(ids) {
				id := messageID(raw)
				if id == "" || id == messageID(r.MessageID) {
					continue
				}
				if p := byID[id]; p != nil {
					parents[r] = p
					break
				}
				if absent == "" {
					absent = id
				}
			}
			if parents[r] != nil {
				break
			}
		}
		if parents[r] == nil && absent != "" {
			if first := missing[absent]; first != nil {
				parents[r] = first
			} else {
				missing[absent] = r
			}
		}
	}

	// Subject is a fallback for broken chains (e.g. replies via Sent).
	// Never merge two originals or guess between competing originals.
	originals := map[string][]*envelope{}
	for _, r := range rows {
		if parents[r] != nil {
			continue
		}
		if base, reply := threadSubject(r.Subject); base != "" && !reply {
			originals[base] = append(originals[base], r)
		}
	}
	replies := map[string]*envelope{}
	for _, r := range slices.Backward(rows) {
		if parents[r] != nil {
			continue
		}
		base, reply := threadSubject(r.Subject)
		if !reply || base == "" {
			continue
		}
		switch len(originals[base]) {
		case 1:
			parents[r] = originals[base][0]
		case 0:
			if first := replies[base]; first != nil {
				parents[r] = first
			} else {
				replies[base] = r
			}
		}
	}
	return parents
}

// Conversations follow the latest activity. Replies under each parent
// follow the reverse of Himalaya's newest-first envelope order.
func threads(rows []*envelope, folded map[string]bool) []entry {
	return threadView(rows, folded, nil)
}

func threadView(rows []*envelope, folded map[string]bool, current map[string]*envelope) []entry {
	parent := threadParents(rows)
	children := map[*envelope][]*envelope{}
	for _, r := range slices.Backward(rows) {
		if p := parent[r]; p != nil {
			children[p] = append(children[p], r)
		}
	}
	var entries []entry
	visited := map[*envelope]bool{}
	var onPage bool
	var walk func(*envelope, int, string, bool, bool) (int, int)
	walk = func(r *envelope, depth int, prefix string, last, hidden bool) (int, int) {
		if visited[r] {
			return 0, 0
		}
		visited[r] = true
		if current[r.ID] != nil {
			onPage = true
		}
		connector := ""
		if depth > 0 {
			if last {
				connector = prefix + "└─"
				prefix += "  "
			} else {
				connector = prefix + "├─"
				prefix += "│ "
			}
			if depth >= 6 {
				prefix = "… "
			}
		}
		index := len(entries)
		if !hidden {
			entries = append(entries, entry{envelope: r, depth: depth, connector: connector})
		}
		total, unread := 0, 0
		for i, child := range children[r] {
			n, u := walk(child, depth+1, prefix, i == len(children[r])-1, hidden || folded[r.ID])
			total += n
			unread += u
		}
		if !hidden {
			e := &entries[index]
			e.branch = total > 0
			e.descendants = total
			e.unread = unread
		}
		if !r.seen {
			unread++
		}
		return total + 1, unread
	}
	for _, r := range rows {
		if visited[r] {
			continue
		}
		path := map[*envelope]bool{}
		for parent[r] != nil && !path[r] {
			path[r] = true
			r = parent[r]
		}
		start := len(entries)
		onPage = current == nil
		walk(r, 0, "", true, false)
		if !onPage {
			entries = entries[:start]
		}
	}
	return entries
}

// Include context from visited pages only for conversations touching this
// page. A current-page reply may itself be hidden under a folded parent.
func (s summary) threadedPage(folded map[string]bool) []entry {
	if len(s.pages) < 2 {
		return threads(s.rows, folded)
	}
	current := map[string]*envelope{}
	for _, r := range s.rows {
		current[r.ID] = r
	}
	var rows []*envelope
	added := map[string]bool{}
	for _, page := range s.pages {
		for _, r := range page {
			if added[r.ID] {
				continue
			}
			if newer := current[r.ID]; newer != nil {
				r = newer
			}
			added[r.ID] = true
			rows = append(rows, r)
		}
	}
	return threadView(rows, folded, current)
}
