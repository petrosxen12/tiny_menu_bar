// Package tray shows a text label with a menu in the desktop's top bar.
//
// It speaks the StatusNotifierItem and com.canonical.dbusmenu protocols over
// D-Bus, which GNOME supports through the AppIndicator extension.
package tray

import (
	"context"
	"errors"
	"fmt"
	"log"
	"sync"

	"github.com/godbus/dbus/v5"
)

const (
	itemPath         = dbus.ObjectPath("/StatusNotifierItem")
	itemInterface    = "org.kde.StatusNotifierItem"
	watcherName      = "org.kde.StatusNotifierWatcher"
	watcherPath      = dbus.ObjectPath("/StatusNotifierWatcher")
	propertiesName   = "org.freedesktop.DBus.Properties"
	nameOwnerChanged = "org.freedesktop.DBus.NameOwnerChanged"
)

// Tray is a label in the top bar. Its methods are safe for concurrent use.
type Tray struct {
	conn *dbus.Conn
	menu *menu

	mu         sync.Mutex
	properties map[string]dbus.Variant
	token      string
}

// New prepares a label with a menu. It becomes visible once Run is called.
func New(conn *dbus.Conn, id, title string, items []*Item) (*Tray, error) {
	menu, err := newMenu(conn, items)
	if err != nil {
		return nil, err
	}
	t := &Tray{
		conn: conn,
		menu: menu,
		properties: map[string]dbus.Variant{
			"Id":         dbus.MakeVariant(id),
			"Title":      dbus.MakeVariant(title),
			"Category":   dbus.MakeVariant("SystemServices"),
			"Status":     dbus.MakeVariant("Active"),
			"Menu":       dbus.MakeVariant(menuPath),
			"ItemIsMenu": dbus.MakeVariant(true),
			"IconName":   dbus.MakeVariant(""),
			// Without any icon, GNOME shows a "loading" placeholder.
			"IconPixmap":         dbus.MakeVariant([]pixmap{{1, 1, make([]byte, 4)}}),
			"XAyatanaLabel":      dbus.MakeVariant(""),
			"XAyatanaLabelGuide": dbus.MakeVariant(""),
		},
	}
	methods := map[string]any{"ProvideXdgActivationToken": t.provideActivationToken}
	if err := conn.ExportMethodTable(methods, itemPath, itemInterface); err != nil {
		return nil, err
	}
	return t, exportProperties(conn, itemPath, itemInterface, t.allProperties)
}

// pixmap is an image in ARGB32 format.
type pixmap struct {
	Width, Height int32
	Data          []byte
}

func (t *Tray) allProperties() map[string]dbus.Variant {
	t.mu.Lock()
	defer t.mu.Unlock()
	all := make(map[string]dbus.Variant, len(t.properties))
	for name, value := range t.properties {
		all[name] = value
	}
	return all
}

// SetLabel changes the text in the top bar.
func (t *Tray) SetLabel(label string) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.properties["XAyatanaLabel"] = dbus.MakeVariant(label)
	return t.conn.Emit(itemPath, itemInterface+".XAyatanaNewLabel", label, "")
}

func (t *Tray) provideActivationToken(token string) *dbus.Error {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.token = token
	return nil
}

// ActivationToken returns the token of the latest click, or "". A program
// started with it in XDG_ACTIVATION_TOKEN may take the focus.
func (t *Tray) ActivationToken() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	token := t.token
	t.token = ""
	return token
}

// Run keeps the label in the top bar until ctx is done. It returns an error if
// the connection to the desktop is lost.
func (t *Tray) Run(ctx context.Context) error {
	owners := make(chan *dbus.Signal, 8)
	t.conn.Signal(owners)
	defer t.conn.RemoveSignal(owners)
	err := t.conn.AddMatchSignal(
		dbus.WithMatchInterface("org.freedesktop.DBus"),
		dbus.WithMatchMember("NameOwnerChanged"),
		dbus.WithMatchArg(0, watcherName),
	)
	if err != nil {
		return err
	}

	if err := t.register(ctx); err != nil {
		log.Printf("Waiting for the desktop to support tray icons: %v", err)
	}
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-t.conn.Context().Done():
			return errors.New("lost the connection to the desktop session")
		case signal, ok := <-owners:
			if !ok {
				return errors.New("lost the connection to the desktop session")
			}
			// The desktop shell starts after us at login, and forgets us when it restarts.
			if !isNewWatcher(signal) {
				continue
			}
			if err := t.register(ctx); err != nil {
				log.Printf("Error adding the tray icon: %v", err)
			}
		}
	}
}

func isNewWatcher(signal *dbus.Signal) bool {
	if signal.Name != nameOwnerChanged || len(signal.Body) != 3 {
		return false
	}
	newOwner, ok := signal.Body[2].(string)
	return ok && signal.Body[0] == watcherName && newOwner != ""
}

func (t *Tray) register(ctx context.Context) error {
	return t.conn.Object(watcherName, watcherPath).
		CallWithContext(ctx, watcherName+".RegisterStatusNotifierItem", 0, string(itemPath)).Err
}

// exportProperties makes read-only properties available over D-Bus.
func exportProperties(conn *dbus.Conn, path dbus.ObjectPath, iface string, all func() map[string]dbus.Variant) error {
	return conn.ExportMethodTable(map[string]any{
		"GetAll": func(requested string) (map[string]dbus.Variant, *dbus.Error) {
			if requested != iface {
				return map[string]dbus.Variant{}, nil
			}
			return all(), nil
		},
		"Get": func(requested, name string) (dbus.Variant, *dbus.Error) {
			value, ok := all()[name]
			if requested != iface || !ok {
				return dbus.Variant{}, dbus.MakeFailedError(fmt.Errorf("no property %s.%s", requested, name))
			}
			return value, nil
		},
	}, path, propertiesName)
}
