//go:build desktop && windows

package desktop

import (
	"errors"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// webView2 is where the installer of the Evergreen WebView2 Runtime records its version ("pv").
const webView2 = `Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}`

// Available tells why no window can be opened here, or nil: the window is the system's WebView2, which
// Windows 11 has and an old Windows 10 may not.
func Available() error {
	for _, k := range []struct {
		root registry.Key
		path string
	}{
		{registry.LOCAL_MACHINE, `SOFTWARE\WOW6432Node\` + webView2},
		{registry.LOCAL_MACHINE, `SOFTWARE\` + webView2},
		{registry.CURRENT_USER, `Software\` + webView2},
	} {
		key, err := registry.OpenKey(k.root, k.path, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		v, _, err := key.GetStringValue("pv")
		_ = key.Close()
		if err == nil && v != "" && v != "0.0.0.0" {
			return nil
		}
	}
	return errors.New("the desktop window needs the Microsoft Edge WebView2 Runtime, which was not found.\n" +
		"Install it from https://developer.microsoft.com/microsoft-edge/webview2/ and start Reqfire again.\n" +
		"The web console needs none: reqfire serve")
}

// canSingleInstance tells whether a second start can find the first.
func canSingleInstance() bool { return true }

var kernel32 = windows.NewLazySystemDLL("kernel32.dll")

// detachConsole frees the console when this process is the only one attached to it, which is how a start from
// Explorer looks (the program is a console program, so that terminals and CI keep its output and exit code):
// the console window Windows opened for it closes, and the window is all that stays. It reports whether it did.
func detachConsole() bool {
	var pids [2]uint32
	n, _, _ := kernel32.NewProc("GetConsoleProcessList").Call(uintptr(unsafe.Pointer(&pids[0])), uintptr(len(pids)))
	if n != 1 {
		return false // a terminal is attached too (or there is no console at all)
	}
	ok, _, _ := kernel32.NewProc("FreeConsole").Call()
	return ok != 0
}

// alert shows an error in a message box: after detachConsole there is no console left to print it on.
func alert(msg string) {
	text, err := windows.UTF16PtrFromString(msg)
	if err != nil {
		return
	}
	title, _ := windows.UTF16PtrFromString("Reqfire")
	_, _ = windows.MessageBox(0, text, title, windows.MB_OK|windows.MB_ICONERROR)
}

// setWindowIcon is for Linux: on Windows the window takes the icon of the executable.
func setWindowIcon(uintptr) {}
