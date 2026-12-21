package tui

import (
	"context"
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/pvanek/scwpod/internal/core"
)

// Containers, databases and Instances can be restarted from their detail:
// "R" asks for confirmation, "y" restarts. The restart button in the title
// line is greyed out, with the reason, when the API key lacks the
// permission or the resource is in a state that cannot be restarted.

var (
	buttonStyle    = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("230")).Background(lipgloss.Color("24")).Padding(0, 1)
	buttonOffStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("241")).Background(lipgloss.Color("236")).Padding(0, 1)
	confirmStyle   = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("214"))
	okStyle        = lipgloss.NewStyle().Foreground(lipgloss.Color("78"))
)

// restartAction is the restart of one detail item.
type restartAction struct {
	action  core.Action
	label   string // "restart" or "reboot"
	what    string // e.g. "container api"
	key     string // itemKey of the resource
	project string
	reason  string // why it cannot run now; "" when it can
	busy    bool   // the resource is in a transitional state
	run     func(ctx context.Context) error
	reload  func(m *Model) tea.Cmd // fetches the resource's list again
}

// After a restart is accepted the resource is polled until it is back.
const (
	restartPollEvery = 5 * time.Second
	// A restart too quick to show a transitional state between polls
	// counts as done once the resource has been settled this long.
	restartGrace = time.Minute
	// Polling gives up after this; the status field shows the state.
	restartTimeout = 10 * time.Minute
)

// actionState is the progress of an action on the open detail.
type actionState struct {
	confirm bool   // waiting for y/n
	running bool   // request sent, no answer yet
	note    string // outcome of the last action
	err     error

	// After the request was accepted, until the resource is back.
	restarting bool
	since      time.Time // when the request was accepted
	polled     time.Time // last reload
	sawBusy    bool      // a transitional state was seen since
}

// actionDone carries an action's outcome back into Update.
type actionDone struct {
	key    string
	what   string
	err    error
	reload func(m *Model) tea.Cmd
}

// restartFor returns the restart action of an item, if it has one.
func (m Model) restartFor(item any) (restartAction, bool) {
	var a restartAction
	switch v := item.(type) {
	case core.Container:
		a = restartAction{action: core.ActionRestartContainer, label: "restart", what: "container " + v.Name, project: v.ProjectID,
			run:    func(ctx context.Context) error { return m.svc.RestartContainer(ctx, v) },
			reload: func(m *Model) tea.Cmd { m.containers.loading = true; return fetch(m.svc.Containers) }}
		switch v.Status {
		case "deleting", "locked", "locking", "creating", "pending", "updating", "upgrading":
			a.reason = "container is " + v.Status
		}
		a.busy = v.Status != "ready" && v.Status != "error"
	case core.Database:
		a = restartAction{action: core.ActionRestartDatabase, label: "restart", what: "database " + v.Name, project: v.ProjectID,
			run:    func(ctx context.Context) error { return m.svc.RestartDatabase(ctx, v) },
			reload: func(m *Model) tea.Cmd { m.databases.loading = true; return fetch(m.svc.Databases) }}
		if v.Status != "ready" {
			a.reason = "database is " + v.Status
		}
		switch v.Status {
		case "provisioning", "configuring", "initializing", "autohealing", "restarting":
			a.busy = true
		}
	case core.Instance:
		a = restartAction{action: core.ActionRestartInstance, label: "reboot", what: "instance " + v.Name, project: v.ProjectID,
			run:    func(ctx context.Context) error { return m.svc.RestartInstance(ctx, v) },
			reload: func(m *Model) tea.Cmd { m.instances.loading = true; return fetch(m.svc.Instances) }}
		if v.Status != "running" {
			a.reason = "only a running instance can be rebooted"
		}
		a.busy = v.Status == "starting" || v.Status == "stopping" || strings.Contains(v.StateDetail, "reboot")
	default:
		return restartAction{}, false
	}
	a.key = itemKey(item)
	// Permissions come first: a state that will change is the lesser reason.
	switch {
	case m.perms.loading:
		a.reason = "checking permissions…"
	case !m.perms.data.Can(a.action, a.project):
		a.reason = "no permission: needs " + core.RequiredSet(a.action)
	}
	return a, true
}

