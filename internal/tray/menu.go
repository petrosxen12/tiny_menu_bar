package tray

import (
	"fmt"
	"log"
	"strings"
	"sync"

	"github.com/godbus/dbus/v5"
)

const (
	menuPath      = dbus.ObjectPath("/MenuBar")
	menuInterface = "com.canonical.dbusmenu"
)

// Kind is what a menu item looks like.
type Kind int

const (
	Action Kind = iota
	Separator
	Check // has a check mark
	Radio // one choice out of several
)

// Item is a menu item. Its fields describe its initial state; once it is part
// of a tray, change it with its methods, which are safe for concurrent use.
type Item struct {
	Kind     Kind
	Label    string
	Checked  bool
	Hidden   bool
	Children []*Item // makes it a submenu
	OnClick  func()

	id   int32
	menu *menu
}

// SetLabel changes the item's text.
func (i *Item) SetLabel(label string) {
	i.change(func() bool { changed := i.Label != label; i.Label = label; return changed })
}

// SetChecked shows or removes the check mark.
func (i *Item) SetChecked(checked bool) {
	i.change(func() bool { changed := i.Checked != checked; i.Checked = checked; return changed })
}

// SetHidden hides or shows the item.
func (i *Item) SetHidden(hidden bool) {
	i.change(func() bool { changed := i.Hidden != hidden; i.Hidden = hidden; return changed })
}

// change applies a change and tells the desktop, unless nothing changed.
func (i *Item) change(apply func() bool) {
	if i.menu == nil { // not part of a tray
		apply()
		return
	}
	i.menu.mu.Lock()
	defer i.menu.mu.Unlock()
	if !apply() {
		return
	}
	updated := []itemProperties{{i.id, i.properties()}}
	err := i.menu.conn.Emit(menuPath, menuInterface+".ItemsPropertiesUpdated", updated, []removedProperties{})
	if err != nil {
		log.Printf("Error updating the menu: %v", err)
	}
}

func (i *Item) properties() map[string]dbus.Variant {
	p := map[string]dbus.Variant{"visible": dbus.MakeVariant(!i.Hidden)}
	if i.Kind == Separator {
		p["type"] = dbus.MakeVariant("separator")
		return p
	}
	p["enabled"] = dbus.MakeVariant(true)
	p["label"] = dbus.MakeVariant(strings.ReplaceAll(i.Label, "_", "__")) // one marks a shortcut key
	if len(i.Children) > 0 {
		p["children-display"] = dbus.MakeVariant("submenu")
	}
	if i.Kind == Check || i.Kind == Radio {
		p["toggle-type"] = dbus.MakeVariant(map[Kind]string{Check: "checkmark", Radio: "radio"}[i.Kind])
		state := int32(0)
		if i.Checked {
			state = 1
		}
		p["toggle-state"] = dbus.MakeVariant(state)
	}
	return p
}

// The types below have the shapes that the protocol prescribes.
type (
	itemProperties struct {
		ID         int32
		Properties map[string]dbus.Variant
	}
	removedProperties struct {
		ID    int32
		Names []string
	}
	layout struct {
		ID         int32
		Properties map[string]dbus.Variant
		Children   []dbus.Variant // of layout
	}
	event struct {
		ID        int32
		Name      string
		Data      dbus.Variant
		Timestamp uint32
	}
)

// menu serves a fixed tree of items over D-Bus. Only the items' state changes.
type menu struct {
	conn  *dbus.Conn
	mu    sync.Mutex
	items []*Item // by ID; the first one is the invisible root
}

func newMenu(conn *dbus.Conn, items []*Item) (*menu, error) {
	m := &menu{conn: conn}
	m.add(&Item{Children: items})
	err := conn.ExportMethodTable(map[string]any{
		"GetLayout":          m.getLayout,
		"GetGroupProperties": m.getGroupProperties,
		"GetProperty":        m.getProperty,
		"Event":              m.event,
		"EventGroup":         m.eventGroup,
		"AboutToShow":        func(int32) (bool, *dbus.Error) { return false, nil },
		"AboutToShowGroup":   func([]int32) ([]int32, []int32, *dbus.Error) { return []int32{}, []int32{}, nil },
	}, menuPath, menuInterface)
	if err != nil {
		return nil, err
	}
	return m, exportProperties(conn, menuPath, menuInterface, func() map[string]dbus.Variant {
		return map[string]dbus.Variant{
			"Version":       dbus.MakeVariant(uint32(3)),
			"TextDirection": dbus.MakeVariant("ltr"),
			"Status":        dbus.MakeVariant("normal"),
			"IconThemePath": dbus.MakeVariant([]string{}),
		}
	})
}

func (m *menu) add(i *Item) {
	i.id, i.menu = int32(len(m.items)), m
	m.items = append(m.items, i)
	for _, child := range i.Children {
		m.add(child)
	}
}

func (m *menu) item(id int32) (*Item, *dbus.Error) {
	if id < 0 || int(id) >= len(m.items) {
		return nil, dbus.MakeFailedError(fmt.Errorf("no menu item %d", id))
	}
	return m.items[id], nil
}

// getLayout ignores which properties are wanted and returns them all, as the
// protocol allows.
func (m *menu) getLayout(parent, depth int32, _ []string) (uint32, layout, *dbus.Error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	i, err := m.item(parent)
	if err != nil {
		return 0, layout{}, err
	}
	return 1, i.layout(depth), nil
}

// layout describes the item and depth levels below it, or all if it is negative.
func (i *Item) layout(depth int32) layout {
	l := layout{i.id, i.properties(), []dbus.Variant{}}
	if depth != 0 {
		for _, child := range i.Children {
			l.Children = append(l.Children, dbus.MakeVariant(child.layout(depth-1)))
		}
	}
	return l
}

// getGroupProperties returns all items if no IDs are given.
func (m *menu) getGroupProperties(ids []int32, _ []string) ([]itemProperties, *dbus.Error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	group := []itemProperties{}
	if len(ids) == 0 {
		for _, i := range m.items {
			group = append(group, itemProperties{i.id, i.properties()})
		}
		return group, nil
	}
	for _, id := range ids {
		if i, err := m.item(id); err == nil {
			group = append(group, itemProperties{id, i.properties()})
		}
	}
	return group, nil
}

func (m *menu) getProperty(id int32, name string) (dbus.Variant, *dbus.Error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	i, err := m.item(id)
	if err != nil {
		return dbus.Variant{}, err
	}
	value, ok := i.properties()[name]
	if !ok {
		return dbus.Variant{}, dbus.MakeFailedError(fmt.Errorf("menu item %d has no property %q", id, name))
	}
	return value, nil
}

func (m *menu) event(id int32, name string, _ dbus.Variant, _ uint32) *dbus.Error {
	i, err := m.item(id)
	if err != nil {
		return err
	}
	if name == "clicked" && i.OnClick != nil {
		i.OnClick()
	}
	return nil
}

func (m *menu) eventGroup(events []event) ([]int32, *dbus.Error) {
	unknown := []int32{}
	for _, e := range events {
		if err := m.event(e.ID, e.Name, e.Data, e.Timestamp); err != nil {
			unknown = append(unknown, e.ID)
		}
	}
	return unknown, nil
}
