// Package cmd is the command line of reqfire.
package cmd

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/jniltinho/reqfire/internal/client"
	"github.com/jniltinho/reqfire/internal/config"
	"github.com/jniltinho/reqfire/internal/database"
	"github.com/jniltinho/reqfire/internal/desktop"
	"github.com/jniltinho/reqfire/internal/model"
	"github.com/jniltinho/reqfire/internal/service"
)

var (
	configFile string
	serverURL  string
	apiToken   string
	jsonOut    bool
)

var root = &cobra.Command{
	Use:           "reqfire",
	Short:         "Load, latency and jitter tests of HTTP APIs, from the command line or the web console",
	SilenceUsage:  true,
	SilenceErrors: true,
	Args:          cobra.NoArgs,
	// no command: the desktop window, or the help where no window can be opened
	RunE: func(c *cobra.Command, _ []string) error {
		if err := desktop.Available(); errors.Is(err, desktop.ErrNoWindow) || errors.Is(err, desktop.ErrNoDisplay) {
			return c.Help()
		}
		return runDesktop(false)
	},
}

// exitCode lets a command end with a code other than 1 (a failed SLO ends with 2).
type exitCode struct {
	code int
	msg  string
}

func (e exitCode) Error() string { return e.msg }

// Execute runs the command line.
func Execute() {
	root.PersistentFlags().StringVarP(&configFile, "config", "c", "", "configuration file (TOML); "+config.Prefix+"* variables override it")
	root.PersistentFlags().StringVar(&serverURL, "server", os.Getenv(config.Prefix+"SERVER"), "console URL: act on a running console through its API instead of the local database")
	root.PersistentFlags().StringVar(&apiToken, "token", "", "API token for --server (default: "+config.Prefix+"TOKEN)")
	root.PersistentFlags().BoolVar(&jsonOut, "json", false, "print JSON")
	// a double click on Windows opens the window: Cobra would refuse a start from Explorer
	cobra.MousetrapHelpText = ""
	if err := root.Execute(); err != nil {
		if e, ok := err.(exitCode); ok {
			if e.msg != "" {
				fmt.Fprintln(os.Stderr, e.msg)
			}
			os.Exit(e.code)
		}
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func loadConfig() (config.Config, error) {
	path := configFile
	if path == "" {
		path = os.Getenv(config.Prefix + "CONFIG")
	}
	cfg, err := config.Load(path)
	if err != nil {
		return cfg, err
	}
	var lvl slog.Level
	_ = lvl.UnmarshalText([]byte(cfg.LogLevel))
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: lvl})))
	return cfg, nil
}

// open loads the configuration, the database and the secret key. proc names the process ("web", "cli").
func open(proc string) (*service.Service, config.Config, error) {
	restrictUmask()
	cfg, err := loadConfig()
	if err != nil {
		return nil, cfg, err
	}
	if err := os.MkdirAll(cfg.DataDir, 0o700); err != nil {
		return nil, cfg, err
	}
	db, err := database.Open(cfg.DBPath())
	if err != nil {
		return nil, cfg, fmt.Errorf("database %s: %w", cfg.DBPath(), err)
	}
	unlock, err := database.Lock(cfg.DataDir)
	if err != nil {
		return nil, cfg, err
	}
	defer unlock()
	if cfg.SecretKeyFile == "" {
		cfg.SecretKeyFile = cfg.DataDir + "/reqfire.key"
	}
	box, err := service.OpenBox(db, cfg.SecretKeyFile)
	if err != nil {
		return nil, cfg, err
	}
	s := service.New(db, box, cfg, proc)
	s.EnsureGlobalEnv()
	return s, cfg, nil
}

// remote returns the API client when --server is set.
func remote() *client.Client {
	if serverURL == "" {
		return nil
	}
	tok := apiToken
	if tok == "" {
		tok = os.Getenv(config.Prefix + "TOKEN")
	}
	return client.New(serverURL, tok)
}

// cliPrincipal is who acts from a local command line.
func cliPrincipal() *service.Principal {
	u := os.Getenv("USER")
	if u == "" {
		u = os.Getenv("USERNAME")
	}
	return &service.Principal{Username: "cli:" + u, Role: model.RoleAdmin, IP: "local"}
}

func printJSON(v any) error {
	e := json.NewEncoder(os.Stdout)
	e.SetIndent("", "  ")
	return e.Encode(v)
}

// table prints aligned columns.
func table(head []string, rows [][]string) {
	w := make([]int, len(head))
	for i, h := range head {
		w[i] = len([]rune(h))
	}
	for _, r := range rows {
		for i, c := range r {
			if i < len(w) && len([]rune(c)) > w[i] {
				w[i] = len([]rune(c))
			}
		}
	}
	line := func(cells []string) {
		var b strings.Builder
		for i, c := range cells {
			b.WriteString(c)
			if i < len(cells)-1 {
				b.WriteString(strings.Repeat(" ", w[i]-len([]rune(c))+2))
			}
		}
		fmt.Println(b.String())
	}
	line(head)
	for _, r := range rows {
		line(r)
	}
}
