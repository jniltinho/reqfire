package cmd

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/jniltinho/reqfire/internal/desktop"
	"github.com/jniltinho/reqfire/internal/model"
	"github.com/jniltinho/reqfire/internal/server"
)

func init() {
	var selfTest bool
	c := &cobra.Command{
		Use: "desktop", Short: "Open the console in a desktop window (what reqfire does with no command)",
		Long: "Open the console in a desktop window: the same console `serve` gives a browser, served to this machine only\n" +
			"and signed in as the administrator. Tests started in the window run inside it.",
		Args: cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			if err := desktop.Available(); err != nil {
				return exitCode{1, "the desktop window cannot be opened: " + err.Error()}
			}
			return runDesktop(selfTest)
		},
	}
	c.Flags().BoolVar(&selfTest, "self-test", false, "open the window, wait until the console is loaded (the sign-in page counts), close it and exit 0 (1 after 60 s)")
	root.AddCommand(c)
}

// runDesktop opens the window on a console served on a loopback port chosen now.
func runDesktop(selfTest bool) error {
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	dir, err := filepath.Abs(cfg.DataDir)
	if err != nil {
		return err
	}
	if real, err := filepath.EvalSymlinks(dir); err == nil {
		dir = real // the same folder reached through a link is the same window
	}
	id := sha256.Sum256([]byte(dir)) // one window per data directory
	name := hex.EncodeToString(id[:8])
	return desktop.Run(desktop.Options{ID: name, SelfTest: selfTest, Start: func() (*desktop.Console, error) {
		return startDesktopConsole(name, selfTest)
	}})
}

// startDesktopConsole starts the console for the window named id and returns its handle.
func startDesktopConsole(id string, selfTest bool) (*desktop.Console, error) {
	s, cfg, err := open("web")
	if err != nil {
		return nil, err
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	ctx, stop := context.WithCancel(context.Background())
	up := make(chan *desktop.Console, 1)
	done := make(chan error, 1)
	active := []string{model.StatusQueued, model.StatusRunning}
	go func() {
		done <- serveConsole(ctx, s, cfg, &window{ln: ln, id: id, selfTest: selfTest, started: func(srv *server.Server, start string) {
			up <- &desktop.Console{
				Origin: "http://" + ln.Addr().String(), Path: start, Ready: srv.Ready(),
				Busy: func() bool {
					var n int64
					s.DB.Model(&model.Run{}).Where("status IN ?", active).Count(&n)
					return n > 0
				},
				Lang: func() string {
					var u model.User // the closing question is asked in the first administrator's language
					s.DB.Where("role = ? AND enabled = ?", model.RoleAdmin, true).Order("id").First(&u)
					return u.Lang
				},
				Stop: func(cancelQueued bool) {
					stop()
					<-done
					// after the console stopped, so that a run queued meanwhile is cancelled too
					if cancelQueued {
						var ids []uint
						s.DB.Model(&model.Run{}).Where("status = ?", model.StatusQueued).Pluck("id", &ids)
						for _, id := range ids {
							_, _ = s.CancelRun(id)
						}
					}
				},
			}
		}})
	}()
	select {
	case c := <-up:
		return c, nil
	case err := <-done:
		stop()
		return nil, err
	}
}
