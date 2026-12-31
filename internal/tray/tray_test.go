package tray

import (
	"context"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/godbus/dbus/v5"

	"github.com/petrosxen12/tiny_menu_bar/internal/dbustest"
)

func start(t *testing.T, bus *dbustest.Bus, items []*Item) (*Tray, *dbus.Conn, <-chan error) {
	t.Helper()
	conn := bus.Connect(t)
	tray, err := New(conn, "test", "Test", items)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	done := make(chan error, 1)
	go func() { done <- tray.Run(ctx) }()
	return tray, conn, done
}

// At login the app may start before the desktop, which may also restart later.
func TestAppearsWheneverTheDesktopStarts(t *testing.T) {
	bus := dbustest.Start(t)
	tray, _, _ := start(t, bus, nil)
	if err := tray.SetLabel("hello"); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		desktop := bus.StartDesktop(t)
		dbustest.Eventually(t, "the icon", desktop.HasIcon)
		if got := desktop.Label(); got != "hello" {
			t.Errorf("label = %q", got)
		}
		desktop.Stop()
	}
}

func TestRunFailsWhenTheSessionEnds(t *testing.T) {
	bus := dbustest.Start(t)
	_, conn, done := start(t, bus, nil)
	conn.Close()
	if err := <-done; err == nil {
		t.Error("want an error, so that systemd restarts the app")
	}
}

func TestMenu(t *testing.T) {
	bus := dbustest.Start(t)
	desktop := bus.StartDesktop(t)
	var clicks atomic.Int64
	child := &Item{Kind: Radio, Label: "child", OnClick: func() { clicks.Add(1) }}
	hidden := &Item{Label: "hidden", Hidden: true}
	start(t, bus, []*Item{hidden, {Kind: Separator}, {Label: "parent", Children: []*Item{child}}})
	dbustest.Eventually(t, "the icon", desktop.HasIcon)

	if got := desktop.Find("parent", "child"); got.Checked || !got.Visible {
		t.Errorf("child = %+v", got)
	}
	if desktop.Find("hidden").Visible {
		t.Error("the hidden item is visible")
	}
	desktop.Click("parent", "child")
	desktop.Click("parent") // has no action
	if clicks.Load() != 1 {
		t.Errorf("clicks = %d, want 1", clicks.Load())
	}

	child.SetChecked(true)
	hidden.SetLabel("a_b") // must not make it visible
	if !desktop.Find("parent", "child").Checked {
		t.Error("the check mark is missing")
	}
	if desktop.Find("a__b").Visible {
		t.Error("changing the text showed a hidden item")
	}
	hidden.SetHidden(false)
	if !desktop.Find("a__b").Visible {
		t.Error("the item is still hidden")
	}
}

// Every signal wakes the desktop shell, which costs power.
func TestSignalsOnlyRealChanges(t *testing.T) {
	bus := dbustest.Start(t)
	item := &Item{Label: "a"}
	_, conn, _ := start(t, bus, []*Item{item})

	listener := bus.Connect(t)
	signals := make(chan *dbus.Signal, 10)
	listener.Signal(signals)
	if err := listener.AddMatchSignal(dbus.WithMatchInterface(menuInterface)); err != nil {
		t.Fatal(err)
	}
	item.SetLabel("a")
	item.SetLabel("b")
	if err := conn.Emit(menuPath, menuInterface+".Last"); err != nil {
		t.Fatal(err)
	}
	var names []string
	for signal := range signals {
		if signal.Name == menuInterface+".Last" {
			break
		}
		if strings.HasPrefix(signal.Name, menuInterface) {
			names = append(names, signal.Name)
		}
	}
	if len(names) != 1 || names[0] != menuInterface+".ItemsPropertiesUpdated" {
		t.Errorf("signals = %q, want a single update", names)
	}
}

func TestActivationTokenIsUsedOnce(t *testing.T) {
	tray := &Tray{}
	tray.provideActivationToken("abc")
	if got := tray.ActivationToken(); got != "abc" {
		t.Errorf("token = %q", got)
	}
	if got := tray.ActivationToken(); got != "" {
		t.Errorf("token = %q, want it used up", got)
	}
}
