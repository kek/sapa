package main

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	tea "github.com/charmbracelet/bubbletea"
)

// Separate files keep independent accounts from overwriting one another.
func (h himalaya) archivePath() (string, error) {
	root, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	key := sha256.Sum256([]byte(h.account + "\x00" + absConfig(h.config)))
	return filepath.Join(root, "sapa", fmt.Sprintf("archive-%x.json", key[:16])), nil
}
func absConfig(config string) string {
	paths := filepath.SplitList(config)
	for i, path := range paths {
		if abs, err := filepath.Abs(path); err == nil {
			paths[i] = abs
		}
	}
	return strings.Join(paths, "\x00")
}
func (h himalaya) loadArchive() (string, error) {
	path, err := h.archivePath()
	if err != nil {
		return "", err
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	var id string
	err = json.Unmarshal(data, &id)
	return id, err
}
func (h himalaya) saveArchive(id string) error {
	path, err := h.archivePath()
	if err != nil {
		return err
	}
	return writeJSON(path, id)
}

// writeJSON replaces the file in one step, so a crash cannot leave half of it.
func writeJSON(path string, value any) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".new-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	err = json.NewEncoder(f).Encode(value)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), path)
}

type pickerMode int

const (
	chooseArchive pickerMode = iota
	archiveTo
	moveTo
	switchAccount
)

type folderPicker struct {
	folders []*group
	index   int
	filter  string
	mode    pickerMode

	accounts                       []*group
	currentAccount, defaultAccount string
}

func (m *model) openPicker(mode pickerMode) {
	p := &folderPicker{mode: mode}
	m.picker = p
	m.filterFolders("")
	if len(p.folders) == 0 {
		m.picker = nil
		m.status = "No destination folders available"
		return
	}
	if mode == moveTo {
		return
	}
	for i, g := range p.folders {
		if g.mailbox() == m.archiveID {
			p.index = i
			break
		}
		if strings.EqualFold(g.Name, "archive") {
			p.index = i
		}
	}
}
func (m *model) filterFolders(filter string) {
	p := m.picker
	p.filter = filter
	p.index = 0
	p.folders = nil
	choices := m.groups
	if p.mode == switchAccount {
		choices = p.accounts
	}
	for _, g := range choices {
		if p.mode != chooseArchive && g == m.active {
			continue
		}
		if strings.Contains(strings.ToLower(g.Name), strings.ToLower(filter)) {
			p.folders = append(p.folders, g)
		}
	}
}
func (m *model) pickFolder(key tea.KeyMsg) tea.Cmd {
	p := m.picker
	switch key.Type {
	case tea.KeyEsc, tea.KeyCtrlG, tea.KeyCtrlC:
		m.picker = nil
	case tea.KeyUp, tea.KeyCtrlP:
		p.index = max(0, p.index-1)
	case tea.KeyDown, tea.KeyCtrlN:
		if p.index+1 < len(p.folders) {
			p.index++
		}
	case tea.KeyCtrlU:
		m.filterFolders("")
	case tea.KeyBackspace, tea.KeyCtrlH:
		_, n := utf8.DecodeLastRuneInString(p.filter)
		m.filterFolders(p.filter[:len(p.filter)-n])
	case tea.KeySpace:
		m.filterFolders(p.filter + " ")
	case tea.KeyRunes:
		m.filterFolders(p.filter + clean(string(key.Runes)))
	case tea.KeyEnter, tea.KeyCtrlJ:
		if len(p.folders) == 0 {
			return nil
		}
		g := p.folders[p.index]
		m.picker = nil
		if p.mode == switchAccount {
			return m.useAccount(g.Name, p)
		}
		if p.mode == moveTo {
			return m.moveMessage(g.mailbox(), "")
		}
		if err := m.backend.saveArchive(g.mailbox()); err != nil {
			m.status = "Cannot save archive folder: " + err.Error()
			return nil
		}
		m.archiveID = g.mailbox()
		if p.mode == archiveTo {
			return m.archive()
		}
		m.status = "Archive folder · " + g.Name
	}
	return nil
}
func (m *model) archive() tea.Cmd {
	for _, g := range m.groups {
		if g.mailbox() != m.archiveID {
			continue
		}
		if g == m.active && !m.allMail() {
			m.status = "Already in " + g.Name
			return nil
		}
		return m.moveMessage(g.mailbox(), "Archive")
	}
	m.openPicker(archiveTo)
	return nil
}

// spam moves the marked messages, or else the selected one, to the folder
// with the junk role.
func (m *model) spam() tea.Cmd {
	for _, g := range m.groups {
		if g.Role != "junk" {
			continue
		}
		if g == m.active {
			m.status = "Already in " + g.Name
			return nil
		}
		return m.moveMessage(g.mailbox(), "Spam")
	}
	m.status = "No spam folder · this account has no folder with the junk role"
	return nil
}
