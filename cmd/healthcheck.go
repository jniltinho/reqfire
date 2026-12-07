package cmd

import (
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"runtime"
	"time"

	"github.com/spf13/cobra"

	"github.com/jniltinho/reqfire/internal/server"
)

func init() {
	root.AddCommand(&cobra.Command{
		Use: "healthcheck", Short: "Exit 0 when the console, the database and the queue are up",
		RunE: func(*cobra.Command, []string) error {
			cfg, err := loadConfig()
			if err != nil {
				return err
			}
			_, port, err := net.SplitHostPort(cfg.Addr)
			if err != nil {
				return err
			}
			c := http.Client{Timeout: 4 * time.Second}
			res, err := c.Get("http://127.0.0.1:" + port + "/api/health")
			if err != nil {
				return err
			}
			defer res.Body.Close()
			if res.StatusCode != http.StatusOK {
				b, _ := io.ReadAll(io.LimitReader(res.Body, 300))
				return errors.New("unhealthy: " + string(b))
			}
			return nil
		},
	})
	root.AddCommand(&cobra.Command{
		Use: "version", Short: "Print the version",
		Run: func(*cobra.Command, []string) {
			fmt.Printf("reqfire %s %s/%s %s\n", server.Version, runtime.GOOS, runtime.GOARCH, runtime.Version())
		},
	})
}
