// Package desktop is the native window of reqfire on Wails v3: the system webview showing the console that this
// same process serves on a loopback port. It is the only package that imports Wails, and it is compiled in with
// the `desktop` build tag; without the tag, or on a platform without a window, Run and Available say so.
package desktop

import (
	"errors"
	"time"
)

// Why a window cannot be opened here. With no command the program prints its help for these two; any other
// reason (missing libraries) is an error to report.
var (
	ErrNoWindow  = errors.New("this build has no desktop window")
	ErrNoDisplay = errors.New("no display session was found (DISPLAY and WAYLAND_DISPLAY are not set)")
)

// selfTestTimeout bounds --self-test: the console must be loaded by then (its page asked who is signed in).
const selfTestTimeout = 60 * time.Second

// Options describe the window.
type Options struct {
	// ID tells one installation's window from another's: a second start with the same ID focuses the first.
	ID string
	// SelfTest opens the window, waits until the console is loaded and signed in, closes it and reports.
	SelfTest bool
	// Start is called once this start is known to be the only one for ID: it starts the console.
	Start func() (*Console, error)
}

// Console is the running console the window shows.
type Console struct {
	// Origin is the console's address (http://127.0.0.1:<port>); Path is the first page, which signs the window in.
	Origin, Path string
	// Ready is closed when the page has loaded and made its first signed-in call.
	Ready <-chan struct{}
	// Busy tells whether a run is queued or running: closing the window then asks first.
	Busy func() bool
	// Lang is the language of the window's owner now ("en" or "pt-BR"), for the one question the window asks itself.
	Lang func() string
	// Stop ends the console and returns once its runs are stored. cancelQueued also cancels the runs that were
	// waiting, so that none starts by itself at the next start.
	Stop func(cancelQueued bool)
}

// The question asked before closing is the only text the window writes itself: the console's catalogue lives in
// the page, out of reach here.
var ptBR = map[string]string{
	"A test is running or waiting to run. Close Reqfire and cancel it? What was measured so far is kept.": "Há um teste em execução ou na fila. Fechar o Reqfire e cancelá-lo? O que já foi medido é mantido.",
	"Close and cancel": "Fechar e cancelar",
	"Keep running":     "Continuar executando",
}

func tr(lang, s string) string {
	if v, ok := ptBR[s]; ok && lang == "pt-BR" {
		return v
	}
	return s
}
