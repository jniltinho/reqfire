package cmd

import (
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"path/filepath"
	"runtime"
	"time"

	"github.com/spf13/cobra"

	"github.com/jniltinho/reqfire/internal/server"
)

func init() {
	root.AddCommand(&cobra.Command{
		Use: "healthcheck", Short: "Exit 0 when the console and its database are up",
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
	var paths bool
	version := &cobra.Command{
		Use: "version", Short: "Print the version",
		RunE: func(*cobra.Command, []string) error {
			fmt.Printf("reqfire %s %s/%s %s\n", server.Version, runtime.GOOS, runtime.GOARCH, runtime.Version())
			if !paths {
				return nil
			}
			cfg, err := loadConfig()
			if err != nil {
				return err
			}
			dir, _ := filepath.Abs(cfg.DataDir)
			fmt.Printf("data directory: %s\ndatabase:       %s\n", dir, filepath.Join(dir, filepath.Base(cfg.DBPath())))
			return nil
		},
	}
	version.Flags().BoolVar(&paths, "paths", false, "also print the data directory in use")
	root.AddCommand(version)
}
