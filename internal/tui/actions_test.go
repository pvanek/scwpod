package tui

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/pvanek/scwpod/internal/core"
)

func typeKey(m Model, k string) (Model, tea.Cmd) {
	r := []rune(k)[0]
	tm, cmd := m.Update(tea.KeyPressMsg{Code: r, Text: k})
	return tm.(Model), cmd
}

// run executes a command and feeds its message back, as Bubble Tea would.
func run(m Model, cmd tea.Cmd) (Model, tea.Cmd) {
	if cmd == nil {
		return m, nil
	}
	tm, next := m.Update(cmd())
	return tm.(Model), next
}

func TestRestartInstanceAsksThenReboots(t *testing.T) {
	var restarted []string
	m := press(loaded(t), "2") // Instances: bastion (running), batch (stopped)
	m.svc = fakeFetcher{restarted: &restarted}
	m = sendKey(m, tea.KeyEnter)

	out := ansi.Strip(m.render())
	if !strings.Contains(out, "R reboot") {
		t.Fatalf("no reboot button:\n%s", out)
	}

	m, cmd := typeKey(m, "R")
	if cmd != nil || !strings.Contains(ansi.Strip(m.render()), "Reboot instance bastion? y/n") {
		t.Fatalf("no confirmation:\n%s", ansi.Strip(m.render()))
	}
	m, cmd = typeKey(m, "y")
	if cmd == nil || !m.detail.action.running {
		t.Fatal("y did not start the reboot")
	}
	m, reload := run(m, cmd)
	if len(restarted) != 1 || restarted[0] != "i1" {
		t.Errorf("restarted %v, want [i1]", restarted)
	}
	if reload == nil || !m.instances.loading {
		t.Error("instances not reloaded after the reboot")
	}
	if out := ansi.Strip(m.render()); !strings.Contains(out, "reboot of instance bastion requested") {
		t.Errorf("no outcome shown:\n%s", out)
	}
}

func TestRestartCancel(t *testing.T) {
	var restarted []string
	m := press(loaded(t), "4") // Databases: pg-main (ready)
	m.svc = fakeFetcher{restarted: &restarted}
	m = sendKey(m, tea.KeyEnter)
	m, _ = typeKey(m, "R")
	m, cmd := typeKey(m, "n")
	if cmd != nil || len(restarted) != 0 || m.detail.action.confirm {
		t.Errorf("n did not cancel (restarted %v)", restarted)
	}
	if m.detail == nil {
		t.Error("cancelling closed the detail")
	}
}

func TestRestartDisabledForState(t *testing.T) {
	m := press(loaded(t), "2")
	m = sendKey(sendKey(m, tea.KeyDown), tea.KeyEnter) // batch, stopped
	m, _ = typeKey(m, "R")
	if m.detail.action.confirm {
		t.Error("R asked to reboot a stopped instance")
	}
	if out := ansi.Strip(m.render()); !strings.Contains(out, "only a running instance can be rebooted") {
		t.Errorf("no reason shown:\n%s", out)
	}
}

func TestRestartDisabledWithoutPermission(t *testing.T) {
	m := press(loaded(t), "3") // Containers: api (p1), worker (p2)
	perms := core.Permissions{Known: true, Grants: []core.Grant{
		{Sets: []string{"ContainersFullAccess"}, ProjectIDs: []string{"p2"}},
		{Sets: []string{"ContainersReadOnly"}},
	}}
	tm, _ := m.Update(fetched[core.Permissions]{data: perms})
	m = sendKey(tm.(Model), tea.KeyEnter) // api in p1
	m, _ = typeKey(m, "R")
	if m.detail.action.confirm {
		t.Error("R asked without permission")
	}
	if out := ansi.Strip(m.render()); !strings.Contains(out, "no permission: needs ContainersFullAccess") {
		t.Errorf("no permission reason:\n%s", out)
	}

	m = sendKey(sendKey(sendKey(m, tea.KeyEscape), tea.KeyDown), tea.KeyEnter) // worker in p2
	m, _ = typeKey(m, "R")
	if !m.detail.action.confirm {
		t.Errorf("R did not ask with permission in the project:\n%s", ansi.Strip(m.render()))
	}
}

