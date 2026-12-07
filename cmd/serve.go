package cmd

import (
	"context"
	"log/slog"
	"net"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/labstack/echo/v5"
	"github.com/spf13/cobra"

	"github.com/jniltinho/reqfire/internal/config"
	"github.com/jniltinho/reqfire/internal/desktop"
	"github.com/jniltinho/reqfire/internal/jobs"
	"github.com/jniltinho/reqfire/internal/server"
	"github.com/jniltinho/reqfire/internal/service"
)

// window is what the desktop window gives serveConsole.
type window struct {
	ln       net.Listener // its loopback listener
	id       string       // names its data directory (the single-instance identity)
	selfTest bool         // the self-test serves nothing on the network
	// started receives the server and the path the window opens first
	started func(srv *server.Server, start string)
}

func init() {
	root.AddCommand(&cobra.Command{
		Use: "serve", Short: "Serve the web console and the API",
		Long: "Serve the web console and the API. The runs started in the console execute inside this process: there is\n" +
			"nothing else to start.",
		RunE: func(*cobra.Command, []string) error {
			s, cfg, err := open("web")
			if err != nil {
				return err
			}
			ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
			defer stop()
			return serveConsole(ctx, s, cfg, nil)
		},
	})
}

// serveConsole runs the console until ctx ends: the in-process queue, the first administrator and the HTTP
// server. It returns once the server has stopped and the runs that were executing are stored.
//
// `serve` passes no window and serves on cfg.Addr. The desktop window passes itself: the server is then built in
// desktop mode on the window's loopback listener.
func serveConsole(ctx context.Context, s *service.Service, cfg config.Config, w *window) error {
	ctx, cancel := context.WithCancel(ctx)
	q := jobs.NewInline(ctx, s, s.Settings().Limits.WorkerConcurrency)
	s.Queue = q
	defer func() {
		cancel()
		q.Wait()
	}()
	if old := cfg.Retired(); len(old) > 0 {
		slog.Warn("settings no longer used: runs execute inside this process, without Redis", "settings", strings.Join(old, ", "))
	}
	file, err := s.EnsureAdmin()
	if err != nil {
		return err
	}
	if file != "" {
		slog.Info("first start: user admin created; its generated password is in a file readable by this account only", "file", file)
	}
	srv, addr, start := server.New(s, cfg), cfg.Addr, ""
	var ln net.Listener
	if w != nil {
		ln, addr = w.ln, w.ln.Addr().String()
		if srv, start, err = server.NewDesktop(s, cfg, addr, w.id, desktop.OpenURL); err != nil {
			return err
		}
		if !w.selfTest {
			srv.StartNetwork() // what the administrator chose in Settings: the console on the local network too
		}
		// as soon as the console is told to stop, not after the window's own requests have drained: nobody on the
		// network may start anything meanwhile. The deferred call waits for that stop to be over.
		context.AfterFunc(ctx, srv.StopNetwork)
		defer srv.StopNetwork()
	}
	// hijacked WebSocket connections are not closed by the HTTP shutdown: close the realtime sessions first
	go func() {
		<-ctx.Done()
		s.CloseRealtime("", "the server is shutting down")
	}()
	sc := echo.StartConfig{Address: cfg.Addr, Listener: ln, HideBanner: true, HidePort: true, GracefulTimeout: 15 * time.Second}
	if w != nil {
		w.started(srv, start)
	}
	s.System("info", "web.start", "", "listening on "+addr+", data in "+cfg.DataDir+", version "+server.Version)
	slog.Info("console started", "addr", "http://"+addr, "data", cfg.DataDir, "version", server.Version)
	return sc.Start(ctx, srv.E)
}
