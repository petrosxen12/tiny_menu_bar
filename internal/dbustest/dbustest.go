// Package dbustest provides a private D-Bus with a pretend desktop on it, so
// that tests can use the tray without a graphical session.
package dbustest

import (
	"bufio"
	"os/exec"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"
)

const (
	watcher  = "org.kde.StatusNotifierWatcher"
	menuPath = "/MenuBar"
	menu     = "com.canonical.dbusmenu"
)

// Bus is a private message bus.
type Bus struct{ address string }

// Start runs a bus until the test ends.
func Start(t *testing.T) *Bus {
	t.Helper()
	cmd := exec.Command("dbus-daemon", "--session", "--nofork", "--print-address")
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatalf("dbus-daemon is needed for this test: %v", err)
	}
	t.Cleanup(func() { cmd.Process.Kill(); cmd.Wait() })
	address, err := bufio.NewReader(stdout).ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	return &Bus{strings.TrimSpace(address)}
}

// Connect opens a new connection, closed when the test ends.
func (b *Bus) Connect(t *testing.T) *dbus.Conn {
	t.Helper()
	conn, err := dbus.Connect(b.address)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	return conn
}

// Desktop accepts a tray icon and can look at it and click it.
type Desktop struct {
	t    *testing.T
	conn *dbus.Conn

	mu   sync.Mutex
	item dbus.BusObject // the label
	menu dbus.BusObject
}

// StartDesktop makes the bus accept tray icons.
func (b *Bus) StartDesktop(t *testing.T) *Desktop {
	t.Helper()
	d := &Desktop{t: t, conn: b.Connect(t)}
	register := func(path string, sender dbus.Sender) *dbus.Error {
		d.mu.Lock()
		defer d.mu.Unlock()
		d.item = d.conn.Object(string(sender), dbus.ObjectPath(path))
		d.menu = d.conn.Object(string(sender), menuPath)
		return nil
	}
	if err := d.conn.ExportMethodTable(map[string]any{"RegisterStatusNotifierItem": register}, "/StatusNotifierWatcher", watcher); err != nil {
		t.Fatal(err)
	}
	if reply, err := d.conn.RequestName(watcher, dbus.NameFlagDoNotQueue); err != nil || reply != dbus.RequestNameReplyPrimaryOwner {
		t.Fatalf("RequestName = %v, %v", reply, err)
	}
	return d
}

// Stop makes the desktop go away, as when GNOME Shell crashes.
func (d *Desktop) Stop() { d.conn.Close() }

// HasIcon reports whether an application has added a tray icon.
func (d *Desktop) HasIcon() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.item != nil
}

// Label returns the text in the top bar.
func (d *Desktop) Label() string {
	d.t.Helper()
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.item == nil {
		return ""
	}
	value, err := d.item.GetProperty("org.kde.StatusNotifierItem.XAyatanaLabel")
	if err != nil {
		d.t.Fatal(err)
	}
	return value.Value().(string)
}

// MenuItem is a menu item as the desktop sees it.
type MenuItem struct {
	ID       int32
	Label    string
	Visible  bool
	Checked  bool
	Children []MenuItem
}

type layout struct {
	ID         int32
	Properties map[string]dbus.Variant
	Children   []dbus.Variant
}

func (l layout) item(t *testing.T) MenuItem {
	i := MenuItem{ID: l.ID}
	i.Label, _ = l.Properties["label"].Value().(string)
	i.Visible, _ = l.Properties["visible"].Value().(bool)
	state, _ := l.Properties["toggle-state"].Value().(int32)
	i.Checked = state == 1
	for _, child := range l.Children {
		var c layout
		if err := dbus.Store([]any{child.Value()}, &c); err != nil {
			t.Fatal(err)
		}
		i.Children = append(i.Children, c.item(t))
	}
	return i
}

// Menu returns the invisible item that holds the whole menu.
func (d *Desktop) Menu() MenuItem {
	d.t.Helper()
	var revision uint32
	var root layout
	if err := d.menu.Call(menu+".GetLayout", 0, int32(0), int32(-1), []string{}).Store(&revision, &root); err != nil {
		d.t.Fatal(err)
	}
	return root.item(d.t)
}

// Find returns the item reached through the given labels.
func (d *Desktop) Find(labels ...string) MenuItem {
	d.t.Helper()
	at := d.Menu()
next:
	for _, label := range labels {
		for _, child := range at.Children {
			if child.Label == label {
				at = child
				continue next
			}
		}
		d.t.Fatalf("no menu item %q in %q", label, labels)
	}
	return at
}

// Click clicks the item reached through the given labels.
func (d *Desktop) Click(labels ...string) {
	d.t.Helper()
	id := d.Find(labels...).ID
	if err := d.menu.Call(menu+".Event", 0, id, "clicked", dbus.MakeVariant(int32(0)), uint32(0)).Err; err != nil {
		d.t.Fatal(err)
	}
}

// Eventually waits until a condition holds.
func Eventually(t *testing.T, what string, condition func() bool) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(2 * time.Millisecond) {
		if condition() {
			return
		}
	}
	t.Fatalf("timed out waiting for %s", what)
}
