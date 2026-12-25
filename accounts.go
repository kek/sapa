package main

import (
	"cmp"

	tea "github.com/charmbracelet/bubbletea"
)

type account struct {
	Name    string
	Default bool
}

func (h himalaya) accounts() ([]account, error) {
	var result struct{ Accounts []account }
	err := himalaya{config: h.config}.get(&result, "account", "list")
	return result.Accounts, err
}

func (m *model) chooseAccount() tea.Cmd {
	// A draft must be sent from the account it was written in.
	if m.draft != nil {
		m.status = "Send or discard the draft before switching · m resumes draft"
		return nil
	}
	return request(m, "Listing accounts", m.backend.accounts, func(accounts []account) tea.Cmd {
		if len(accounts) < 2 {
			m.status = "No other account is configured"
			return nil
		}
		p := &folderPicker{mode: switchAccount, currentAccount: m.backend.account}
		for _, a := range accounts {
			p.accounts = append(p.accounts, &group{Name: a.Name})
			if a.Default {
				p.defaultAccount = a.Name
				p.currentAccount = cmp.Or(p.currentAccount, a.Name)
			}
		}
		m.picker = p
		m.filterFolders("")
		// Start on another account, so s and Enter toggle between two.
		for i, g := range p.folders {
			if g.Name != p.currentAccount {
				p.index = i
				break
			}
		}
		return nil
	})
}

// useAccount keeps the current account if the new one cannot be reached.
func (m *model) useAccount(name string, p *folderPicker) tea.Cmd {
	if name == p.currentAccount {
		m.status = "Already using " + name
		return nil
	}
	next := himalaya{account: name, config: m.backend.config, pool: newPool()}
	if name == p.defaultAccount {
		// Share the archive choice made when running without -a.
		next.account = ""
	}
	return request(m, "Switching to "+name, func() ([]*group, error) {
		groups, err := next.groups()
		if err != nil {
			next.close()
		}
		return groups, err
	}, func(groups []*group) tea.Cmd {
		m.backend.close()
		m.backend = next
		m.resuming = nil
		m.active = nil
		m.summary = summary{}
		m.entries = nil
		clear(m.folded)
		m.hide()
		m.groupPos = 0
		m.counts, m.cache = nil, nil
		// Message IDs can be the same in both accounts.
		m.bodies, m.bodyOrder = nil, nil
		cmd := m.showGroups(groups, nil)
		if m.status == "" {
			m.status = "Account · " + name
		}
		return cmd
	})
}