func TestNoRestartForOtherItems(t *testing.T) {
	m := press(loaded(t), "1") // Projects
	m = sendKey(m, tea.KeyEnter)
	if out := ansi.Strip(m.render()); strings.Contains(out, "R restart") {
		t.Errorf("project detail has a restart button:\n%s", out)
	}
}

// restartedContainer opens the detail of the first container and restarts it.
func restartedContainer(t *testing.T, clock *time.Time) Model {
	t.Helper()
	m := press(loaded(t), "3") // Containers: api, worker
	m.now = func() time.Time { return *clock }
	m.svc = fakeFetcher{}
	m = sendKey(m, tea.KeyEnter)
	m, _ = typeKey(m, "R")
	m, cmd := typeKey(m, "y")
	m, _ = run(m, cmd)
	if !m.detail.action.restarting {
		t.Fatal("restart not followed")
	}
	return m
}

func containersWith(m Model, apiStatus string) Model {
	tm, _ := m.Update(fetched[[]core.Container]{data: []core.Container{
		{ID: "c1", Name: "api", ProjectID: "p1", Region: "fr-par", Status: apiStatus},
		{ID: "c2", Name: "worker", ProjectID: "p2", Region: "fr-par", Status: "error"},
	}})
	return tm.(Model)
}

func TestRestartNoteGoesWhenBack(t *testing.T) {
	clock := time.Date(2026, 10, 11, 12, 0, 0, 0, time.UTC)
	m := restartedContainer(t, &clock)
	const note = "restart of container api requested"

	// Polled on the auto-refresh tick once the poll interval passed.
	clock = clock.Add(restartPollEvery)
	tm, cmd := m.Update(autoTickMsg{})
	m = tm.(Model)
	if cmd == nil || !m.containers.loading {
		t.Error("restarting container not polled")
	}

	m = containersWith(m, "ready") // not restarted yet
	if !strings.Contains(ansi.Strip(m.render()), note) {
		t.Fatalf("note gone too early:\n%s", ansi.Strip(m.render()))
	}
	m = containersWith(m, "updating")
	if !strings.Contains(ansi.Strip(m.render()), note) {
		t.Fatalf("note gone while updating:\n%s", ansi.Strip(m.render()))
	}
	m, _ = typeKey(m, "R")
	if m.detail.action.confirm {
		t.Error("R asked again during the restart")
	}
	m = containersWith(m, "ready")
	if out := ansi.Strip(m.render()); strings.Contains(out, note) || m.detail.action.restarting {
		t.Errorf("note still shown after the container is back:\n%s", out)
	}
	if !strings.Contains(ansi.Strip(m.render()), "R restart") {
		t.Error("restart button gone")
	}
}

func TestRestartNoteGoesAfterGrace(t *testing.T) {
	clock := time.Date(2026, 10, 11, 12, 0, 0, 0, time.UTC)
	m := restartedContainer(t, &clock)
	clock = clock.Add(restartGrace - time.Second)
	m = containersWith(m, "ready")
	if !m.detail.action.restarting {
		t.Fatal("note gone before the grace period")
	}
	clock = clock.Add(time.Second)
	m = containersWith(m, "ready")
	if m.detail.action.restarting || strings.Contains(ansi.Strip(m.render()), "requested") {
		t.Error("note still shown after the grace period")
	}
}

func TestRestartPollingGivesUp(t *testing.T) {
	clock := time.Date(2026, 10, 11, 12, 0, 0, 0, time.UTC)
	m := restartedContainer(t, &clock)
	m = containersWith(m, "updating")
	clock = clock.Add(restartTimeout)
	tm, _ := m.Update(autoTickMsg{})
	if tm.(Model).detail.action.restarting {
		t.Error("still polling after the timeout")
	}
}
