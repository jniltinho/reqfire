//go:build desktop && linux

package desktop

import (
	"errors"
	"log/slog"
	"os"
	"strings"
	"sync"

	"github.com/ebitengine/purego"
	"github.com/godbus/dbus/v5"
)

// Available tells why no window can be opened here, or nil. The libraries are checked here because Wails
// crashes, instead of saying which are missing, when they are not there.
func Available() error {
	if os.Getenv("DISPLAY") == "" && os.Getenv("WAYLAND_DISPLAY") == "" {
		return ErrNoDisplay
	}
	var missing []string
	for _, lib := range []string{"libgtk-4.so.1", "libwebkitgtk-6.0.so.4"} {
		if h, err := purego.Dlopen(lib, purego.RTLD_LAZY|purego.RTLD_GLOBAL); err != nil || h == 0 {
			missing = append(missing, lib)
		}
	}
	if len(missing) == 0 {
		return nil
	}
	return errors.New("the desktop window needs GTK 4 and WebKitGTK 6.0, and these were not found: " + strings.Join(missing, ", ") + "\n" +
		"  Debian, Ubuntu:  sudo apt install libgtk-4-1 libwebkitgtk-6.0-4\n" +
		"  Fedora:          sudo dnf install gtk4 webkitgtk6.0\n" +
		"The web console needs neither: reqfire serve")
}

// canSingleInstance tells whether a second start can find the first: on Linux that goes through the session bus.
// Without one that answers (a bare X server, a stale address) the window still opens, and a second start is not
// noticed. It is tried here because Wails exits without a word when the bus cannot be reached.
func canSingleInstance() bool {
	conn, err := dbus.SessionBusPrivate()
	if err != nil {
		slog.Warn("no session bus: a second start of the window will not be noticed", "error", err)
		return false
	}
	_ = conn.Close()
	return true
}

// detachConsole and alert are for Windows, where a start from the file manager brings a console window with it.
func detachConsole() bool { return false }

func alert(string) {}

var iconOnce sync.Once

// setWindowIcon hands the project icon to GDK, on the GTK thread and once the window is realised: _NET_WM_ICON on
// X11, xdg-toplevel-icon on Wayland (GTK 4.18 and a compositor that has it, as KDE Plasma 6.3). Elsewhere the icon
// comes from an installed reqfire.desktop. The texture is kept: on Wayland it owns the buffer the compositor reads.
func setWindowIcon(window uintptr) {
	iconOnce.Do(func() {
		gtk, err := purego.Dlopen("libgtk-4.so.1", purego.RTLD_LAZY|purego.RTLD_GLOBAL)
		if err != nil || window == 0 {
			return
		}
		var (
			surfaceOf  func(window uintptr) uintptr
			bytesNew   func(data *byte, size uintptr) uintptr
			textureNew func(bytes, gerror uintptr) uintptr
			listAppend func(list, data uintptr) uintptr
			setIcons   func(toplevel, textures uintptr)
		)
		purego.RegisterLibFunc(&surfaceOf, gtk, "gtk_native_get_surface")
		purego.RegisterLibFunc(&bytesNew, gtk, "g_bytes_new") // GLib: found through GTK, which depends on it
		purego.RegisterLibFunc(&textureNew, gtk, "gdk_texture_new_from_bytes")
		purego.RegisterLibFunc(&listAppend, gtk, "g_list_append")
		purego.RegisterLibFunc(&setIcons, gtk, "gdk_toplevel_set_icon_list")
		surface, texture := surfaceOf(window), textureNew(bytesNew(&icon[0], uintptr(len(icon))), 0)
		if surface != 0 && texture != 0 {
			setIcons(surface, listAppend(0, texture))
		}
	})
}
