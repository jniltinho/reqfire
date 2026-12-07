package cmd

import (
	"context"
	"log/slog"
	"os/signal"
	"syscall"
	"time"

	"github.com/labstack/echo/v5"
	"github.com/spf13/cobra"

	"github.com/jniltinho/reqfire/internal/jobs"
	"github.com/jniltinho/reqfire/internal/server"
)

func init() {
	root.AddCommand(&cobra.Command{
		Use: "serve", Short: "Serve the web console and the API",
		Long: "Serve the web console and the API. With redis_addr set (the container) runs are queued in Redis for the\n" +
			"worker process; without it they run inside this process (Windows, a laptop).",
		RunE: func(*cobra.Command, []string) error {
			s, cfg, err := open("web")
			if err != nil {
				return err
			}
			ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
			defer stop()
			mode := "in-process"
			if cfg.Queued() {
				q := jobs.NewRedis(cfg)
				defer q.Close()
				s.Queue = q
				mode = "redis " + cfg.RedisAddr
			} else {
				s.Queue = jobs.NewInline(ctx, s, s.Settings().Limits.WorkerConcurrency)
			}
			file, err := s.EnsureAdmin()
			if err != nil {
				return err
			}
			if file != "" {
				slog.Info("first start: user admin created; its generated password is in a file readable by this account only", "file", file)
			}
			srv := server.New(s, cfg)
			// hijacked WebSocket connections are not closed by the HTTP shutdown: close the realtime sessions first
			go func() {
				<-ctx.Done()
				s.CloseRealtime("", "the server is shutting down")
			}()
			s.System("info", "web.start", "", "listening on "+cfg.Addr+", queue "+mode+", version "+server.Version)
			slog.Info("console started", "addr", "http://"+cfg.Addr, "queue", mode, "version", server.Version)
			return echo.StartConfig{Address: cfg.Addr, HideBanner: true, HidePort: true, GracefulTimeout: 15 * time.Second}.Start(ctx, srv.E)
		},
	})
	root.AddCommand(&cobra.Command{
		Use: "worker", Short: "Execute the runs queued in Redis (container)",
		RunE: func(*cobra.Command, []string) error {
			s, cfg, err := open("worker")
			if err != nil {
				return err
			}
			if !cfg.Queued() {
				return exitCode{1, "the worker needs redis_addr (" + "REQFIRE_REDIS_ADDR); without Redis, serve runs the tests itself"}
			}
			ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
			defer stop()
			return jobs.RunWorker(ctx, cfg, s)
		},
	})
}