// pressRestart handles "R" in a detail: ask for confirmation when the
// restart is possible.
func (m *Model) pressRestart() {
	a, ok := m.restartFor(m.detail.item)
	if !ok || m.detail.action.running || m.detail.action.restarting {
		return
	}
	if a.reason != "" { // the greyed-out button already says why
		return
	}
	m.detail.action = actionState{confirm: true}
}

// confirmKey answers the confirmation: "y" runs the action, any other key
// cancels it.
func (m *Model) confirmKey(k string) tea.Cmd {
	m.detail.action.confirm = false
	if k != "y" && k != "Y" {
		m.detail.action.note = "cancelled"
		return nil
	}
	a, ok := m.restartFor(m.detail.item)
	if !ok {
		return nil
	}
	if a.reason != "" { // changed since the question
		m.detail.action.err = fmt.Errorf("cannot %s: %s", a.label, a.reason)
		return nil
	}
	m.detail.action.running = true
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), fetchTimeout)
		defer cancel()
		return actionDone{key: a.key, what: a.label + " of " + a.what, err: a.run(ctx), reload: a.reload}
	}
}

// onActionDone records an action's outcome on its detail, if still open,
// and reloads the resource to show its new state.
func (m *Model) onActionDone(msg actionDone) tea.Cmd {
	if m.detail != nil && itemKey(m.detail.item) == msg.key {
		st := &m.detail.action
		st.running = false
		if msg.err != nil {
			st.err = msg.err
		} else {
			st.note = msg.what + " requested"
			now := m.now()
			st.restarting, st.since, st.polled = true, now, now
		}
	}
	if msg.err != nil || msg.reload == nil {
		return nil
	}
	return msg.reload(m)
}

// settleRestart follows a requested restart on the open detail after its
// data was refreshed: once the resource is back from a transitional state
// (or stayed settled past the grace period) the note goes away.
func (m *Model) settleRestart() {
	st := &m.detail.action
	if !st.restarting {
		return
	}
	a, ok := m.restartFor(m.detail.item)
	if !ok {
		return
	}
	elapsed := m.now().Sub(st.since)
	switch {
	case a.busy:
		st.sawBusy = true
	case st.sawBusy || elapsed >= restartGrace:
		*st = actionState{}
		return
	}
	if elapsed >= restartTimeout {
		*st = actionState{}
	}
}

// pollRestart reloads the open detail's resource while a restart is in
// progress; called on every auto-refresh tick.
func (m *Model) pollRestart() tea.Cmd {
	if m.detail == nil || !m.detail.action.restarting {
		return nil
	}
	st := &m.detail.action
	if m.now().Sub(st.since) >= restartTimeout {
		*st = actionState{}
		return nil
	}
	if m.now().Sub(st.polled) < restartPollEvery {
		return nil
	}
	a, ok := m.restartFor(m.detail.item)
	if !ok {
		return nil
	}
	st.polled = m.now()
	return a.reload(m)
}

// actionLine renders the restart button and the action's state for the
// title line of a detail; "" for items without actions.
func (m Model) actionLine() string {
	a, ok := m.restartFor(m.detail.item)
	if !ok {
		return ""
	}
	st := m.detail.action
	label := "R " + a.label
	switch {
	case st.confirm:
		return buttonStyle.Render(label) + " " + confirmStyle.Render(fmt.Sprintf("%s %s? y/n", capitalize(a.label), a.what))
	case st.running:
		return buttonOffStyle.Render(label) + " " + m.spinner.View() + dim.Render(" "+a.label+"ing…")
	case st.restarting:
		return buttonOffStyle.Render(label) + " " + m.spinner.View() + okStyle.Render(" "+st.note) + dim.Render(", waiting for it to be back")
	}
	out := buttonStyle.Render(label)
	if a.reason != "" {
		out = buttonOffStyle.Render(label) + " " + dim.Render(a.reason)
	}
	switch {
	case st.err != nil:
		out += " " + errStyle.Render("⚠ "+st.err.Error())
	case st.note != "":
		out += " " + okStyle.Render(st.note)
	}
	return out
}

func capitalize(s string) string {
	if s == "" {
		return s
	}
	return string(s[0]-'a'+'A') + s[1:]
}
