package main

/*
#cgo pkg-config: glib-2.0
#include <glib.h>
extern gboolean applyTitle(gpointer data);
*/
import "C"

import (
	"sync/atomic"
	"unsafe"

	"github.com/getlantern/systray"
)

var pendingTitle atomic.Value // string

// setTitle updates the tray label from the GTK main thread. systray.SetTitle
// calls libayatana-appindicator on the calling thread, which isn't thread-safe:
// a race there permanently stops label updates from reaching the desktop shell.
func setTitle(s string) {
	pendingTitle.Store(s)
	C.g_idle_add(C.GSourceFunc(C.applyTitle), nil)
}

//export applyTitle
func applyTitle(unsafe.Pointer) C.gboolean {
	systray.SetTitle(pendingTitle.Load().(string))
	return 0 // run once
}
