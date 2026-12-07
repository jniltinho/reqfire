//go:build desktop && (linux || windows)

package desktop

import (
	_ "embed"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

//go:embed icon.png
var icon []byte

// bridge runs in the page after each load. The webview has no tab to open a link in, so a link to another site
// is handed to the system's browser through the console (POST /api/desktop/open), and a link that would open a
// console address in a new tab is saved as a file instead. A saved file shows nowhere in a webview (it goes to
// the downloads folder without a word), so the page is told and says it. Anything else is left to the page.
const bridge = `(function () {
  if (window.__reqfireDesktop) return;
  window.__reqfireDesktop = true;
  var click = HTMLAnchorElement.prototype.click;
  HTMLAnchorElement.prototype.click = function () {
    click.call(this);
    if (this.download) window.dispatchEvent(new CustomEvent('reqfire:saved', { detail: this.download }));
  };
  document.addEventListener('click', function (e) {
    var a = e.target && e.target.closest ? e.target.closest('a[href]') : null;
    if (!a || a.hasAttribute('download')) return;
    var u;
    try { u = new URL(a.href, location.href); } catch (_) { return; }
    if (u.protocol !== 'http:' && u.protocol !== 'https:') return;
    if (u.origin !== location.origin) {
      e.preventDefault();
      fetch('/api/desktop/open', { method: 'POST', credentials: 'same-origin',
        headers: { 'Content-Type': 'application/json', 'X-Requested-With': 'reqfire-desktop' },
        body: JSON.stringify({ url: u.href }) });
    } else if (a.target === '_blank') {
      e.preventDefault();
      fetch(u.href, { credentials: 'same-origin' }).then(function (r) {
        var json = (r.headers.get('Content-Type') || '').indexOf('json') >= 0;
        return r.blob().then(function (b) {
          var name = u.pathname.split('/').filter(Boolean).pop() || 'download';
          if (json && name.indexOf('.') < 0) name += '.json';
          var link = document.createElement('a');
          link.href = URL.createObjectURL(b);
          link.download = name;
          link.click();
        });
      });
    }
  }, true);
})();`

// Run opens the window and returns when it is closed and the console has stopped. A second start with the same
// ID focuses the first window and exits.
func Run(o Options) error {
	detached := detachConsole()
	err := run(o)
	if err != nil && detached {
		alert(err.Error())
	}
	return err
}

func run(o Options) error {
	if err := Available(); err != nil {
		return err
	}
	var (
		win     *application.WebviewWindow
		console *Console
		closing atomic.Bool // the close was confirmed, or nothing was running: let the window go
		asking  atomic.Bool
	)
	opts := application.Options{
		Name:        "Reqfire",
		Description: "Load tests and an API client for HTTP APIs",
		Icon:        icon,
		LogLevel:    slog.LevelWarn,
		// the console is served by this process over HTTP: Wails' own asset server has nothing to serve
		Assets: application.AssetOptions{Handler: http.NotFoundHandler(), DisableLogging: true},
		// the window's class is the program name on X11 and the application id on Wayland: reqfire.desktop is found
		// by its file name with the first, by its StartupWMClass with the second
		Linux: application.LinuxOptions{ProgramName: "reqfire", ApplicationID: "io.github.jniltinho.reqfire"},
	}
	if !o.SelfTest && canSingleInstance() {
		opts.SingleInstance = &application.SingleInstanceOptions{
			// the "d": no element of the name may start with a digit (D-Bus)
			UniqueID: "io.github.jniltinho.reqfire.d" + o.ID,
			OnSecondInstanceLaunch: func(application.SecondInstanceData) {
				if win != nil {
					win.Restore()
					win.Show()
					win.Focus()
				}
			},
		}
	}
	// a second start ends inside New, before any console is started
	app := application.New(opts)
	c, err := o.Start()
	if err != nil {
		return err
	}
	console = c
	// Once: a second caller (the window closed again while the first stop is storing a run) waits for the first
	var stopOnce sync.Once
	stop := func(cancelQueued bool) { stopOnce.Do(func() { console.Stop(cancelQueued) }) }
	defer stop(false)

	win = app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title: "Reqfire", Width: 1280, Height: 800, MinWidth: 1024, MinHeight: 640,
		URL: console.Origin + console.Path, JS: bridge,
		// the console needs none of these
		Permissions: map[application.PermissionType]application.Permission{
			application.PermissionMicrophone:    application.PermissionDeny,
			application.PermissionCamera:        application.PermissionDeny,
			application.PermissionGeolocation:   application.PermissionDeny,
			application.PermissionNotifications: application.PermissionDeny,
		},
	})
	// On Windows Wails runs the JS option only for a page given as HTML, and holds ExecJS back until its own
	// runtime reports ready in the page. The console loads no Wails runtime: report it, then run the bridge after
	// each load.
	win.OnWindowEvent(events.Windows.WebViewNavigationCompleted, func(*application.WindowEvent) {
		win.HandleMessage("wails:runtime:ready")
		win.ExecJS(bridge)
	})
	// GTK 4 gives a window no icon and Wails sets none: KDE then shows its generic Wayland icon
	win.OnWindowEvent(events.Linux.WindowLoadFinished, func(*application.WindowEvent) {
		application.InvokeSync(func() { setWindowIcon(uintptr(win.NativeWindow())) })
	})
	// on a screen smaller than the window (a laptop at 150% scaling) the title bar would start off screen
	app.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
		if s := app.Screen.GetPrimary(); s != nil && (s.WorkArea.Width < 1280 || s.WorkArea.Height < 800) {
			win.Maximise()
		}
	})
	// closing while a run is queued or running asks first
	win.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		if closing.Load() || o.SelfTest || !console.Busy() {
			return
		}
		e.Cancel()
		if !asking.CompareAndSwap(false, true) {
			return // the question is already on the screen
		}
		lang := console.Lang()
		q := app.Dialog.Question().SetTitle("Reqfire").
			SetMessage(tr(lang, "A test is running or waiting to run. Close Reqfire and cancel it? What was measured so far is kept."))
		yes := q.AddButton(tr(lang, "Close and cancel"))
		yes.OnClick(func() {
			closing.Store(true)
			go func() {
				stop(true)
				app.Quit()
			}()
		})
		no := q.AddButton(tr(lang, "Keep running"))
		no.OnClick(func() { asking.Store(false) })
		q.SetDefaultButton(no)
		q.SetCancelButton(no)
		q.Show()
	})

	result := make(chan error, 1)
	if o.SelfTest {
		go func() {
			select {
			case <-console.Ready:
				result <- nil
			case <-time.After(selfTestTimeout):
				result <- errors.New("self-test: the console did not load within " + selfTestTimeout.String() +
					" (waiting for the page to ask " + console.Origin + " who is signed in)")
			}
			app.Quit()
		}()
	}
	if err := app.Run(); err != nil {
		return err
	}
	stop(false)
	if o.SelfTest {
		select {
		case err := <-result:
			return err
		default:
			return errors.New("self-test: the window closed before the console was ready")
		}
	}
	return nil
}

// OpenURL opens an address of another site in the system's browser. Only http and https are opened.
func OpenURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return errors.New("not a web address: " + strings.TrimSpace(raw))
	}
	app := application.Get()
	if app == nil {
		return errors.New("the window is not open")
	}
	return app.Browser.OpenURL(u.String())
}
